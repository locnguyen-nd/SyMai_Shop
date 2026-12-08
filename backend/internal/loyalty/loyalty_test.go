package loyalty_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/loyalty"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

type env struct {
	t   *testing.T
	app *testutil.App
	tok map[auth.Role]string
	uid map[auth.Role]int64
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, app: testutil.NewApp(t), tok: map[auth.Role]string{}, uid: map[auth.Role]int64{}}
	for _, r := range []auth.Role{auth.RoleOwner, auth.RoleStaff} {
		var id int64
		if err := e.app.Pool.QueryRow(context.Background(),
			`INSERT INTO users (username, full_name, password_hash, role, max_discount_pct) VALUES ($1::citext,$1::text,'x',$2::user_role,5) RETURNING id`,
			strings.ToLower(string(r)), string(r)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		tok, _, err := e.app.Tokens.Issue(id, r, "s-"+string(r))
		if err != nil {
			t.Fatal(err)
		}
		e.tok[r], e.uid[r] = tok, id
	}
	return e
}

func (e *env) call(role auth.Role, method, path, body string, idem bool) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	if idem {
		req.Header.Set("Idempotency-Key", uuid.NewString())
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *env) q1(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

// seed: SP 1 đơn vị Lon 25.000 + lô 100 lon + ca mở + khách có SĐT.
func (e *env) seed() (unit, cust int64) {
	e.t.Helper()
	pid := e.q1(`INSERT INTO products (sku, name, slug, base_unit_name) VALUES ('L1','SP L1','l1','Lon') RETURNING id`)
	unit = e.q1(`INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Lon',1,true,25000) RETURNING id`, pid)
	exp := time.Now().AddDate(0, 0, 90).Format("2006-01-02")
	b := e.q1(`INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand) VALUES ($1,'A',$2::date,10000,100,100) RETURNING id`, pid, exp)
	e.exec(`INSERT INTO stock_movements (batch_id, product_id, type, qty_delta, ref_type, ref_id) VALUES ($1,$2,'RECEIPT',100,'receipt',1)`, b, pid)
	e.exec(`INSERT INTO product_stock (product_id, qty_on_hand) VALUES ($1,100)`, pid)
	e.exec(`INSERT INTO shifts (user_id, opening_cash, expected_cash) VALUES ($1,0,0)`, e.uid[auth.RoleStaff])
	cust = e.q1(`INSERT INTO customers (phone, name) VALUES ('84901234567','Khách A') RETURNING id`)
	return
}

func (e *env) sell(unit, cust int64, qty int) int64 {
	e.t.Helper()
	amt := int64(qty) * 25000
	body := fmt.Sprintf(`{"customer_id":%d,"items":[{"unit_id":%d,"qty":%d}],"payments":[{"method":"CASH","amount":%d,"cash_received":%d}]}`, cust, unit, qty, amt, amt)
	c, m := e.call(auth.RoleStaff, "POST", "/pos/orders", body, true)
	if c != 201 {
		e.t.Fatalf("sell %d %v", c, m)
	}
	return int64(m["id"].(float64))
}

func (e *env) balance(cust int64) int64 {
	return e.q1(`SELECT points_balance FROM customers WHERE id=$1`, cust)
}

func TestLoyalty_EarnOnPOS_ReverseOnReturn_Idempotent(t *testing.T) {
	e := newEnv(t)
	unit, cust := e.seed()

	oid := e.sell(unit, cust, 8) // 200.000 đ → 20 điểm (10.000 đ/điểm)
	if b := e.balance(cust); b != 20 {
		t.Fatalf("balance after sale = %d, want 20", b)
	}
	if e.q1(`SELECT points_earned FROM orders WHERE id=$1`, oid) != 20 || e.q1(`SELECT spend_12m FROM customers WHERE id=$1`, cust) != 200000 {
		t.Fatal("order.points_earned / customers.spend_12m not updated")
	}

	// tích điểm lặp cho cùng đơn không cộng thêm (ux_loyalty_earn_once)
	tx, err := e.app.Pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	n, err := loyalty.Earn(context.Background(), tx, cust, oid, 200000, time.Now())
	if err != nil || n != 0 {
		t.Fatalf("second earn n=%d err=%v", n, err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.q1(`SELECT count(*) FROM loyalty_ledger WHERE order_id=$1 AND type='EARN'`, oid) != 1 || e.balance(cust) != 20 {
		t.Fatal("earn must be idempotent per order")
	}

	// GET (STAFF được xem)
	c, m := e.call(auth.RoleStaff, "GET", fmt.Sprintf("/customers/%d/loyalty", cust), "", false)
	if c != 200 || m["points_balance"].(float64) != 20 || m["points_value"].(float64) != 2000 {
		t.Fatalf("get %d %v", c, m)
	}
	if nt, _ := m["next_tier"].(map[string]any); nt == nil || nt["remaining_spend"].(float64) != 4800000 {
		t.Fatalf("next_tier %v", m["next_tier"])
	}

	// trả 2 lon (50.000): thu hồi floor(20×50000/200000) = 5 điểm
	item := e.q1(`SELECT id FROM order_items WHERE order_id=$1`, oid)
	body := fmt.Sprintf(`{"items":[{"order_item_id":%d,"qty":2}],"refund_method":"CASH"}`, item)
	c, m = e.call(auth.RoleStaff, "POST", fmt.Sprintf("/orders/%d/returns", oid), body, true)
	if c != 201 || m["points_reversed"].(float64) != 5 || e.balance(cust) != 15 {
		t.Fatalf("partial return %d %v bal=%d", c, m, e.balance(cust))
	}
	// trả nốt 6 lon: thu hồi phần còn lại → số dư 0
	body = fmt.Sprintf(`{"items":[{"order_item_id":%d,"qty":6}],"refund_method":"CASH"}`, item)
	c, m = e.call(auth.RoleStaff, "POST", fmt.Sprintf("/orders/%d/returns", oid), body, true)
	if c != 201 || m["points_reversed"].(float64) != 15 || e.balance(cust) != 0 {
		t.Fatalf("full return %d %v bal=%d", c, m, e.balance(cust))
	}
	if e.q1(`SELECT spend_12m FROM customers WHERE id=$1`, cust) != 0 {
		t.Fatal("spend_12m must drop back to 0")
	}
}

func TestLoyalty_TierMultiplier(t *testing.T) {
	e := newEnv(t)
	unit, cust := e.seed()
	e.exec(`UPDATE customers SET tier_id=(SELECT id FROM member_tiers WHERE code='GOLD'), spend_12m=15000000 WHERE id=$1`, cust)
	e.sell(unit, cust, 4) // 100.000 đ → floor(10 × 1.2) = 12
	if b := e.balance(cust); b != 12 {
		t.Fatalf("GOLD x1.2 balance = %d, want 12", b)
	}
}

func TestLoyalty_NoCustomerNoPoints(t *testing.T) {
	e := newEnv(t)
	unit, _ := e.seed()
	body := fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":4}],"payments":[{"method":"CASH","amount":100000,"cash_received":100000}]}`, unit)
	if c, m := e.call(auth.RoleStaff, "POST", "/pos/orders", body, true); c != 201 {
		t.Fatalf("%d %v", c, m)
	}
	if e.q1(`SELECT count(*) FROM loyalty_ledger`) != 0 {
		t.Fatal("anonymous sale must not create ledger rows")
	}
}

func TestLoyalty_Adjust_RBAC_Validation_Audit(t *testing.T) {
	e := newEnv(t)
	_, cust := e.seed()
	path := fmt.Sprintf("/customers/%d/loyalty/adjust", cust)
	if c, _ := e.call(auth.RoleStaff, "POST", path, `{"points":10,"note":"tặng"}`, false); c != 403 {
		t.Fatalf("staff adjust %d, want 403", c)
	}
	for _, body := range []string{`{"points":10}`, `{"points":10,"note":"  "}`, `{"points":0,"note":"abc"}`, `{"note":"abc"}`, `{"points":2000000,"note":"abc"}`} {
		if c, _ := e.call(auth.RoleOwner, "POST", path, body, false); c != 422 {
			t.Fatalf("%s -> %d, want 422", body, c)
		}
	}
	c, m := e.call(auth.RoleOwner, "POST", path, `{"points":50,"note":"Tặng khách thân thiết"}`, false)
	if c != 201 || m["points_balance"].(float64) != 50 {
		t.Fatalf("adjust %d %v", c, m)
	}
	c, m = e.call(auth.RoleOwner, "POST", path, `{"points":-80,"note":"Điều chỉnh sai sót"}`, false)
	if c != 201 || m["points_balance"].(float64) != -30 { // điểm âm được phép (I-05)
		t.Fatalf("negative adjust %d %v", c, m)
	}
	if e.q1(`SELECT count(*) FROM audit_logs WHERE action='loyalty.adjust' AND entity_id=$1`, cust) != 2 ||
		e.q1(`SELECT count(*) FROM loyalty_ledger WHERE customer_id=$1 AND type='ADJUST' AND created_by IS NOT NULL`, cust) != 2 {
		t.Fatal("audit/ledger rows missing")
	}
	if e.q1(`SELECT COALESCE(SUM(points),0) FROM loyalty_ledger WHERE customer_id=$1`, cust) != e.balance(cust) {
		t.Fatal("balance must equal SUM(ledger)")
	}
	if c, _ := e.call(auth.RoleOwner, "POST", "/customers/999999/loyalty/adjust", `{"points":1,"note":"abc"}`, false); c != 404 {
		t.Fatalf("unknown customer %d", c)
	}
	if c, _ := e.call(auth.RoleStaff, "GET", "/customers/999999/loyalty", "", false); c != 404 {
		t.Fatalf("unknown customer GET %d", c)
	}
}
