package order_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/order"
	"github.com/symaishop/symaishop/internal/platform/auth"
)

func (e *env) openShift(role auth.Role) int64 {
	e.t.Helper()
	return e.q1(`INSERT INTO shifts (user_id, opening_cash, expected_cash) VALUES ($1,0,0) RETURNING id`, e.uid[role])
}

func (e *env) ret(role auth.Role, orderID int64, key, body string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/v1/orders/%d/returns", orderID), strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	if key != "" {
		req.Header.Set("Idempotency-Key", uuid.NewSHA1(uuid.NameSpaceOID, []byte(key)).String())
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func retBody(item int64, qty int, method, extra string) string {
	return fmt.Sprintf(`{"items":[{"order_item_id":%d,"qty":%d}],"refund_method":%q%s}`, item, qty, method, extra)
}

// bán 6 Lon từ lô A (3, hạn sớm) và B (3, hạn muộn); trả về order id, item id, 2 lô.
func (e *env) sellSplit(sku string, payments func(int64) string) (orderID, itemID, a, b int64, p product) {
	e.t.Helper()
	p = e.seedProduct(sku)
	a = e.seedBatch(p, "A", 10, 3, 10000)
	b = e.seedBatch(p, "B", 20, 3, 12000)
	e.openShift(auth.RoleStaff)
	code, m := e.sell(auth.RoleStaff, one(p.lon, 6, payments(150000)))
	if code != 201 {
		e.t.Fatalf("sell: %d %v", code, m)
	}
	orderID = int64(m["id"].(float64))
	itemID = e.q1(`SELECT id FROM order_items WHERE order_id=$1`, orderID)
	return
}

func TestReturn_AC1_ReverseFEFO_AC4_Cash(t *testing.T) {
	e := newEnv(t)
	oid, item, a, b, p := e.sellSplit("R1", cash)
	if e.qty(a) != 0 || e.qty(b) != 0 {
		t.Fatal("expected sold out")
	}
	code, m := e.ret(auth.RoleStaff, oid, "k1", retBody(item, 2, "CASH", `,"reason":"hỏng"`))
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	if e.qty(b) != 2 || e.qty(a) != 0 {
		t.Fatalf("restore to B first: A=%d B=%d", e.qty(a), e.qty(b))
	}
	if got := e.q1(`SELECT returned_qty FROM order_item_batches WHERE order_item_id=$1 AND batch_id=$2`, item, b); got != 2 {
		t.Fatalf("returned_qty B=%d", got)
	}
	if got := e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p.id); got != 2 {
		t.Fatalf("product_stock=%d", got)
	}
	if n := e.q1(`SELECT count(*) FROM stock_movements WHERE type='RETURN' AND ref_type='return' AND ref_id=$1`, int64(m["id"].(float64))); n != 1 {
		t.Fatalf("movements=%d", n)
	}
	// AC3/AC4: 150000*2/6 = 50000, payment âm trong ca
	if m["refund_amount"].(float64) != 50000 {
		t.Fatalf("refund %v", m["refund_amount"])
	}
	if got := e.q1(`SELECT COALESCE(SUM(amount),0) FROM payments WHERE order_id=$1 AND method='CASH' AND amount<0 AND shift_id IS NOT NULL`, oid); got != -50000 {
		t.Fatalf("cash refund payment=%d", got)
	}
	if got := e.q1(`SELECT returned_amount FROM orders WHERE id=$1`, oid); got != 50000 {
		t.Fatalf("returned_amount=%d", got)
	}
	if st := e.q1(`SELECT (status='COMPLETED')::int FROM orders WHERE id=$1`, oid); st != 1 {
		t.Fatal("partial return must keep COMPLETED")
	}
	// trả tiếp 3: hết B (1) rồi A (2)
	if code, m = e.ret(auth.RoleStaff, oid, "k2", retBody(item, 3, "CASH", "")); code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	if e.qty(b) != 3 || e.qty(a) != 2 {
		t.Fatalf("A=%d B=%d", e.qty(a), e.qty(b))
	}
	// AC3: vượt số còn lại -> 409
	code, m = e.ret(auth.RoleStaff, oid, "k3", retBody(item, 2, "CASH", ""))
	if code != 409 || m["code"] != order.CodeReturnExceeds {
		t.Fatalf("exceed: %d %v", code, m)
	}
	// trả nốt 1 -> RETURNED, tổng hoàn = 150000 (dòng cuối nhận phần dư)
	if code, m = e.ret(auth.RoleStaff, oid, "k4", retBody(item, 1, "CASH", "")); code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	if st := e.q1(`SELECT (status='RETURNED')::int FROM orders WHERE id=$1`, oid); st != 1 {
		t.Fatal("full return must set RETURNED")
	}
	if got := e.q1(`SELECT returned_amount FROM orders WHERE id=$1`, oid); got != 150000 {
		t.Fatalf("returned_amount=%d", got)
	}
	if got := e.q1(`SELECT SUM(refund_amount) FROM order_return_items`); got != 150000 {
		t.Fatalf("sum items=%d", got)
	}
	// báo cáo lãi theo lô: đơn RETURNED không còn trong v_batch_profit
	if n := e.q1(`SELECT count(*) FROM v_batch_profit WHERE batch_id IN ($1,$2) AND qty_sold_base > 0`, a, b); n != 0 {
		t.Fatalf("v_batch_profit rows=%d", n)
	}
	e.invariants()
	// GET
	c, _ := e.call(auth.RoleStaff, http.MethodGet, fmt.Sprintf("/orders/%d/returns", oid), "")
	if c != 200 {
		t.Fatalf("get returns %d", c)
	}
}

func TestReturn_AC3_RoundingRemainder(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("R3")
	e.seedBatch(p, "A", 10, 10, 1000)
	e.openShift(auth.RoleStaff)
	// 3 Lon, giảm 1 đồng: line_total = 74999
	body := fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":3,"discount_amount":1}],"payments":%s}`, p.lon, cash(74999))
	code, m := e.sell(auth.RoleStaff, body)
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	oid := int64(m["id"].(float64))
	item := e.q1(`SELECT id FROM order_items WHERE order_id=$1`, oid)
	var sum float64
	for i := range 3 {
		code, r := e.ret(auth.RoleStaff, oid, fmt.Sprintf("r%d", i), retBody(item, 1, "CASH", ""))
		if code != 201 {
			t.Fatalf("%d %v", code, r)
		}
		sum += r["refund_amount"].(float64)
		if i == 0 && r["refund_amount"].(float64) != 24999 {
			t.Fatalf("floor share %v", r["refund_amount"])
		}
	}
	if sum != 74999 {
		t.Fatalf("sum %v", sum)
	}
}

func TestReturn_AC2_ExpiredBatchStaysBlocked(t *testing.T) {
	e := newEnv(t)
	oid, item, a, b, _ := e.sellSplit("R2", cash)
	// lô A hết hạn sau khi bán; trả 4: B nhận 3 trước, A nhận 1
	e.q1(`UPDATE stock_batches SET expiry_date = current_date - 1 WHERE id=$1 RETURNING 1`, a)
	if code, m := e.ret(auth.RoleStaff, oid, "x", retBody(item, 4, "CASH", "")); code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	if e.qty(b) != 3 || e.qty(a) != 1 {
		t.Fatalf("A=%d B=%d", e.qty(a), e.qty(b))
	}
	if e.q1(`SELECT is_blocked::int FROM stock_batches WHERE id=$1`, a) != 1 {
		t.Fatal("expired batch must be blocked")
	}
	if e.q1(`SELECT is_blocked::int FROM stock_batches WHERE id=$1`, b) != 0 {
		t.Fatal("B must stay sellable")
	}
	// bán 4 Lon: chỉ còn 3 bán được (B), lô hết hạn A không dùng được -> 409
	unit := e.q1(`SELECT id FROM product_units WHERE product_id=(SELECT product_id FROM stock_batches WHERE id=$1) AND is_base`, a)
	if code, _ := e.sell(auth.RoleStaff, one(unit, 4, cash(100000))); code != 409 {
		t.Fatalf("expected 409 selling from expired, got %d", code)
	}
	e.invariants()
}

func TestReturn_AC4_Debt_AndBank(t *testing.T) {
	e := newEnv(t)
	phone := "0911222333"
	cust := e.seedCustomer(&phone, 1_000_000)
	p := e.seedProduct("R4")
	e.seedBatch(p, "A", 10, 10, 1000)
	body := fmt.Sprintf(`{"customer_id":%d,"items":[{"unit_id":%d,"qty":4}],"payments":[{"method":"DEBT","amount":100000}]}`, cust, p.lon)
	code, m := e.sell(auth.RoleStaff, body)
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	oid := int64(m["id"].(float64))
	item := e.q1(`SELECT id FROM order_items WHERE order_id=$1`, oid)
	if code, r := e.ret(auth.RoleStaff, oid, "d1", retBody(item, 1, "DEBT", "")); code != 201 {
		t.Fatalf("%d %v", code, r)
	}
	if got := e.q1(`SELECT SUM(amount) FROM customer_debt_ledger WHERE customer_id=$1`, cust); got != 75000 {
		t.Fatalf("balance=%d", got)
	}
	if n := e.q1(`SELECT count(*) FROM customer_debt_ledger WHERE customer_id=$1 AND type='RETURN' AND amount=-25000`, cust); n != 1 {
		t.Fatal("RETURN ledger row missing")
	}
	// BANK_TRANSFER: payment âm, không cần ca
	if code, r := e.ret(auth.RoleStaff, oid, "b1", retBody(item, 1, "BANK_TRANSFER", "")); code != 201 {
		t.Fatalf("%d %v", code, r)
	}
	if got := e.q1(`SELECT SUM(amount) FROM payments WHERE order_id=$1 AND method='BANK_TRANSFER'`, oid); got != -25000 {
		t.Fatalf("bank payment=%d", got)
	}
	// CASH không có ca mở -> 409
	if code, r := e.ret(auth.RoleStaff, oid, "c1", retBody(item, 1, "CASH", "")); code != 409 || r["code"] != "NO_OPEN_SHIFT" {
		t.Fatalf("%d %v", code, r)
	}
	// DEBT cho đơn không khách -> 422
	p2 := e.seedProduct("R4b")
	e.seedBatch(p2, "A", 10, 5, 1000)
	_, m2 := e.sell(auth.RoleStaff, one(p2.lon, 1, cash(25000)))
	oid2 := int64(m2["id"].(float64))
	item2 := e.q1(`SELECT id FROM order_items WHERE order_id=$1`, oid2)
	if code, _ := e.ret(auth.RoleStaff, oid2, "d2", retBody(item2, 1, "DEBT", "")); code != 422 && code != 400 {
		t.Fatalf("debt without customer: %d", code)
	}
	e.invariants()
}

func TestReturn_AC6_OverWindow(t *testing.T) {
	e := newEnv(t)
	oid, item, a, b, _ := e.sellSplit("R6", cash)
	e.q1(`UPDATE orders SET completed_at = now() - interval '40 days' WHERE id=$1 RETURNING 1`, oid)
	before := e.qty(a) + e.qty(b)
	code, m := e.ret(auth.RoleStaff, oid, "w1", retBody(item, 1, "CASH", ""))
	if code != 403 || m["code"] != "APPROVAL_REQUIRED" {
		t.Fatalf("%d %v", code, m)
	}
	if e.qty(a)+e.qty(b) != before || e.q1(`SELECT count(*) FROM order_returns`) != 0 {
		t.Fatal("rejected return must not change stock")
	}
	// token sai action
	bad := issue(t, e, order.ActionBelowCost)
	if code, _ := e.ret(auth.RoleStaff, oid, "w2", retBody(item, 1, "CASH", fmt.Sprintf(`,"approval_token":%q`, bad))); code != 403 {
		t.Fatalf("wrong action token: %d", code)
	}
	tok := issue(t, e, order.ActionReturnOverWindow)
	code, m = e.ret(auth.RoleStaff, oid, "w3", retBody(item, 1, "CASH", fmt.Sprintf(`,"approval_token":%q`, tok)))
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	if e.q1(`SELECT approved_by FROM order_returns WHERE id=$1`, int64(m["id"].(float64))) != e.uid[auth.RoleOwner] {
		t.Fatal("approved_by not recorded")
	}
	if _, has := m["cost"]; has || strings.Contains(fmt.Sprint(m), "unit_cost") {
		t.Fatal("response must not expose cost")
	}
	// token dùng 1 lần
	if code, _ := e.ret(auth.RoleStaff, oid, "w4", retBody(item, 1, "CASH", fmt.Sprintf(`,"approval_token":%q`, tok))); code != 403 {
		t.Fatalf("reused token: %d", code)
	}
}

func TestReturn_AC8_Idempotency(t *testing.T) {
	e := newEnv(t)
	oid, item, _, _, _ := e.sellSplit("R8", cash)
	c1, m1 := e.ret(auth.RoleStaff, oid, "same", retBody(item, 1, "CASH", ""))
	c2, m2 := e.ret(auth.RoleStaff, oid, "same", retBody(item, 1, "CASH", ""))
	if c1 != 201 || c2 != 201 || m1["code"] != m2["code"] {
		t.Fatalf("%d %v / %d %v", c1, m1, c2, m2)
	}
	if n := e.q1(`SELECT count(*) FROM order_returns WHERE order_id=$1`, oid); n != 1 {
		t.Fatalf("returns=%d", n)
	}
	// thiếu key -> 400
	if c, _ := e.ret(auth.RoleStaff, oid, "", retBody(item, 1, "CASH", "")); c < 400 || c >= 500 {
		t.Fatalf("missing key: %d", c)
	}
	// validate
	if c, _ := e.ret(auth.RoleStaff, oid, "bad", `{"items":[],"refund_method":"CASH"}`); c != 422 && c != 400 {
		t.Fatalf("empty items: %d", c)
	}
}

func TestReturn_AC7_HookAndNoPoints(t *testing.T) {
	e := newEnv(t)
	oid, item, _, _, _ := e.sellSplit("R7", cash)
	code, m := e.ret(auth.RoleStaff, oid, "h", retBody(item, 1, "CASH", ""))
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	if m["points_reversed"].(float64) != 0 {
		t.Fatal("no hook -> 0 points")
	}
}

func TestReturn_Concurrent10SameLine(t *testing.T) {
	e := newEnv(t)
	oid, item, a, b, p := e.sellSplit("RC", cash)
	var wg sync.WaitGroup
	codes := make([]int, 10)
	for i := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = e.ret(auth.RoleStaff, oid, fmt.Sprintf("c%d", i), retBody(item, 1, "BANK_TRANSFER", ""))
		}()
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, c := range codes {
		switch c {
		case 201:
			ok++
		case 409:
			conflict++
		default:
			t.Fatalf("unexpected %v", codes)
		}
	}
	if ok != 6 || conflict != 4 {
		t.Fatalf("ok=%d conflict=%d %v", ok, conflict, codes)
	}
	if e.qty(a) != 3 || e.qty(b) != 3 {
		t.Fatalf("A=%d B=%d", e.qty(a), e.qty(b))
	}
	if got := e.q1(`SELECT returned_amount FROM orders WHERE id=$1`, oid); got != 150000 {
		t.Fatalf("returned_amount=%d", got)
	}
	if got := e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p.id); got != 6 {
		t.Fatalf("product_stock=%d", got)
	}
	e.invariants()
	_ = context.Background()
}
