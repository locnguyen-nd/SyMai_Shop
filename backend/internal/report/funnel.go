package report

import (
	"net/http"
	"time"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// FunnelRow là 1 dòng của /reports/store-funnel; mỗi bước đếm session_id duy nhất.
type FunnelRow struct {
	Key           string `json:"key"`
	ViewItem      int64  `json:"view_item"`
	AddToCart     int64  `json:"add_to_cart"`
	BeginCheckout int64  `json:"begin_checkout"`
	Purchase      int64  `json:"purchase"`
}

// handleFunnel: GET /reports/store-funnel?from&to&group_by=day|source (OWNER, gắn ở Mount).
func (s *Service) handleFunnel(w http.ResponseWriter, r *http.Request) error {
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
	key := `to_char(occurred_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD')`
	order := "k"
	switch q.Get("group_by") {
	case "", "day":
	case "source":
		key = `COALESCE(NULLIF(utm->>'utm_source',''), NULLIF(utm->>'ref',''), '(direct)')`
		order = "count(DISTINCT session_id) FILTER (WHERE name='view_item') DESC, k"
	default:
		return bad("group_by", "must be day or source")
	}
	rows, err := s.pool.Query(r.Context(),
		`SELECT `+key+` AS k,
		        count(DISTINCT session_id) FILTER (WHERE name='view_item'),
		        count(DISTINCT session_id) FILTER (WHERE name='add_to_cart'),
		        count(DISTINCT session_id) FILTER (WHERE name='begin_checkout'),
		        count(DISTINCT session_id) FILTER (WHERE name='purchase')
		   FROM store_events WHERE occurred_at >= $1 AND occurred_at < $2 GROUP BY k ORDER BY `+order, from, to.AddDate(0, 0, 1))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []FunnelRow{}
	var tot FunnelRow
	tot.Key = "total"
	for rows.Next() {
		var f FunnelRow
		if err := rows.Scan(&f.Key, &f.ViewItem, &f.AddToCart, &f.BeginCheckout, &f.Purchase); err != nil {
			return err
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// tổng theo session duy nhất toàn kỳ (không cộng dồn các dòng để tránh đếm trùng session qua nhiều ngày/nguồn)
	if err := s.pool.QueryRow(r.Context(),
		`SELECT count(DISTINCT session_id) FILTER (WHERE name='view_item'), count(DISTINCT session_id) FILTER (WHERE name='add_to_cart'),
		        count(DISTINCT session_id) FILTER (WHERE name='begin_checkout'), count(DISTINCT session_id) FILTER (WHERE name='purchase')
		   FROM store_events WHERE occurred_at >= $1 AND occurred_at < $2`, from, to.AddDate(0, 0, 1)).
		Scan(&tot.ViewItem, &tot.AddToCart, &tot.BeginCheckout, &tot.Purchase); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"rows": out, "totals": tot})
	return nil
}
