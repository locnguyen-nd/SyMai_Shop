package customer

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const (
	quickRecentOrders = 5
	quickTopProducts  = 5
	historyDefault    = 20
	historyMax        = 100
)

var ictZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

func fmtTime(t time.Time) string { return t.In(ictZone).Format(time.RFC3339) }

// OrderBrief là đơn rút gọn (không có giá vốn).
type OrderBrief struct {
	ID            int64       `json:"id"`
	Code          string      `json:"code"`
	Channel       string      `json:"channel"`
	Status        string      `json:"status"`
	PaymentStatus string      `json:"payment_status"`
	Total         int64       `json:"total"`
	CreatedAt     string      `json:"created_at"`
	Items         []OrderLine `json:"items,omitempty"`
}

// OrderLine là dòng hàng của đơn trong lịch sử.
type OrderLine struct {
	ID        int64  `json:"id"`
	ProductID int64  `json:"product_id"`
	Name      string `json:"product_name"`
	UnitName  string `json:"unit_name"`
	Qty       int    `json:"qty"`
	UnitPrice int64  `json:"unit_price"`
	LineTotal int64  `json:"line_total"`
}

// TopProduct là SP khách mua nhiều nhất (đơn vị gốc).
type TopProduct struct {
	ProductID int64  `json:"product_id"`
	Name      string `json:"name"`
	Qty       int64  `json:"qty"`
}

// Quick là body GET /customers/lookup (CustomerQuick + tổng chi tiêu/số đơn).
type Quick struct {
	ID            int64        `json:"id"`
	Name          string       `json:"name"`
	Phone         string       `json:"phone"`
	Tier          *string      `json:"tier"`
	PointsBalance int          `json:"points_balance"`
	Debt          int64        `json:"debt"`
	TotalSpent    int64        `json:"total_spent"`
	OrderCount    int          `json:"order_count"`
	LastOrderAt   *string      `json:"last_order_at"`
	RecentOrders  []OrderBrief `json:"recent_orders"`
	TopProducts   []TopProduct `json:"top_products"`
}

// Lookup tra khách theo SĐT (0xxx/+84/84xxx) kèm tóm tắt mua hàng. Chỉ tính đơn COMPLETED cho
// chi tiêu/số đơn/lần mua cuối/SP hay mua.
func (s *Service) Lookup(ctx context.Context, rawPhone string) (*Quick, error) {
	phone, ok := NormalizePhone(rawPhone)
	if !ok {
		return nil, fieldErr("phone", "invalid Vietnamese phone number")
	}
	q := &Quick{RecentOrders: []OrderBrief{}, TopProducts: []TopProduct{}}
	var last *time.Time
	err := s.pool.QueryRow(ctx, `
SELECT c.id, c.name, c.phone, t.code, c.points_balance,
       coalesce((SELECT sum(amount) FROM customer_debt_ledger WHERE customer_id = c.id), 0),
       coalesce(os.spent, 0), coalesce(os.n, 0), os.last_at
FROM customers c
LEFT JOIN member_tiers t ON t.id = c.tier_id
LEFT JOIN LATERAL (
    SELECT sum(total) AS spent, count(*)::int AS n, max(coalesce(completed_at, created_at)) AS last_at
    FROM orders WHERE customer_id = c.id AND status = 'COMPLETED'
) os ON true
WHERE c.phone = $1`, phone).Scan(&q.ID, &q.Name, &q.Phone, &q.Tier, &q.PointsBalance, &q.Debt, &q.TotalSpent, &q.OrderCount, &last)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("customer not found")
	}
	if err != nil {
		return nil, err
	}
	if last != nil {
		v := fmtTime(*last)
		q.LastOrderAt = &v
	}
	rows, err := s.pool.Query(ctx, `
SELECT id, code, channel::text, status::text, payment_status::text, total, created_at
FROM orders WHERE customer_id = $1 ORDER BY id DESC LIMIT $2`, q.ID, quickRecentOrders)
	if err != nil {
		return nil, err
	}
	if q.RecentOrders, err = scanOrders(rows); err != nil {
		return nil, err
	}
	prows, err := s.pool.Query(ctx, `
SELECT oi.product_id, p.name, sum(oi.qty * oi.factor)::bigint AS q
FROM orders o JOIN order_items oi ON oi.order_id = o.id JOIN products p ON p.id = oi.product_id
WHERE o.customer_id = $1 AND o.status = 'COMPLETED'
GROUP BY oi.product_id, p.name ORDER BY q DESC, oi.product_id LIMIT $2`, q.ID, quickTopProducts)
	if err != nil {
		return nil, err
	}
	defer prows.Close()
	for prows.Next() {
		var tp TopProduct
		if err := prows.Scan(&tp.ProductID, &tp.Name, &tp.Qty); err != nil {
			return nil, err
		}
		q.TopProducts = append(q.TopProducts, tp)
	}
	return q, prows.Err()
}

func scanOrders(rows pgx.Rows) ([]OrderBrief, error) {
	defer rows.Close()
	out := []OrderBrief{}
	for rows.Next() {
		var o OrderBrief
		var ts time.Time
		if err := rows.Scan(&o.ID, &o.Code, &o.Channel, &o.Status, &o.PaymentStatus, &o.Total, &ts); err != nil {
			return nil, err
		}
		o.CreatedAt = fmtTime(ts)
		out = append(out, o)
	}
	return out, rows.Err()
}

// HistoryPage là body GET /customers/{id}/history.
type HistoryPage struct {
	Items      []OrderBrief `json:"items"`
	NextCursor *string      `json:"next_cursor"`
}

// History liệt kê đơn của đúng khách này (mọi trạng thái), mới nhất trước, keyset theo orders.id.
func (s *Service) History(ctx context.Context, customerID int64, limit int, before *int64) (*HistoryPage, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE id = $1)`, customerID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, httpx.NotFound("customer not found")
	}
	rows, err := s.pool.Query(ctx, `
SELECT id, code, channel::text, status::text, payment_status::text, total, created_at
FROM orders WHERE customer_id = $1 AND ($2::bigint IS NULL OR id < $2)
ORDER BY id DESC LIMIT $3`, customerID, before, limit+1)
	if err != nil {
		return nil, err
	}
	orders, err := scanOrders(rows)
	if err != nil {
		return nil, err
	}
	page := &HistoryPage{}
	if len(orders) > limit {
		orders = orders[:limit]
		c := strconv.FormatInt(orders[limit-1].ID, 10)
		page.NextCursor = &c
	}
	page.Items = orders
	if len(orders) == 0 {
		return page, nil
	}
	ids := make([]int64, len(orders))
	idx := make(map[int64]int, len(orders))
	for i, o := range orders {
		ids[i], idx[o.ID] = o.ID, i
	}
	lrows, err := s.pool.Query(ctx, `
SELECT order_id, id, product_id, product_name, unit_name, qty, unit_price, line_total
FROM order_items WHERE order_id = ANY($1) ORDER BY order_id, id`, ids)
	if err != nil {
		return nil, err
	}
	defer lrows.Close()
	for lrows.Next() {
		var oid int64
		var l OrderLine
		if err := lrows.Scan(&oid, &l.ID, &l.ProductID, &l.Name, &l.UnitName, &l.Qty, &l.UnitPrice, &l.LineTotal); err != nil {
			return nil, err
		}
		o := &page.Items[idx[oid]]
		o.Items = append(o.Items, l)
	}
	return page, lrows.Err()
}

func (h *Handler) Lookup(w http.ResponseWriter, r *http.Request) error {
	q, err := h.Svc.Lookup(r.Context(), r.URL.Query().Get("phone"))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, q)
	return nil
}

func (h *Handler) History(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	limit, err := intParam(r, "limit", historyDefault, 1, historyMax)
	if err != nil {
		return err
	}
	var before *int64
	if v := r.URL.Query().Get("cursor"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return fieldErr("cursor", "invalid cursor")
		}
		before = &n
	}
	p, err := h.Svc.History(r.Context(), id, limit, before)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}
