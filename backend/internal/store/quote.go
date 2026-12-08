package store

import (
	"net/http"
	"strconv"
	"time"

	"github.com/symaishop/symaishop/internal/platform/httpx"
	giftpromo "github.com/symaishop/symaishop/internal/promo"
)

const (
	quoteWindow = time.Minute
	quoteMaxIP  = 60
)

// handleQuote: POST /store/cart/quote. Giá web + quà tặng (kênh WEB), không cần đăng nhập, không lưu gì.
func (s *Service) handleQuote(w http.ResponseWriter, r *http.Request) error {
	if !s.quoteLim.hit("ip:"+clientIP(r), quoteMaxIP, quoteWindow, s.now()) {
		return tooMany("too many quote requests, try again later")
	}
	var in giftpromo.QuoteIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	items, err := giftpromo.ValidateQuoteIn(&in)
	if err != nil {
		return err
	}
	ctx := r.Context()
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.UnitID
	}
	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.product_id, u.name, u.factor, u.price, u.web_price, u.compare_at_price
		   FROM product_units u JOIN products p ON p.id = u.product_id
		  WHERE u.id = ANY($1) AND u.is_sellable AND u.is_web_visible AND p.is_active AND p.is_web_visible AND NOT p.is_gift_only`, ids)
	if err != nil {
		return err
	}
	units := map[int64]unitRow{}
	for rows.Next() {
		var u unitRow
		var f int32
		if err := rows.Scan(&u.id, &u.productID, &u.name, &f, &u.price, &u.webPrice, &u.compareAt); err != nil {
			rows.Close()
			return err
		}
		u.factor = int64(f)
		units[u.id] = u
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	ps, err := loadPromos(ctx, s.pool, ids, false)
	if err != nil {
		return err
	}
	lines := make([]giftpromo.QuoteLine, 0, len(items))
	cart := make([]giftpromo.CartLine, 0, len(items))
	for i, it := range items {
		u, ok := units[it.UnitID]
		if !ok {
			return fieldErr("items["+strconv.Itoa(i)+"].unit_id", "product unit not available")
		}
		price, pr := pickPrice(u, ps[u.id], it.Qty)
		l := giftpromo.QuoteLine{UnitID: it.UnitID, Qty: it.Qty, UnitPrice: price, LineTotal: price * it.Qty}
		if pr != nil {
			id := pr.promoID
			l.PromotionID = &id
		}
		lines = append(lines, l)
		cart = append(cart, giftpromo.CartLine{UnitID: it.UnitID, Qty: it.Qty, UnitPrice: price})
	}
	res, err := giftpromo.Apply(ctx, s.pool, "WEB", cart)
	if err != nil {
		return err
	}
	q := giftpromo.BuildQuote(lines, res, func(k string) string { return s.cfg.PublicBaseURL + "/" + k })
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, q)
	return nil
}
