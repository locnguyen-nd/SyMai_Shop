package store_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// TASK-P-01: quà tặng ở storefront (quote, đặt hàng, gift_promos, hàng chỉ làm quà, đồng thời). Cần TEST_DATABASE_URL.

func (e *env) giftPromo(name string, buy int64, minQty int, gift int64, giftQty int, repeatable bool, maxRepeat int, quota int, onOut string) int64 {
	e.t.Helper()
	var q any
	if quota >= 0 {
		q = quota
	}
	id := e.one(`INSERT INTO promotions (slug,name,type,channels,starts_at,ends_at,is_active,repeatable,max_repeat,gift_quota,on_gift_out)
	             VALUES ($1,$1,'GIFT','{WEB,POS}', now() - interval '1 hour', now() + interval '1 day', true, $2, $3, $4, $5) RETURNING id`,
		name, repeatable, maxRepeat, q, onOut)
	e.exec(`INSERT INTO promotion_buy_conditions (promotion_id, unit_id, min_qty) VALUES ($1,$2,$3)`, id, buy, minQty)
	e.exec(`INSERT INTO promotion_gifts (promotion_id, unit_id, qty) VALUES ($1,$2,$3)`, id, gift, giftQty)
	return id
}

func (e *env) quote(items string) (int, map[string]any) {
	e.t.Helper()
	rec := e.do("POST", "/store/cart/quote", `{"items":`+items+`}`, map[string]string{"Content-Type": "application/json"})
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func items(unit int64, qty int) string { return fmt.Sprintf(`[{"unit_id":%d,"qty":%d}]`, unit, qty) }

func TestGift_QuoteHintsAndGifts(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed("ga", 50), e.seed("gg", 10)
	e.giftPromo("mua-2-tang-1", a.lon, 2, g.lon, 1, true, 3, -1, "SKIP")

	code, m := e.quote(items(a.lon, 5)) // k = min(5/2, 3) = 2
	if code != 200 {
		t.Fatalf("quote %d %v", code, m)
	}
	gifts := m["gifts"].([]any)
	if len(gifts) != 1 || gifts[0].(map[string]any)["qty"].(float64) != 2 || int64(gifts[0].(map[string]any)["unit_id"].(float64)) != g.lon {
		t.Fatalf("gifts %v", gifts)
	}
	if m["subtotal"].(float64) != 125000 || m["total"].(float64) != 125000 || m["discount_amount"].(float64) != 0 {
		t.Fatalf("totals %v", m)
	}
	line := m["lines"].([]any)[0].(map[string]any)
	if line["unit_price"].(float64) != 25000 || line["line_total"].(float64) != 125000 || line["promotion_id"] != nil {
		t.Fatalf("line %v", line)
	}
	if gifts[0].(map[string]any)["image_url"] != "https://img.test/p/1/a.webp" {
		t.Fatalf("gift image %v", gifts[0])
	}

	// thiếu 1 lon: không quà, có gợi ý
	code, m = e.quote(items(a.lon, 1))
	if code != 200 || len(m["gifts"].([]any)) != 0 {
		t.Fatalf("1 lon: %d %v", code, m)
	}
	hints := m["hints"].([]any)
	if len(hints) != 1 || hints[0].(map[string]any)["missing_qty"].(float64) != 1 || !strings.Contains(hints[0].(map[string]any)["message"].(string), "Mua thêm 1") {
		t.Fatalf("hints %v", hints)
	}
	// validate
	if code, _ = e.quote(`[]`); code != 422 {
		t.Fatalf("empty items: %d", code)
	}
}

func TestGift_OrderInsertsGiftLineAndReservation(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed("oa", 50), e.seed("og", 10)
	promo := e.giftPromo("o-km", a.lon, 2, g.lon, 1, true, 3, -1, "SKIP")
	code, m := e.order(orderBody(nextPhone(), items(a.lon, 5)), "10.1.0.1")
	if code != 201 {
		t.Fatalf("order %d %v", code, m)
	}
	if m["total"].(float64) != 125000 {
		t.Fatalf("gift must not change total: %v", m["total"])
	}
	oid := e.one(`SELECT id FROM orders WHERE code=$1`, m["code"])
	if n := e.one(`SELECT qty FROM order_items WHERE order_id=$1 AND is_gift AND unit_price=0 AND line_total=0 AND promotion_id=$2`, oid, promo); n != 2 {
		t.Fatalf("gift qty %d", n)
	}
	if n := e.one(`SELECT qty_reserved FROM product_stock WHERE product_id=$1`, g.id); n != 2 {
		t.Fatalf("gift reserved %d", n)
	}
	if n := e.one(`SELECT base_qty FROM stock_reservations WHERE order_id=$1 AND product_id=$2`, oid, g.id); n != 2 {
		t.Fatalf("gift reservation %d", n)
	}
	if n := e.one(`SELECT gift_given FROM promotions WHERE id=$1`, promo); n != 2 {
		t.Fatalf("gift_given %d", n)
	}
	// tra cứu đơn có is_gift
	_, lk, _ := e.getJSON(fmt.Sprintf("/store/orders/lookup?code=%s&phone_last4=%s", m["code"], lastDigits(e, oid)))
	var gift int
	for _, it := range lk["items"].([]any) {
		if it.(map[string]any)["is_gift"] == true {
			gift++
		}
	}
	if gift != 1 {
		t.Fatalf("lookup items %v", lk["items"])
	}
}

func lastDigits(e *env, orderID int64) string {
	var p string
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT right(customer_phone,4) FROM orders WHERE id=$1`, orderID).Scan(&p); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func TestGift_BlockWhenOut(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed("ba", 50), e.seed("bg", 10)
	e.giftPromo("b-km", a.lon, 2, g.lon, 1, false, 1, 1, "BLOCK")
	if code, m := e.order(orderBody(nextPhone(), items(a.lon, 2)), "10.2.0.1"); code != 201 {
		t.Fatalf("first: %d %v", code, m)
	}
	code, m := e.order(orderBody(nextPhone(), items(a.lon, 2)), "10.2.0.2")
	if code != 409 || m["code"] != "GIFT_OUT_OF_STOCK" {
		t.Fatalf("BLOCK: %d %v", code, m)
	}
	if n := e.one(`SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("blocked order must not be created, orders=%d", n)
	}
	// quote cũng 409 để giỏ báo trước
	if code, _ := e.quote(items(a.lon, 2)); code != 409 {
		t.Fatalf("quote BLOCK: %d", code)
	}
}

func TestGift_SkipReturnsWarningAndStillOrders(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed("sa", 50), e.seed("sg", 0) // quà hết tồn
	e.giftPromo("s-km", a.lon, 2, g.lon, 1, false, 1, -1, "SKIP")
	code, m := e.quote(items(a.lon, 2))
	if code != 200 || len(m["gifts"].([]any)) != 0 {
		t.Fatalf("quote %d %v", code, m)
	}
	w := m["warnings"].([]any)
	if len(w) != 1 || w[0].(map[string]any)["code"] != "GIFT_OUT" {
		t.Fatalf("warnings %v", w)
	}
	if code, m := e.order(orderBody(nextPhone(), items(a.lon, 2)), "10.3.0.1"); code != 201 {
		t.Fatalf("SKIP must still accept the order: %d %v", code, m)
	}
	if n := e.one(`SELECT count(*) FROM order_items WHERE is_gift`); n != 0 {
		t.Fatalf("gift rows %d", n)
	}
}

func TestGift_ProductGiftPromosAndGiftOnlyHidden(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed("pa", 50), e.seed("pg", 10)
	e.giftPromo("p-km", a.lon, 2, g.lon, 1, false, 1, -1, "SKIP")
	code, m, _ := e.getJSON("/store/products/pa")
	if code != 200 {
		t.Fatalf("product %d", code)
	}
	gp := m["gift_promos"].([]any)
	if len(gp) != 1 {
		t.Fatalf("gift_promos %v", gp)
	}
	p0 := gp[0].(map[string]any)
	if !strings.HasPrefix(p0["summary"].(string), "Mua 2 lon tặng") || p0["ends_at"] == nil || len(p0["gifts"].([]any)) != 1 {
		t.Fatalf("promo %v", p0)
	}
	if _, m2, _ := e.getJSON("/store/products/pg"); m2["gift_promos"] == nil || len(m2["gift_promos"].([]any)) != 0 {
		t.Fatalf("gift product itself must have gift_promos []: %v", m2["gift_promos"])
	}
	// hàng chỉ làm quà: ẩn khỏi catalog/product/availability, không đặt được
	e.exec(`UPDATE products SET is_gift_only = true WHERE id=$1`, g.id)
	_, cat, _ := e.getJSON("/store/catalog")
	for _, it := range cat["items"].([]any) {
		if it.(map[string]any)["slug"] == "pg" {
			t.Fatal("gift-only product listed in catalog")
		}
	}
	if code, _, _ := e.getJSON("/store/products/pg"); code != 404 {
		t.Fatalf("gift-only product page %d", code)
	}
	if code, _ := e.order(orderBody(nextPhone(), items(g.lon, 1)), "10.4.0.1"); code != 422 {
		t.Fatalf("ordering gift-only unit: %d", code)
	}
	// vẫn được tặng khi mua hàng chính
	if code, m := e.order(orderBody(nextPhone(), items(a.lon, 2)), "10.4.0.2"); code != 201 {
		t.Fatalf("order %d %v", code, m)
	}
	if n := e.one(`SELECT count(*) FROM order_items WHERE is_gift AND product_id=$1`, g.id); n != 1 {
		t.Fatalf("gift-only product must still be given: %d", n)
	}
}

func TestGift_PromoExcludedProductEarnsNothing(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed("xa", 50), e.seed("xg", 10)
	e.giftPromo("x-km", a.lon, 2, g.lon, 1, false, 1, -1, "SKIP")
	e.exec(`UPDATE products SET promo_excluded = true WHERE id=$1`, a.id)
	_, m := e.quote(items(a.lon, 4))
	if len(m["gifts"].([]any)) != 0 {
		t.Fatalf("promo_excluded product must not earn gifts: %v", m["gifts"])
	}
}

func TestGift_ConcurrentQuotaAndStock(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed("ca", 100), e.seed("cg", 4) // quà: quota 5 nhưng tồn chỉ 4 -> tối đa 4 quà
	promo := e.giftPromo("c-km", a.lon, 2, g.lon, 1, false, 1, 5, "SKIP")
	const n = 20
	phones := make([]string, n)
	for i := range phones {
		phones[i] = nextPhone()
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	failed := 0
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			code, _ := e.order(orderBody(phones[i], items(a.lon, 2)), fmt.Sprintf("10.9.%d.1", i))
			if code != 201 {
				mu.Lock()
				failed++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if failed != 0 {
		t.Fatalf("%d orders failed", failed)
	}
	gifts := e.one(`SELECT count(*) FROM order_items WHERE is_gift`)
	if gifts != 4 {
		t.Fatalf("gift lines %d, want 4 (limited by gift stock, quota 5)", gifts)
	}
	if got := e.one(`SELECT gift_given FROM promotions WHERE id=$1`, promo); got != gifts {
		t.Fatalf("gift_given %d != gift lines %d", got, gifts)
	}
	if got := e.one(`SELECT qty_reserved FROM product_stock WHERE product_id=$1`, g.id); got != 4 {
		t.Fatalf("gift reserved %d must not exceed stock", got)
	}
	if got := e.one(`SELECT qty_reserved FROM product_stock WHERE product_id=$1`, a.id); got != 40 {
		t.Fatalf("main reserved %d", got)
	}
}
