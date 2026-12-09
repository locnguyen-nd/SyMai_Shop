// Package report: báo cáo bán hàng cho OWNER (doanh thu, giá vốn, lãi gộp).
package report

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// maxRangeDays giới hạn khoảng báo cáo để truy vấn không quét cả bảng.
const maxRangeDays = 366

// Row là một dòng của /reports/sales.
type Row struct {
	Key         string `json:"key"`
	Orders      int64  `json:"orders"`
	Revenue     int64  `json:"revenue"`
	Cogs        int64  `json:"cogs"`
	GrossProfit int64  `json:"gross_profit"`
}

// Service truy vấn báo cáo.
type Service struct{ pool *pgxpool.Pool }

// NewService tạo Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Mount gắn /reports/sales (chỉ OWNER vì có giá vốn).
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner))
		g.Get("/reports/sales", httpx.Handle(svc.handleSales))
		g.Get("/reports/store-funnel", httpx.Handle(svc.handleFunnel))
		g.Get("/reports/batch-profit", httpx.Handle(svc.handleBatchProfit))
		g.Get("/reports/stock-value", httpx.Handle(svc.handleStockValue))
		g.Get("/reports/gift-cost", httpx.Handle(svc.handleGiftCost))
	})
}

func (s *Service) handleSales(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	bad := func(f, m string) error { return httpx.Validation(httpx.FieldError{Field: f, Message: m}) }
	from, err := time.ParseInLocation("2006-01-02", q.Get("from"), vnZone)
	if err != nil {
		return bad("from", "required, YYYY-MM-DD")
	}
	to, err := time.ParseInLocation("2006-01-02", q.Get("to"), vnZone)
	if err != nil {
		return bad("to", "required, YYYY-MM-DD")
	}
	if to.Before(from) {
		return bad("to", "must not be before from")
	}
	if to.Sub(from) > maxRangeDays*24*time.Hour {
		return bad("to", "range too long (max 366 days)")
	}
	group := q.Get("group_by")
	if group == "" {
		group = "day"
	}
	rows, err := s.Sales(r.Context(), from, to, group)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"rows": rows})
	return nil
}

// Sales tổng hợp đơn COMPLETED trong [from, to] (ngày VN, gồm cả ngày to) theo group (day|channel|method|product).
func (s *Service) Sales(ctx context.Context, from, to time.Time, group string) ([]Row, error) {
	start, end := from, to.AddDate(0, 0, 1)
	const when = `COALESCE(o.completed_at, o.created_at)`
	var sql string
	switch group {
	case "day":
		sql = `SELECT to_char(` + when + ` AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD') AS k, count(*), COALESCE(sum(o.total),0)::bigint, COALESCE(sum(o.cogs_amount),0)::bigint
		         FROM orders o WHERE o.status = 'COMPLETED' AND ` + when + ` >= $1 AND ` + when + ` < $2 GROUP BY k ORDER BY k`
	case "channel":
		sql = `SELECT o.channel::text AS k, count(*), COALESCE(sum(o.total),0)::bigint, COALESCE(sum(o.cogs_amount),0)::bigint
		         FROM orders o WHERE o.status = 'COMPLETED' AND ` + when + ` >= $1 AND ` + when + ` < $2 GROUP BY k ORDER BY k`
	case "method":
		// Giá vốn chia theo tỷ lệ số tiền của từng phương thức trên tổng đơn.
		sql = `SELECT p.method::text AS k, count(DISTINCT o.id), COALESCE(sum(p.amount),0)::bigint,
		              COALESCE(round(sum(o.cogs_amount::numeric * p.amount / NULLIF(o.total,0))),0)::bigint
		         FROM orders o JOIN payments p ON p.order_id = o.id AND p.amount > 0
		        WHERE o.status = 'COMPLETED' AND ` + when + ` >= $1 AND ` + when + ` < $2 GROUP BY k ORDER BY k`
	case "product":
		sql = `SELECT i.product_name AS k, count(DISTINCT o.id), COALESCE(sum(i.line_total),0)::bigint, COALESCE(sum(i.cogs_amount),0)::bigint
		         FROM orders o JOIN order_items i ON i.order_id = o.id
		        WHERE o.status = 'COMPLETED' AND ` + when + ` >= $1 AND ` + when + ` < $2
		        GROUP BY i.product_id, i.product_name ORDER BY sum(i.line_total) DESC, i.product_name LIMIT 500`
	default:
		return nil, httpx.Validation(httpx.FieldError{Field: "group_by", Message: "must be day, channel, method or product"})
	}
	rs, err := s.pool.Query(ctx, sql, start, end)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	got := map[string]Row{}
	var order []string
	for rs.Next() {
		var r Row
		if err := rs.Scan(&r.Key, &r.Orders, &r.Revenue, &r.Cogs); err != nil {
			return nil, err
		}
		r.GrossProfit = r.Revenue - r.Cogs
		got[r.Key] = r
		order = append(order, r.Key)
	}
	if err := rs.Err(); err != nil {
		return nil, err
	}
	out := make([]Row, 0, len(order))
	if group == "day" { // điền ngày trống = 0 để biểu đồ liền mạch
		for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
			k := d.Format("2006-01-02")
			if r, ok := got[k]; ok {
				out = append(out, r)
			} else {
				out = append(out, Row{Key: k})
			}
		}
		return out, nil
	}
	for _, k := range order {
		out = append(out, got[k])
	}
	return out, nil
}
