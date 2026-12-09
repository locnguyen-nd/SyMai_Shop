package report

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const slowItemsLimit = 10

// StockValueRow là 1 nhóm giá trị tồn.
type StockValueRow struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	QtyBase int64  `json:"qty_base"`
	Value   int64  `json:"value"`
}

// SlowItem là hàng tồn lâu: tồn lớn mà lâu không bán.
type SlowItem struct {
	ProductID   int64      `json:"product_id"`
	ProductName string     `json:"product_name"`
	QtyBase     int64      `json:"qty_base"`
	Value       int64      `json:"value"`
	LastSoldAt  *time.Time `json:"last_sold_at"`
	DaysIdle    int64      `json:"days_idle"` // từ lần bán gần nhất (hoặc từ lần nhập đầu nếu chưa bán)
}

// StockValue là kết quả GET /reports/stock-value.
type StockValue struct {
	AsOf       string          `json:"as_of"`
	TotalValue int64           `json:"total_value"`
	Rows       []StockValueRow `json:"rows"`
	SlowItems  []SlowItem      `json:"slow_items"`
}

// stockCTE dựng tồn từng lô tại cuối ngày as_of: tồn hiện tại trừ biến động từ đầu ngày kế tiếp ($1 = mốc, $2 = có cần lùi không).
// Giá vốn lô là giá hiện tại (không có lịch sử giá vốn).
const stockCTE = `WITH sb AS (
	SELECT b.id, b.product_id, b.supplier_id, b.expiry_date, b.unit_cost, b.received_at,
	       b.qty_on_hand - CASE WHEN $2::bool
	         THEN COALESCE((SELECT SUM(m.qty_delta) FROM stock_movements m WHERE m.batch_id = b.id AND m.created_at >= $1), 0)
	         ELSE 0 END AS q
	  FROM stock_batches b
	 WHERE b.received_at < $1
)`

// StockValue tính giá trị tồn = Σ qty × unit_cost của lô, nhóm theo category | brand | supplier | expiry_bucket.
func (s *Service) StockValue(ctx context.Context, group string, asOf time.Time, today time.Time) (*StockValue, error) {
	var key, label, join, order string
	switch group {
	case "category":
		key, label = `COALESCE(c.id::text, '0')`, `COALESCE(c.name, '(Chưa phân loại)')`
		join = ` JOIN products p ON p.id = sb.product_id LEFT JOIN categories c ON c.id = p.category_id`
		order = `SUM(sb.q * sb.unit_cost) DESC, 1`
	case "brand":
		key, label = `COALESCE(br.id::text, '0')`, `COALESCE(br.name, '(Không thương hiệu)')`
		join = ` JOIN products p ON p.id = sb.product_id LEFT JOIN brands br ON br.id = p.brand_id`
		order = `SUM(sb.q * sb.unit_cost) DESC, 1`
	case "supplier":
		key, label = `COALESCE(su.id::text, '0')`, `COALESCE(su.name, '(Không rõ NCC)')`
		join = ` LEFT JOIN suppliers su ON su.id = sb.supplier_id`
		order = `SUM(sb.q * sb.unit_cost) DESC, 1`
	case "expiry_bucket":
		bucket := `CASE WHEN sb.expiry_date IS NULL THEN 6
		                WHEN sb.expiry_date < $3::date THEN 1
		                WHEN sb.expiry_date <= $3::date + 30 THEN 2
		                WHEN sb.expiry_date <= $3::date + 90 THEN 3
		                WHEN sb.expiry_date <= $3::date + 180 THEN 4
		                ELSE 5 END`
		key = `(CASE ` + bucket + ` WHEN 1 THEN 'expired' WHEN 2 THEN 'd0_30' WHEN 3 THEN 'd31_90' WHEN 4 THEN 'd91_180' WHEN 5 THEN 'over_180' ELSE 'no_expiry' END)`
		label = `(CASE ` + bucket + ` WHEN 1 THEN 'Đã hết hạn' WHEN 2 THEN 'Hết hạn trong 30 ngày' WHEN 3 THEN 'Còn 31–90 ngày' WHEN 4 THEN 'Còn 91–180 ngày' WHEN 5 THEN 'Còn trên 180 ngày' ELSE 'Không có HSD' END)`
		order = `MIN(` + bucket + `)`
	default:
		return nil, bad("group_by", "must be category, brand, supplier or expiry_bucket")
	}
	cutoff := asOf.AddDate(0, 0, 1) // 00:00 VN của ngày kế tiếp
	historical := asOf.Before(today)
	asOfDate := time.Date(asOf.Year(), asOf.Month(), asOf.Day(), 0, 0, 0, 0, time.UTC)
	if !historical {
		cutoff = time.Now().Add(time.Minute) // hiện tại: gồm mọi lô đã nhập
	}
	args := []any{cutoff, historical}
	if group == "expiry_bucket" { // $3 chỉ có mặt trong biểu thức bucket
		args = append(args, asOfDate)
	}
	rows, err := s.pool.Query(ctx,
		stockCTE+` SELECT `+key+` AS k, `+label+` AS label, COALESCE(SUM(sb.q),0)::bigint, COALESCE(SUM(sb.q * sb.unit_cost),0)::bigint
		  FROM sb`+join+` WHERE sb.q > 0 GROUP BY 1, 2 ORDER BY `+order, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &StockValue{AsOf: asOfDate.Format("2006-01-02"), Rows: []StockValueRow{}, SlowItems: []SlowItem{}}
	for rows.Next() {
		var r StockValueRow
		if err := rows.Scan(&r.Key, &r.Label, &r.QtyBase, &r.Value); err != nil {
			return nil, err
		}
		out.TotalValue += r.Value
		out.Rows = append(out.Rows, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	slow, err := s.pool.Query(ctx,
		stockCTE+` SELECT p.id, p.name, SUM(sb.q)::bigint, SUM(sb.q * sb.unit_cost)::bigint, ps.last_sold_at,
		         GREATEST(0, floor(extract(epoch FROM ($1::timestamptz - COALESCE(ps.last_sold_at, MIN(sb.received_at)))) / 86400))::bigint
		    FROM sb JOIN products p ON p.id = sb.product_id LEFT JOIN product_stats ps ON ps.product_id = p.id
		   WHERE sb.q > 0
		   GROUP BY p.id, p.name, ps.last_sold_at
		   ORDER BY COALESCE(ps.last_sold_at, MIN(sb.received_at)), SUM(sb.q * sb.unit_cost) DESC, p.id
		   LIMIT `+strconv.Itoa(slowItemsLimit), cutoff, historical)
	if err != nil {
		return nil, err
	}
	defer slow.Close()
	for slow.Next() {
		var it SlowItem
		if err := slow.Scan(&it.ProductID, &it.ProductName, &it.QtyBase, &it.Value, &it.LastSoldAt, &it.DaysIdle); err != nil {
			return nil, err
		}
		if it.LastSoldAt != nil {
			t := it.LastSoldAt.UTC()
			it.LastSoldAt = &t
		}
		out.SlowItems = append(out.SlowItems, it)
	}
	return out, slow.Err()
}

func (s *Service) handleStockValue(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	group := q.Get("group_by")
	if group == "" {
		group = "category"
	}
	now := time.Now().In(vnZone)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, vnZone)
	asOf := today
	if v := q.Get("as_of"); v != "" {
		t, err := time.ParseInLocation("2006-01-02", v, vnZone)
		if err != nil {
			return bad("as_of", "must be YYYY-MM-DD")
		}
		if t.After(today) {
			return bad("as_of", "must not be in the future")
		}
		asOf = t
	}
	res, err := s.StockValue(r.Context(), group, asOf, today)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, res)
	return nil
}
