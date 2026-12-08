package store_test

import (
	"encoding/json"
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
