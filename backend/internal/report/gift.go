package report

import (
	"net/http"
	"time"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// GiftCostRow là một dòng /reports/gift-cost: chi phí quà (giá vốn FEFO của quà đã xuất, trừ phần trả về kho) theo KM.
type GiftCostRow struct {
	PromotionID   int64  `json:"promotion_id"`
	PromotionName string `json:"promotion_name"`
	Orders        int64  `json:"orders"`
	CostVND       int64  `json:"cost_vnd"`
}

// GET /reports/gift-cost?from=&to= (OWNER): đơn COMPLETED trong khoảng, theo chương trình tặng quà.
func (s *Service) handleGiftCost(w http.ResponseWriter, r *http.Request) error {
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
	if to.Before(from) || to.Sub(from) > maxRangeDays*24*time.Hour {
		return bad("to", "must be within [from, from+366 days]")
	}
	rows, err := s.pool.Query(r.Context(),
		`SELECT pr.id, pr.name, count(DISTINCT o.id),
		        COALESCE(sum((b.base_qty - b.returned_qty)::bigint * b.unit_cost), 0)::bigint
		   FROM order_items i
		   JOIN orders o ON o.id = i.order_id AND o.status = 'COMPLETED'
		   JOIN promotions pr ON pr.id = i.promotion_id
		   LEFT JOIN order_item_batches b ON b.order_item_id = i.id
		  WHERE i.is_gift AND COALESCE(o.completed_at, o.created_at) >= $1 AND COALESCE(o.completed_at, o.created_at) < $2
		  GROUP BY pr.id, pr.name ORDER BY 4 DESC, pr.id`, from, to.AddDate(0, 0, 1))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []GiftCostRow{}
	for rows.Next() {
		var g GiftCostRow
		if err := rows.Scan(&g.PromotionID, &g.PromotionName, &g.Orders, &g.CostVND); err != nil {
			return err
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"rows": out})
	return nil
}
