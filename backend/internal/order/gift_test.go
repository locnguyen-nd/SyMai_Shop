package order_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/symaishop/symaishop/internal/order"
	"github.com/symaishop/symaishop/internal/platform/auth"
)

// TASK-P-01: quà tặng khi mua ở POS, bỏ/đổi quà có duyệt, trả hàng có quà, đồng thời. Cần TEST_DATABASE_URL (chưa chạy được trong môi trường viết).

// giftPromo tạo KM GIFT: mua minQty `buy` tặng giftQty `gift`. quota < 0 = không giới hạn.
func (e *env) giftPromo(name string, buy int64, minQty int, gift int64, giftQty int, repeatable bool, maxRepeat int, quota int, onOut string) int64 {
	e.t.Helper()
	ctx := context.Background()
	var q any
	if quota >= 0 {
		q = quota
	}
	id := e.q1(`INSERT INTO promotions (slug,name,type,channels,starts_at,ends_at,is_active,repeatable,max_repeat,gift_quota,on_gift_out)
	            VALUES ($1,$1,'GIFT','{WEB,POS}', now() - interval '1 hour', now() + interval '1 day', true, $2, $3, $4, $5) RETURNING id`,
		name, repeatable, maxRepeat, q, onOut)
	if _, err := e.app.Pool.Exec(ctx, `INSERT INTO promotion_buy_conditions (promotion_id, unit_id, min_qty) VALUES ($1,$2,$3)`, id, buy, minQty); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.app.Pool.Exec(ctx, `INSERT INTO promotion_gifts (promotion_id, unit_id, qty) VALUES ($1,$2,$3)`, id, gift, giftQty); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func giftItems(m map[string]any) (gifts []map[string]any, n int) {
	items, _ := m["items"].([]any)
	for _, it := range items {
		x := it.(map[string]any)
		n++
		if g, _ := x["is_gift"].(bool); g {
			gifts = append(gifts, x)
		}
	}
	return
}

func (e *env) giftGiven(promo int64) int64 {
	return e.q1(`SELECT gift_given FROM promotions WHERE id=$1`, promo)
}

func (e *env) giftToken(action string) string {
	e.t.Helper()
	tok, err := order.IssueApproval(context.Background(), e.app.Pool, e.uid[auth.RoleOwner], action, time.Now())
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

type giftSetup struct {
	buy, gift product
	giftBatch int64
	promo     int64
}

// buy: Lon 25.000; gift: Lon 25.000 vốn 8.000, kho 10. KM: mua 2 Lon tặng 1 Lon quà, nhân bội tối đa 5.
func (e *env) giftSetup(tag string, quota int, onOut string) giftSetup {
	e.t.Helper()
	s := giftSetup{buy: e.seedProduct("B" + tag), gift: e.seedProduct("G" + tag)}
	e.seedBatch(s.buy, "BB", 200, 100, 10000)
	s.giftBatch = e.seedBatch(s.gift, "GG", 200, 10, 8000)
	s.promo = e.giftPromo("km-"+tag, s.buy.lon, 2, s.gift.lon, 1, true, 5, quota, onOut)
	return s
}

func TestGift_POS_AutoInsertFEFOAndCost(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("1", -1, "SKIP")
	// 5 Lon -> k = min(5/2, 5) = 2 quà
	code, m := e.sell(auth.RoleStaff, one(s.buy.lon, 5, cash(125000)))
	if code != 201 {
		t.Fatalf("sell: %d %v", code, m)
	}
	gifts, n := giftItems(m)
	if n != 2 || len(gifts) != 1 {
		t.Fatalf("want 2 lines (1 gift): n=%d gifts=%v", n, gifts)
	}
	g := gifts[0]
	if g["qty"].(float64) != 2 || g["unit_price"].(float64) != 0 || g["line_total"].(float64) != 0 {
		t.Fatalf("gift line %v", g)
	}
	if got := e.qty(s.giftBatch); got != 8 {
		t.Fatalf("gift stock via FEFO: %d", got)
	}
	oid := int64(m["id"].(float64))
	if got := e.q1(`SELECT cogs_amount FROM order_items WHERE order_id=$1 AND is_gift`, oid); got != 16000 {
		t.Fatalf("gift cogs %d", got)
	}
	if got := e.q1(`SELECT cogs_amount FROM orders WHERE id=$1`, oid); got != 5*10000+16000 {
		t.Fatalf("order cogs %d must include gift cost", got)
	}
	if got := e.q1(`SELECT promotion_id FROM order_items WHERE order_id=$1 AND is_gift`, oid); got != s.promo {
		t.Fatalf("promotion_id %d", got)
	}
	if e.giftGiven(s.promo) != 2 {
		t.Fatalf("gift_given %d", e.giftGiven(s.promo))
	}
	if num(m, "total") != 125000 {
		t.Fatalf("total %v", m["total"])
	}
	e.invariants()
}

func TestGift_POS_BelowCostAndDiscountPINIgnoreGift(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("2", -1, "SKIP")
	// STAFF không có token mà vẫn bán được: dòng quà giá 0 < giá vốn 8.000 không kích hoạt BELOW_COST
	code, m := e.sell(auth.RoleStaff, one(s.buy.lon, 2, cash(50000)))
	if code != 201 {
		t.Fatalf("gift line must bypass below-cost approval: %d %v", code, m)
	}
}

func TestGift_POS_OverridesNeedApproval(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("3", -1, "SKIP")
	body := func(tok string) string {
		return fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":2}],"payments":%s,"gift_overrides":[{"promotion_id":%d,"action":"REMOVE","approval_token":%q}]}`,
			s.buy.lon, cash(50000), s.promo, tok)
	}
	code, m := e.sell(auth.RoleStaff, body(""))
	if code != 403 || m["code"] != order.CodeApprovalRequired {
		t.Fatalf("remove without token: %d %v", code, m)
	}
	if e.qty(s.giftBatch) != 10 || e.giftGiven(s.promo) != 0 {
		t.Fatal("rejected checkout must not touch stock or quota")
	}
	tok := e.giftToken(order.ActionGiftRemove)
	code, m = e.sell(auth.RoleStaff, body(tok))
	if code != 201 {
		t.Fatalf("remove with token: %d %v", code, m)
	}
	if gifts, _ := giftItems(m); len(gifts) != 0 {
		t.Fatalf("gift must be removed: %v", gifts)
	}
	if e.qty(s.giftBatch) != 10 || e.giftGiven(s.promo) != 0 {
		t.Fatal("removed gift must not consume stock or quota")
	}
	if n := e.q1(`SELECT count(*) FROM audit_logs WHERE action='order.gift_remove'`); n != 1 {
		t.Fatalf("audit rows %d", n)
	}
	// token chỉ dùng 1 lần
	if code, _ = e.sell(auth.RoleStaff, body(tok)); code != 403 {
		t.Fatalf("token reuse must be rejected: %d", code)
	}
	// OWNER tự duyệt, không cần token
	if code, m = e.sell(auth.RoleOwner, body("")); code != 201 {
		t.Fatalf("owner self-approves: %d %v", code, m)
	}
}

func TestGift_POS_SwapKeepsRetailValue(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("4", -1, "SKIP")
	other := e.seedProduct("H4")
	otherBatch := e.seedBatch(other, "HH", 200, 10, 9000)
	swap := func(unit int64, qty int, tok string) (int, map[string]any) {
		return e.sell(auth.RoleStaff, fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":2}],"payments":%s,"gift_overrides":[{"promotion_id":%d,"action":"SWAP","unit_id":%d,"qty":%d,"approval_token":%q}]}`,
			s.buy.lon, cash(50000), s.promo, unit, qty, tok))
	}
	// Thùng 140.000 ≠ Lon 25.000 -> 422
	if code, m := swap(other.thung, 1, e.giftToken(order.ActionGiftRemove)); code != 422 || m["code"] != order.CodeGiftSwapMismatch {
		t.Fatalf("value mismatch: %d %v", code, m)
	}
	code, m := swap(other.lon, 1, e.giftToken(order.ActionGiftRemove))
	if code != 201 {
		t.Fatalf("swap: %d %v", code, m)
	}
	gifts, _ := giftItems(m)
	if len(gifts) != 1 || gifts[0]["product_name"] != "SP H4" {
		t.Fatalf("swapped gift %v", gifts)
	}
	if e.qty(otherBatch) != 9 || e.qty(s.giftBatch) != 10 {
		t.Fatalf("swap must take stock from the new gift: new=%d old=%d", e.qty(otherBatch), e.qty(s.giftBatch))
	}
	e.invariants()
}

func TestGift_POS_QuotaSkipAndBlock(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("5", 1, "SKIP")
	if code, m := e.sell(auth.RoleStaff, one(s.buy.lon, 2, cash(50000))); code != 201 {
		t.Fatal(code, m)
	}
	// quota hết, SKIP: vẫn bán, không quà
	code, m := e.sell(auth.RoleStaff, one(s.buy.lon, 2, cash(50000)))
	if code != 201 {
		t.Fatalf("SKIP must still sell: %d %v", code, m)
	}
	if gifts, _ := giftItems(m); len(gifts) != 0 {
		t.Fatalf("no gift after quota: %v", gifts)
	}
	if e.giftGiven(s.promo) != 1 {
		t.Fatalf("gift_given %d", e.giftGiven(s.promo))
	}
	// BLOCK
	b := e.giftSetup("6", 1, "BLOCK")
	if code, m = e.sell(auth.RoleStaff, one(b.buy.lon, 2, cash(50000))); code != 201 {
		t.Fatal(code, m)
	}
	code, m = e.sell(auth.RoleStaff, one(b.buy.lon, 2, cash(50000)))
	if code != 409 || m["code"] != "GIFT_OUT_OF_STOCK" {
		t.Fatalf("BLOCK: %d %v", code, m)
	}
}

func TestGift_POS_GiftOutOfStockSkips(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("7", -1, "SKIP")
	e.q1(`UPDATE stock_batches SET qty_on_hand = 1 WHERE id=$1 RETURNING id`, s.giftBatch)
	e.q1(`UPDATE product_stock SET qty_on_hand = 1 WHERE product_id=$1 RETURNING product_id`, s.gift.id)
	// cần 2 quà, chỉ còn 1 -> không đủ -> SKIP
	code, m := e.sell(auth.RoleStaff, one(s.buy.lon, 4, cash(100000)))
	if code != 201 {
		t.Fatal(code, m)
	}
	if gifts, _ := giftItems(m); len(gifts) != 0 {
		t.Fatalf("not enough gift stock must skip: %v", gifts)
	}
}

func TestGift_POS_PromoExcludedBuyProductNotCounted(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("8", -1, "SKIP")
	e.q1(`UPDATE products SET promo_excluded = true WHERE id=$1 RETURNING id`, s.buy.id)
	code, m := e.sell(auth.RoleStaff, one(s.buy.lon, 4, cash(100000)))
	if code != 201 {
		t.Fatal(code, m)
	}
	if gifts, _ := giftItems(m); len(gifts) != 0 {
		t.Fatalf("promo_excluded product must not earn gifts: %v", gifts)
	}
}

func TestGift_POS_GiftOnlyNotSellable(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("9", -1, "SKIP")
	e.q1(`UPDATE products SET is_gift_only = true WHERE id=$1 RETURNING id`, s.gift.id)
	code, m := e.sell(auth.RoleStaff, one(s.gift.lon, 1, cash(25000)))
	if code != 422 {
		t.Fatalf("gift-only retail sale must be rejected: %d %v", code, m)
	}
	// vẫn được tặng
	if code, m = e.sell(auth.RoleStaff, one(s.buy.lon, 2, cash(50000))); code != 201 {
		t.Fatal(code, m)
	}
	if gifts, _ := giftItems(m); len(gifts) != 1 {
		t.Fatalf("gift-only product can still be a gift: %v", gifts)
	}
}

func TestGift_Return_RequiredOrDeducted(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("10", -1, "SKIP")
	e.openShift(auth.RoleStaff)
	code, m := e.sell(auth.RoleStaff, one(s.buy.lon, 4, cash(100000))) // k=2 -> 2 quà
	if code != 201 {
		t.Fatal(code, m)
	}
	oid := int64(m["id"].(float64))
	mainItem := e.q1(`SELECT id FROM order_items WHERE order_id=$1 AND NOT is_gift`, oid)
	giftItem := e.q1(`SELECT id FROM order_items WHERE order_id=$1 AND is_gift`, oid)

	// trả 2 Lon: k 2 -> 1, quà hợp lệ còn 1, đang giữ 2 -> phải trả 1 quà
	code, m = e.ret(auth.RoleStaff, oid, "g1", retBody(mainItem, 2, "CASH", ""))
	if code != 409 || m["code"] != order.CodeGiftReturnRequired {
		t.Fatalf("want GIFT_RETURN_REQUIRED: %d %v", code, m)
	}
	meta := m["meta"].(map[string]any)["gifts"].([]any)
	if len(meta) != 1 || meta[0].(map[string]any)["qty"].(float64) != 1 || int64(meta[0].(map[string]any)["order_item_id"].(float64)) != giftItem {
		t.Fatalf("meta.gifts %v", meta)
	}
	if e.qty(s.giftBatch) != 8 {
		t.Fatal("rejected return must not move stock")
	}

	// không trả quà: trừ giá bán lẻ quà (25.000) khỏi 50.000
	code, m = e.ret(auth.RoleStaff, oid, "g2", retBody(mainItem, 2, "CASH", fmt.Sprintf(`,"gift_not_returned":[%d]`, giftItem)))
	if code != 201 {
		t.Fatalf("gift_not_returned: %d %v", code, m)
	}
	if m["refund_amount"].(float64) != 25000 || m["gift_deduction"].(float64) != 25000 {
		t.Fatalf("refund %v deduction %v", m["refund_amount"], m["gift_deduction"])
	}
	if e.qty(s.giftBatch) != 8 {
		t.Fatal("unreturned gift must not restock")
	}
	if st := e.q1(`SELECT (status='COMPLETED')::int FROM orders WHERE id=$1`, oid); st != 1 {
		t.Fatal("partial return keeps COMPLETED")
	}
}

func TestGift_Return_GiftBackRestocksSameBatch(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("11", -1, "SKIP")
	e.openShift(auth.RoleStaff)
	code, m := e.sell(auth.RoleStaff, one(s.buy.lon, 2, cash(50000))) // 1 quà
	if code != 201 {
		t.Fatal(code, m)
	}
	oid := int64(m["id"].(float64))
	mainItem := e.q1(`SELECT id FROM order_items WHERE order_id=$1 AND NOT is_gift`, oid)
	giftItem := e.q1(`SELECT id FROM order_items WHERE order_id=$1 AND is_gift`, oid)
	body := fmt.Sprintf(`{"items":[{"order_item_id":%d,"qty":2},{"order_item_id":%d,"qty":1}],"refund_method":"CASH"}`, mainItem, giftItem)
	code, m = e.ret(auth.RoleStaff, oid, "g3", body)
	if code != 201 {
		t.Fatalf("return with gift: %d %v", code, m)
	}
	if m["refund_amount"].(float64) != 50000 || m["gift_deduction"].(float64) != 0 {
		t.Fatalf("refund %v", m)
	}
	if e.qty(s.giftBatch) != 10 {
		t.Fatalf("gift must return to its FEFO batch: %d", e.qty(s.giftBatch))
	}
	if st := e.q1(`SELECT (status='RETURNED')::int FROM orders WHERE id=$1`, oid); st != 1 {
		t.Fatal("main items fully returned -> RETURNED")
	}
	e.invariants()
}

func TestGift_Concurrent_QuotaNeverExceeded(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("12", 3, "SKIP")
	const n = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	withGift, failed := 0, 0
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, m := e.sell(auth.RoleStaff, one(s.buy.lon, 2, cash(50000)))
			mu.Lock()
			defer mu.Unlock()
			if code != 201 {
				failed++
				return
			}
			if g, _ := giftItems(m); len(g) > 0 {
				withGift++
			}
		}()
	}
	wg.Wait()
	if failed != 0 || withGift != 3 {
		t.Fatalf("failed=%d withGift=%d (want 0 and exactly quota 3)", failed, withGift)
	}
	if e.giftGiven(s.promo) != 3 || e.qty(s.giftBatch) != 7 {
		t.Fatalf("gift_given=%d giftStock=%d", e.giftGiven(s.promo), e.qty(s.giftBatch))
	}
	e.invariants()
}

func TestGift_Cancel_ReleasesQuota(t *testing.T) {
	e := newEnv(t)
	s := e.giftSetup("13", 5, "SKIP")
	// đơn web NEW có quà, hết hạn giữ chỗ -> hủy trả lại quota
	oid := e.seedWeb(s.buy, 2, time.Now().Add(-time.Hour))
	e.q1(`INSERT INTO order_items (order_id, product_id, unit_id, product_name, unit_name, factor, qty, unit_price, line_total, promotion_id, is_gift)
	      VALUES ($1,$2,$3,'G','Lon',1,2,0,0,$4,true) RETURNING id`, oid, s.gift.id, s.gift.lon, s.promo)
	e.q1(`UPDATE promotions SET gift_given = 2 WHERE id=$1 RETURNING id`, s.promo)
	if n, err := order.NewService(e.app.Pool).ExpireReservations(context.Background(), time.Now()); err != nil || n != 1 {
		t.Fatalf("expire n=%d err=%v", n, err)
	}
	if e.giftGiven(s.promo) != 0 {
		t.Fatalf("gift_given after cancel = %d, want 0", e.giftGiven(s.promo))
	}
}
