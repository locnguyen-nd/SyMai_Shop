package promo

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// PublicGift là một quà hiển thị trên card sản phẩm.
type PublicGift struct {
	Name     string  `json:"name"`
	Qty      int64   `json:"qty"`
	ImageURL *string `json:"image_url"`
}

// PublicPromo là KM tặng quà hiển thị ở StoreProduct.gift_promos.
type PublicPromo struct {
	PromotionID int64        `json:"promotion_id"`
	Name        string       `json:"name"`
	Summary     string       `json:"summary"`
	Gifts       []PublicGift `json:"gifts"`
	EndsAt      time.Time    `json:"ends_at"`
}

// ForUnits trả KM quà đang chạy (kênh WEB, còn quota) mà các đơn vị đó là điều kiện mua, theo unit_id; mỗi KM xuất hiện
// ở mọi unit điều kiện của nó. imageURL đổi key ảnh thành URL (nil -> null). Số truy vấn cố định (≤ 3).
func ForUnits(ctx context.Context, q Querier, unitIDs []int64, imageURL func(string) string) (map[int64][]PublicPromo, error) {
	out := map[int64][]PublicPromo{}
	if len(unitIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx,
		`SELECT DISTINCT p.id FROM promotions p JOIN promotion_buy_conditions c ON c.promotion_id = p.id
		  WHERE c.unit_id = ANY($1) AND p.type = 'GIFT' AND p.is_active AND 'WEB'::order_channel = ANY(p.channels)
		    AND p.starts_at <= now() AND p.ends_at > now() AND (p.gift_quota IS NULL OR p.gift_given < p.gift_quota)`, unitIDs)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return out, nil
	}
	drows, err := q.Query(ctx, `SELECT `+promoCols+`, p.ends_at FROM promotions p WHERE p.id = ANY($1) ORDER BY p.priority DESC, p.id`, ids)
	if err != nil {
		return nil, err
	}
	var defs []*promoDef
	ends := map[int64]time.Time{}
	for drows.Next() {
		var d promoDef
		var prio, maxRep, given int32
		var quota *int32
		var end time.Time
		if err := drows.Scan(&d.id, &d.name, &prio, &d.minOrder, &d.repeatable, &maxRep, &quota, &given, &d.onOut, &end); err != nil {
			drows.Close()
			return nil, err
		}
		d.priority, d.maxRepeat = int64(prio), int64(maxRep)
		defs = append(defs, &d)
		ends[d.id] = end.UTC()
	}
	drows.Close()
	if err := drows.Err(); err != nil {
		return nil, err
	}
	if err := loadDefs(ctx, q, defs); err != nil {
		return nil, err
	}
	want := map[int64]bool{}
	for _, u := range unitIDs {
		want[u] = true
	}
	for _, d := range defs {
		if !d.usable() {
			continue
		}
		pp := PublicPromo{PromotionID: d.id, Name: d.name, Summary: d.summary(), EndsAt: ends[d.id], Gifts: []PublicGift{}}
		for _, g := range d.gifts {
			pg := PublicGift{Name: g.productName, Qty: g.qty}
			if g.imageKey != "" && imageURL != nil {
				u := imageURL(g.imageKey)
				pg.ImageURL = &u
			}
			pp.Gifts = append(pp.Gifts, pg)
		}
		for _, c := range d.conds {
			if want[c.unitID] {
				out[c.unitID] = append(out[c.unitID], pp)
			}
		}
	}
	return out, nil
}

// summary: "Mua 2 thùng tặng 1 khăn" / "Mua 2 thùng và đủ 500.000đ tặng ...".
func (d *promoDef) summary() string {
	var buy []string
	for _, c := range d.conds {
		buy = append(buy, fmt.Sprintf("%d %s", c.minQty, strings.ToLower(c.unitName)))
	}
	s := "Mua " + strings.Join(buy, " + ")
	if d.minOrder > 0 {
		if len(buy) == 0 {
			s = "Đơn từ " + fmtVND(d.minOrder)
		} else {
			s += " và đủ " + fmtVND(d.minOrder)
		}
	}
	return s + " tặng " + d.giftSummary()
}
