package campaign

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Trang Chiến dịch (hub): gộp 5 loại (vòng quay/quay số, tặng quà, khuyến mãi, flash sale, voucher)
// về một nguồn trạng thái và chỉ số, tính ở server bằng truy vấn tổng hợp (không N+1).
//
//	GET /admin/campaigns/overview  — số lượng theo trạng thái/loại, KPI, chiến dịch sắp hết hạn
//	GET /admin/campaigns/unified   — danh sách hợp nhất, lọc status/kind/q, phân trang cursor

// Loại và trạng thái chuẩn hóa của hub.
const (
	HubWheel   = "wheel"
	HubGift    = "gift"
	HubPromo   = "promo"
	HubFlash   = "flash"
	HubVoucher = "voucher"
)

var hubKinds = []string{HubWheel, HubGift, HubPromo, HubFlash, HubVoucher}
var hubStatuses = []string{"running", "upcoming", "ended", "paused", "draft"}

// expiringWithin: "sắp hết hạn" = đang chạy và còn ≤ 3 ngày.
const expiringWithin = 3 * 24 * time.Hour

// hubCTE trả CTE `hub` (một dòng/chiến dịch): kind, id, name, status, starts_at, ends_at, m_label, m_value, m_total.
// Trạng thái: hết hạn ưu tiên, rồi tắt/tạm dừng, rồi chưa tới giờ (khớp logic hiển thị cũ ở client).
const hubCTE = `
WITH hub AS (
  SELECT 'wheel'::text AS kind, c.id, c.name, c.starts_at, c.ends_at,
         CASE c.status::text WHEN 'DRAFT' THEN 'draft' WHEN 'PAUSED' THEN 'paused'
              ELSE CASE WHEN c.status::text = 'ENDED' OR c.ends_at <= now() THEN 'ended'
                        WHEN c.starts_at > now() THEN 'upcoming' ELSE 'running' END END AS status,
         CASE WHEN c.kind::text = 'WHEEL' THEN 'budget' ELSE 'numbers' END AS m_label,
         CASE WHEN c.kind::text = 'WHEEL' THEN c.spent_budget
              ELSE (SELECT count(*) FROM campaign_numbers n WHERE n.campaign_id = c.id) END::bigint AS m_value,
         CASE WHEN c.kind::text = 'WHEEL' THEN NULLIF(c.total_budget, 0)
              WHEN c.number_min IS NOT NULL AND c.number_max IS NOT NULL THEN (c.number_max - c.number_min + 1)::bigint END AS m_total,
         c.total_budget AS budget_total, c.spent_budget AS budget_spent, c.kind::text = 'WHEEL' AS is_wheel
    FROM campaigns c
  UNION ALL
  SELECT CASE p.type::text WHEN 'GIFT' THEN 'gift' WHEN 'FLASH_SALE' THEN 'flash' ELSE 'promo' END,
         p.id, p.name, p.starts_at, p.ends_at,
         CASE WHEN p.ends_at <= now() THEN 'ended' WHEN NOT p.is_active THEN 'paused'
              WHEN p.starts_at > now() THEN 'upcoming' ELSE 'running' END,
         CASE p.type::text WHEN 'GIFT' THEN 'gifts' WHEN 'FLASH_SALE' THEN 'slots' ELSE 'items' END,
         CASE p.type::text WHEN 'GIFT' THEN p.gift_given
              WHEN 'FLASH_SALE' THEN COALESCE((SELECT sum(i.sold_qty) FROM promotion_items i WHERE i.promotion_id = p.id), 0)
              ELSE (SELECT count(*) FROM promotion_items i WHERE i.promotion_id = p.id) END::bigint,
         CASE p.type::text WHEN 'GIFT' THEN p.gift_quota::bigint
              WHEN 'FLASH_SALE' THEN (SELECT CASE WHEN count(*) > 0 AND count(i.qty_limit) = count(*) THEN sum(i.qty_limit) END
                                        FROM promotion_items i WHERE i.promotion_id = p.id)::bigint END,
         0::bigint, 0::bigint, false
    FROM promotions p
  UNION ALL
  SELECT 'voucher', v.id, v.code::text || ' · ' || v.name, v.starts_at, v.ends_at,
         CASE WHEN v.ends_at <= now() THEN 'ended' WHEN NOT v.is_active THEN 'paused'
              WHEN v.starts_at > now() THEN 'upcoming' ELSE 'running' END,
         'uses', v.used_count::bigint, v.usage_limit::bigint, 0::bigint, 0::bigint, false
    FROM vouchers v
)`

// HubMetric là chỉ số chính theo loại; Label là mã (budget|numbers|gifts|items|slots|uses) để client tự định dạng.
type HubMetric struct {
	Label string `json:"label"`
	Value int64  `json:"value"`
	Total *int64 `json:"total"`
}

// HubRow là một dòng danh sách hợp nhất.
type HubRow struct {
	Kind        string    `json:"kind"`
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Status      string    `json:"status"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	Metric      HubMetric `json:"headline_metric"`
	ProgressPct *int      `json:"progress_pct"`
}

// HubKPIs là 4 chỉ số tổng quan.
type HubKPIs struct {
	Participations  int64 `json:"participations"`   // lượt quay + số đã cấp + lượt dùng voucher, 30 ngày
	Revenue30d      int64 `json:"revenue_30d"`      // VND, đơn có dùng chiến dịch (voucher/khuyến mãi/quà), không tính đơn hủy/trả
	BudgetRemaining int64 `json:"budget_remaining"` // VND, ngân sách còn lại của vòng quay đang chạy
	ExpiringSoon    int64 `json:"expiring_soon"`
}

// HubEnding là chiến dịch sắp hết hạn.
type HubEnding struct {
	Kind   string    `json:"kind"`
	ID     int64     `json:"id"`
	Name   string    `json:"name"`
	EndsAt time.Time `json:"ends_at"`
}

// HubOverview là kết quả GET /admin/campaigns/overview.
type HubOverview struct {
	Counts     map[string]int            `json:"counts"`
	ByKind     map[string]map[string]int `json:"by_kind"`
	KPIs       HubKPIs                   `json:"kpis"`
	EndingSoon []HubEnding               `json:"ending_soon"`
}

func progressPct(m HubMetric) *int {
	if m.Total == nil || *m.Total <= 0 {
		return nil
	}
	p := int(m.Value * 100 / *m.Total)
	if p > 100 {
		p = 100
	}
	return &p
}

// Overview tính tổng quan hub.
func (s *Service) Overview(ctx context.Context) (*HubOverview, error) {
	o := &HubOverview{Counts: map[string]int{}, ByKind: map[string]map[string]int{}, EndingSoon: []HubEnding{}}
	for _, st := range hubStatuses {
		o.Counts[st] = 0
	}
	for _, k := range hubKinds {
		o.ByKind[k] = map[string]int{}
		for _, st := range hubStatuses {
			o.ByKind[k][st] = 0
		}
	}
	rows, err := s.pool.Query(ctx, hubCTE+` SELECT kind, status, count(*) FROM hub GROUP BY kind, status`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k, st string
		var n int
		if err := rows.Scan(&k, &st, &n); err != nil {
			rows.Close()
			return nil, err
		}
		o.Counts[st] += n
		o.ByKind[k][st] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := s.pool.QueryRow(ctx, hubCTE+`
		SELECT COALESCE(sum(GREATEST(budget_total - budget_spent, 0)) FILTER (WHERE is_wheel AND status = 'running'), 0)::bigint,
		       count(*) FILTER (WHERE status = 'running' AND ends_at <= now() + $1::interval)
		  FROM hub`, expiringWithin.String()).Scan(&o.KPIs.BudgetRemaining, &o.KPIs.ExpiringSoon); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM campaign_spins WHERE created_at >= now() - interval '30 days')
		     + (SELECT count(*) FROM campaign_numbers WHERE created_at >= now() - interval '30 days')
		     + (SELECT count(*) FROM voucher_redemptions WHERE created_at >= now() - interval '30 days' AND released_at IS NULL),
		       COALESCE((SELECT sum(o.total) FROM orders o
		                  WHERE o.created_at >= now() - interval '30 days' AND o.status NOT IN ('CANCELLED','RETURNED')
		                    AND (o.voucher_id IS NOT NULL OR EXISTS (SELECT 1 FROM order_items i WHERE i.order_id = o.id AND i.promotion_id IS NOT NULL))), 0)::bigint`).
		Scan(&o.KPIs.Participations, &o.KPIs.Revenue30d); err != nil {
		return nil, err
	}

	er, err := s.pool.Query(ctx, hubCTE+` SELECT kind, id, name, ends_at FROM hub
		WHERE status = 'running' AND ends_at <= now() + $1::interval ORDER BY ends_at, kind, id LIMIT 5`, expiringWithin.String())
	if err != nil {
		return nil, err
	}
	defer er.Close()
	for er.Next() {
		var e HubEnding
		if err := er.Scan(&e.Kind, &e.ID, &e.Name, &e.EndsAt); err != nil {
			return nil, err
		}
		o.EndingSoon = append(o.EndingSoon, e)
	}
	return o, er.Err()
}

// HubFilter lọc danh sách hợp nhất.
type HubFilter struct {
	Status, Kind, Q string
	Limit, Offset   int
}

// Unified trả danh sách hợp nhất (đang chạy trước, rồi sắp chạy, tạm dừng, nháp, đã kết thúc; cùng trạng thái: hết hạn sớm trước,
// đã kết thúc: mới nhất trước) và cờ còn trang sau.
func (s *Service) Unified(ctx context.Context, f HubFilter) ([]HubRow, bool, error) {
	rows, err := s.pool.Query(ctx, hubCTE+`
		SELECT kind, id, name, status, starts_at, ends_at, m_label, m_value, m_total FROM hub
		 WHERE ($1 = '' OR status = $1) AND ($2 = '' OR kind = $2) AND ($3 = '' OR name ILIKE '%' || $3 || '%')
		 ORDER BY CASE status WHEN 'running' THEN 0 WHEN 'upcoming' THEN 1 WHEN 'paused' THEN 2 WHEN 'draft' THEN 3 ELSE 4 END,
		          CASE WHEN status = 'ended' THEN -extract(epoch FROM ends_at) ELSE extract(epoch FROM ends_at) END,
		          kind, id
		 LIMIT $4 OFFSET $5`, f.Status, f.Kind, escapeLike(f.Q), f.Limit+1, f.Offset)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []HubRow{}
	for rows.Next() {
		var r HubRow
		if err := rows.Scan(&r.Kind, &r.ID, &r.Name, &r.Status, &r.StartsAt, &r.EndsAt, &r.Metric.Label, &r.Metric.Value, &r.Metric.Total); err != nil {
			return nil, false, err
		}
		r.ProgressPct = progressPct(r.Metric)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(out) > f.Limit
	if more {
		out = out[:f.Limit]
	}
	return out, more, nil
}

func escapeLike(q string) string {
	q = strings.TrimSpace(q)
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
}

func (s *Service) hOverview(w http.ResponseWriter, r *http.Request) error {
	o, err := s.Overview(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, o)
	return nil
}

func inList(v string, list []string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Service) hUnified(w http.ResponseWriter, r *http.Request) error {
	qs := r.URL.Query()
	f := HubFilter{Status: qs.Get("status"), Kind: qs.Get("kind"), Q: qs.Get("q"), Limit: 50}
	if f.Status != "" && !inList(f.Status, hubStatuses) {
		return bad("status", "must be running, upcoming, ended, paused or draft")
	}
	if f.Kind != "" && !inList(f.Kind, hubKinds) {
		return bad("kind", "must be wheel, gift, promo, flash or voucher")
	}
	if v := qs.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return bad("limit", "must be 1..200")
		}
		f.Limit = n
	}
	if c := qs.Get("cursor"); c != "" {
		raw, err := base64.RawURLEncoding.DecodeString(c)
		n, err2 := strconv.Atoi(string(raw))
		if err != nil || err2 != nil || n < 0 {
			return bad("cursor", "invalid cursor")
		}
		f.Offset = n
	}
	items, more, err := s.Unified(r.Context(), f)
	if err != nil {
		return err
	}
	var next *string
	if more {
		c := base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(f.Offset + f.Limit)))
		next = &c
	}
	httpx.WritePage(w, items, next)
	return nil
}
