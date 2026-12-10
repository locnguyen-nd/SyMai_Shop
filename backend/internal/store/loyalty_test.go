package store_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func (e *env) lookupLoyalty(ip, body string) (int, map[string]any) {
	e.t.Helper()
	rec := e.do("POST", "/store/loyalty/lookup", body, map[string]string{"X-Forwarded-For": ip, "Content-Type": "application/json"})
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *env) seedLoyaltyCustomer() {
	e.t.Helper()
	cid := e.one(`INSERT INTO customers (phone, name, points_balance, spend_12m) VALUES ('84901234567','Khách A', 120, 300000) RETURNING id`)
	e.exec(`INSERT INTO orders (code, channel, status, payment_status, fulfillment, customer_id, customer_phone, subtotal, total)
	        VALUES ('SM2612080001','POS','COMPLETED','PAID','IN_STORE',$1,'84901234567',100000,100000)`, cid)
	e.exec(`INSERT INTO loyalty_ledger (customer_id, type, points, expires_at, note) VALUES ($1,'OPENING',120, current_date + 10, 'x')`, cid)
}

func TestLoyaltyLookup_OK_Token_NoLeak_RateLimit(t *testing.T) {
	e := newEnv(t)
	e.seedLoyaltyCustomer()

	code, m := e.lookupLoyalty("10.0.0.1", `{"phone":"0901 234 567","order_code":"sm2612080001"}`)
	if code != 200 || m["points_balance"].(float64) != 120 || m["points_value"].(float64) != 12000 {
		t.Fatalf("lookup %d %v", code, m)
	}
	tok, _ := m["redeem_token"].(string)
	if tok == "" {
		t.Fatal("redeem_token missing")
	}
	id, ok := e.svc.VerifyRedeemToken(tok)
	if !ok || id == 0 {
		t.Fatalf("token must verify: %d %v", id, ok)
	}
	if _, ok := e.svc.VerifyRedeemToken(tok + "x"); ok {
		t.Fatal("tampered token must fail")
	}
	if es, _ := m["expiring_soon"].(map[string]any); es == nil || es["points"].(float64) != 120 {
		t.Fatalf("expiring_soon %v", m["expiring_soon"])
	}

	// sai cặp SĐT + mã đơn: 404 chung (không lộ SĐT có tồn tại)
	if c, _ := e.lookupLoyalty("10.0.0.2", `{"phone":"0912345678","order_code":"SM2612080001"}`); c != 404 {
		t.Fatalf("wrong phone %d", c)
	}
	if c, _ := e.lookupLoyalty("10.0.0.2", `{"phone":"0901234567","order_code":"SM0000000000"}`); c != 404 {
		t.Fatalf("wrong code %d", c)
	}
	if c, _ := e.lookupLoyalty("10.0.0.2", `{"phone":"abc","order_code":"SM2612080001"}`); c != 422 {
		t.Fatalf("bad phone %d", c)
	}

	// 5 lượt/giờ/IP: lượt thứ 6 → 429
	for i := 0; i < 4; i++ {
		e.lookupLoyalty("10.0.0.3", `{"phone":"0901234567","order_code":"SM2612080001"}`)
	}
	if c, _ := e.lookupLoyalty("10.0.0.3", `{"phone":"0901234567","order_code":"SM2612080001"}`); c != 200 {
		t.Fatalf("5th lookup %d", c)
	}
	if c, _ := e.lookupLoyalty("10.0.0.3", `{"phone":"0901234567","order_code":"SM2612080001"}`); c != 429 {
		t.Fatalf("6th lookup %d, want 429", c)
	}
	// IP khác không bị ảnh hưởng
	if c, _ := e.lookupLoyalty("10.0.0.4", `{"phone":"0901234567","order_code":"SM2612080001"}`); c != 200 {
		t.Fatalf("other ip %d", c)
	}
}

func TestStoreOrder_RedeemPoints(t *testing.T) {
	e := newEnv(t)
	a := e.seed("redeem", 30)
	e.seedLoyaltyCustomer()                                 // phone 84901234567, 120 điểm, đơn SM2612080001
	items := fmt.Sprintf(`[{"unit_id":%d,"qty":4}]`, a.lon) // 100.000
	_, lk := e.lookupLoyalty("10.9.0.1", `{"phone":"0901234567","order_code":"SM2612080001"}`)
	tok, _ := lk["redeem_token"].(string)
	withPts := func(points int, token string) string {
		return strings.Replace(orderBody("0901234567", items), `"name"`, fmt.Sprintf(`"points_redeem":%d,"redeem_token":%q,"name"`, points, token), 1)
	}

	// cờ web_redeem tắt -> 422
	if code, m := e.order(withPts(100, tok), "10.9.0.2"); code != 422 {
		t.Fatalf("flag off %d %v", code, m)
	}
	e.exec(`INSERT INTO settings (key,value) VALUES ('feature_flags','{"web_redeem":true}')`)
	// thiếu / sai token -> 422
	if code, _ := e.order(withPts(100, ""), "10.9.0.2"); code != 422 {
		t.Fatalf("no token %d", code)
	}
	if code, _ := e.order(withPts(100, tok+"x"), "10.9.0.2"); code != 422 {
		t.Fatalf("bad token %d", code)
	}
	// token của khách khác không dùng được cho SĐT này
	// vượt trần 50%: 600 điểm = 60.000 > 50.000
	if code, _ := e.order(withPts(600, tok), "10.9.0.2"); code != 422 {
		t.Fatalf("over cap %d", code)
	}
	// hợp lệ: 100 điểm = 10.000đ -> total 90.000
	code, m := e.order(withPts(100, tok), "10.9.0.3")
	if code != 201 || m["total"].(float64) != 90000 {
		t.Fatalf("redeem order %d %v", code, m)
	}
	oc := m["code"].(string)
	if e.one(`SELECT count(*) FROM orders WHERE code=$1 AND subtotal=100000 AND discount_amount=10000 AND total=90000 AND points_redeemed=100 AND points_discount=10000`, oc) != 1 ||
		e.one(`SELECT points_balance FROM customers WHERE phone='84901234567'`) != 20 ||
		e.one(`SELECT count(*) FROM loyalty_ledger l JOIN orders o ON o.id=l.order_id WHERE o.code=$1 AND l.type='REDEEM' AND l.points=-100`, oc) != 1 {
		t.Fatal("order/ledger/balance after web redeem")
	}
	// hết điểm: còn 20, đổi 100 -> 422 INSUFFICIENT_POINTS
	code, m = e.order(withPts(100, tok), "10.9.0.4")
	if code != 422 || m["code"] != "INSUFFICIENT_POINTS" {
		t.Fatalf("insufficient %d %v", code, m)
	}
}
