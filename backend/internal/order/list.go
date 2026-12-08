package order

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// ListFilter là bộ lọc GET /orders.
type ListFilter struct {
	Channel  string // POS | WEB | ""
	Status   string
	From, To *time.Time // ngày theo giờ VN, To bao gồm cả ngày
	Q        string
	AfterID  int64 // cursor: chỉ lấy id < AfterID
	Limit    int
}

var validStatus = map[string]bool{"NEW": true, "CONFIRMED": true, "PACKING": true, "SHIPPING": true,
	"READY_PICKUP": true, "COMPLETED": true, "CANCELLED": true, "RETURNED": true}

func likeEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

const orderCols = `o.id, o.code, o.channel::text, o.status::text, o.payment_status::text, o.fulfillment::text,
	o.customer_id, o.customer_name, o.customer_phone, o.shipping_address,
	o.subtotal, o.discount_amount, o.shipping_fee, o.total, o.paid_amount,
	COALESCE((SELECT SUM(p.change_amount) FROM payments p WHERE p.order_id = o.id), 0), o.created_at, o.updated_at,
	o.points_redeemed, o.points_discount, o.points_earned`

func scanOrder(row pgx.Row) (*Order, error) {
	var o Order
	var cid *int64
	var cname, cphone *string
	var created, updated time.Time
	if err := row.Scan(&o.ID, &o.Code, &o.Channel, &o.Status, &o.PaymentStatus, &o.Fulfillment, &cid, &cname, &cphone, &o.ShippingAddress,
		&o.Subtotal, &o.DiscountAmount, &o.ShippingFee, &o.Total, &o.PaidAmount, &o.ChangeAmount, &created, &updated,
		&o.PointsRedeemed, &o.PointsDiscount, &o.PointsEarned); err != nil {
		return nil, err
	}
	if cid != nil || cname != nil || cphone != nil {
		c := &CustomerOut{Phone: cphone}
		if cid != nil {
			c.ID = *cid
		}
		if cname != nil {
			c.Name = *cname
		}
		o.Customer = c
	}
	o.CreatedAt, o.UpdatedAt = created.In(vnZone).Format(time.RFC3339), updated.In(vnZone).Format(time.RFC3339Nano)
	o.Items, o.Payments = []ItemOut{}, []PaymentOut{}
	return &o, nil
}

// ListOrders trả trang đơn mới nhất trước (kèm dòng hàng và thanh toán, chưa kèm lô) và cursor trang kế.
func (s *Service) ListOrders(ctx context.Context, f ListFilter) ([]*Order, string, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	var (
		where []string
		args  []any
	)
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.Channel != "" {
		add("o.channel = ?::order_channel", f.Channel)
	}
	if f.Status != "" {
		add("o.status = ?::order_status", f.Status)
	}
	if f.From != nil {
		add("o.created_at >= ?", *f.From)
	}
	if f.To != nil {
		add("o.created_at < ?", f.To.AddDate(0, 0, 1))
	}
	if f.AfterID > 0 {
		add("o.id < ?", f.AfterID)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		args = append(args, "%"+likeEscape(q)+"%")
		n := "$" + strconv.Itoa(len(args))
		where = append(where, "(o.code ILIKE "+n+" OR o.customer_phone LIKE "+n+" OR o.customer_name ILIKE "+n+")")
	}
	sql := `SELECT ` + orderCols + ` FROM orders o`
	if len(where) > 0 {
		sql += ` WHERE ` + strings.Join(where, " AND ")
	}
	args = append(args, f.Limit+1)
	sql += ` ORDER BY o.id DESC LIMIT $` + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, "", err
	}
	var out []*Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			rows.Close()
			return nil, "", err
		}
		out = append(out, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > f.Limit {
		out = out[:f.Limit]
		next = strconv.FormatInt(out[len(out)-1].ID, 10)
	}
	if err := s.fillChildren(ctx, out, false); err != nil {
		return nil, "", err
	}
	return out, next, nil
}

// GetOrder trả một đơn đầy đủ (kèm lô đã xuất); 404 nếu không có.
func (s *Service) GetOrder(ctx context.Context, id int64) (*Order, error) {
	o, err := scanOrder(s.pool.QueryRow(ctx, `SELECT `+orderCols+` FROM orders o WHERE o.id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("order not found")
	}
	if err != nil {
		return nil, err
	}
	if err := s.fillChildren(ctx, []*Order{o}, true); err != nil {
		return nil, err
	}
	return o, nil
}

func (s *Service) fillChildren(ctx context.Context, orders []*Order, withBatches bool) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]int64, len(orders))
	byID := make(map[int64]*Order, len(orders))
	for i, o := range orders {
		ids[i] = o.ID
		byID[o.ID] = o
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, order_id, product_name, unit_name, qty, unit_price, discount_amount, line_total, is_gift, promotion_id
		   FROM order_items WHERE order_id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return err
	}
	itemOf := map[int64]*ItemOut{}
	for rows.Next() {
		var oid int64
		var it ItemOut
		if err := rows.Scan(&it.ID, &oid, &it.ProductName, &it.UnitName, &it.Qty, &it.UnitPrice, &it.DiscountAmount, &it.LineTotal, &it.IsGift, &it.PromotionID); err != nil {
			rows.Close()
			return err
		}
		it.Batches = []BatchOut{}
		o := byID[oid]
		o.Items = append(o.Items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, o := range orders {
		for i := range o.Items {
			itemOf[o.Items[i].ID] = &o.Items[i]
		}
	}
	rr, err := s.pool.Query(ctx,
		`SELECT ri.order_item_id, SUM(ri.qty)::bigint
		   FROM order_return_items ri JOIN order_items i ON i.id = ri.order_item_id
		  WHERE i.order_id = ANY($1) GROUP BY ri.order_item_id`, ids)
	if err != nil {
		return err
	}
	for rr.Next() {
		var itemID, q int64
		if err := rr.Scan(&itemID, &q); err != nil {
			rr.Close()
			return err
		}
		if it := itemOf[itemID]; it != nil {
			it.ReturnedQty = q
		}
	}
	rr.Close()
	if err := rr.Err(); err != nil {
		return err
	}
	if withBatches {
		br, err := s.pool.Query(ctx,
			`SELECT oib.order_item_id, b.batch_code, b.expiry_date, oib.base_qty
			   FROM order_item_batches oib JOIN stock_batches b ON b.id = oib.batch_id
			   JOIN order_items i ON i.id = oib.order_item_id
			  WHERE i.order_id = ANY($1) ORDER BY b.expiry_date NULLS LAST, b.id`, ids)
		if err != nil {
			return err
		}
		for br.Next() {
			var itemID, qty int64
			var code string
			var exp *time.Time
			if err := br.Scan(&itemID, &code, &exp, &qty); err != nil {
				br.Close()
				return err
			}
			var es *string
			if exp != nil {
				e := exp.Format("2006-01-02")
				es = &e
			}
			if it := itemOf[itemID]; it != nil {
				it.Batches = append(it.Batches, BatchOut{BatchCode: code, ExpiryDate: es, BaseQty: qty})
			}
		}
		br.Close()
		if err := br.Err(); err != nil {
			return err
		}
	}
	pr, err := s.pool.Query(ctx, `SELECT order_id, method::text, amount FROM payments WHERE order_id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return err
	}
	defer pr.Close()
	for pr.Next() {
		var oid int64
		var p PaymentOut
		if err := pr.Scan(&oid, &p.Method, &p.Amount); err != nil {
			return err
		}
		byID[oid].Payments = append(byID[oid].Payments, p)
	}
	return pr.Err()
}

func parseDate(field, v string, out **time.Time) error {
	if v == "" {
		return nil
	}
	t, err := time.ParseInLocation("2006-01-02", v, vnZone)
	if err != nil {
		return fieldErr(field, "must be YYYY-MM-DD")
	}
	*out = &t
	return nil
}

// List: GET /orders.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	f := ListFilter{Channel: q.Get("channel"), Status: q.Get("status"), Q: q.Get("q")}
	if f.Channel != "" && f.Channel != "POS" && f.Channel != "WEB" {
		return fieldErr("channel", "must be POS or WEB")
	}
	if f.Status != "" && !validStatus[f.Status] {
		return fieldErr("status", "unknown status")
	}
	if err := parseDate("from", q.Get("from"), &f.From); err != nil {
		return err
	}
	if err := parseDate("to", q.Get("to"), &f.To); err != nil {
		return err
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return fieldErr("limit", "must be between 1 and 200")
		}
		f.Limit = n
	}
	if v := q.Get("cursor"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return fieldErr("cursor", "invalid cursor")
		}
		f.AfterID = n
	}
	items, next, err := h.Svc.ListOrders(r.Context(), f)
	if err != nil {
		return err
	}
	if items == nil {
		items = []*Order{}
	}
	var nc *string
	if next != "" {
		nc = &next
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nc})
	return nil
}

// Get: GET /orders/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return httpx.NotFound("invalid id")
	}
	o, err := h.Svc.GetOrder(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, o)
	return nil
}

// LookupOrders tìm hóa đơn để đổi trả (O-03): q = mã đơn (chứa), phone = SĐT khách (chứa), date = ngày tạo (giờ VN).
// Cần ít nhất một tiêu chí; tối đa 20 đơn mới nhất.
func (s *Service) LookupOrders(ctx context.Context, q, phone string, date *time.Time) ([]*Order, error) {
	var (
		where []string
		args  []any
	)
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if q = strings.TrimSpace(q); q != "" {
		add("(o.code ILIKE ? ESCAPE '\\' OR o.customer_phone LIKE ? ESCAPE '\\')", "%"+likeEscape(q)+"%")
	}
	if phone = strings.TrimSpace(phone); phone != "" {
		add("o.customer_phone LIKE ? ESCAPE '\\'", "%"+likeEscape(phone)+"%")
	}
	if date != nil {
		args = append(args, *date, date.AddDate(0, 0, 1))
		n := len(args)
		where = append(where, "o.created_at >= $"+strconv.Itoa(n-1)+" AND o.created_at < $"+strconv.Itoa(n))
	}
	rows, err := s.pool.Query(ctx, `SELECT `+orderCols+` FROM orders o WHERE `+strings.Join(where, " AND ")+` ORDER BY o.id DESC LIMIT 20`, args...)
	if err != nil {
		return nil, err
	}
	out := []*Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.fillChildren(ctx, out, false); err != nil {
		return nil, err
	}
	return out, nil
}

// Lookup: GET /orders/lookup.
func (h *Handler) Lookup(w http.ResponseWriter, r *http.Request) error {
	qs := r.URL.Query()
	var date *time.Time
	if err := parseDate("date", qs.Get("date"), &date); err != nil {
		return err
	}
	if strings.TrimSpace(qs.Get("q")) == "" && strings.TrimSpace(qs.Get("phone")) == "" && date == nil {
		return fieldErr("q", "q, phone or date is required")
	}
	out, err := h.Svc.LookupOrders(r.Context(), qs.Get("q"), qs.Get("phone"), date)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}
