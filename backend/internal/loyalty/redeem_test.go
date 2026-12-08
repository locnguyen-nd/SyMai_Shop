package loyalty_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/symaishop/symaishop/internal/loyalty"
	"github.com/symaishop/symaishop/internal/platform/auth"
)

func (e *env) giveOpening(cust, pts int64, expires string) {
	e.t.Helper()
	e.exec(`INSERT INTO loyalty_ledger (customer_id, type, points, expires_at, note) VALUES ($1,'OPENING',$2,$3::date,'x')`, cust, pts, expires)
	e.exec(`UPDATE customers SET points_balance = points_balance + $2 WHERE id=$1`, cust, pts)
}

func (e *env) posBody(cust, unit int64, qty int, redeem, pay int64) string {
	return fmt.Sprintf(`{"customer_id":%d,"items":[{"unit_id":%d,"qty":%d}],"points_redeem":%d,"payments":[{"method":"CASH","amount":%d,"cash_received":%d}]}`,
		cust, unit, qty, redeem, pay, pay)
}

func TestRedeem_POS_Discount_Ledger_Cap_Insufficient_Refund(t *testing.T) {
	e := newEnv(t)
	unit, cust := e.seed()
	future := time.Now().AddDate(0, 6, 0).Format("2006-01-02")
	e.giveOpening(cust, 500, future)

	// 8 lon = 200.000; đổi 300 điểm × 100đ = 30.000 -> thu 170.000
	c, m := e.call(auth.RoleStaff, "POST", "/pos/orders", e.posBody(cust, unit, 8, 300, 170000), true)
	if c != 201 || m["total"].(float64) != 170000 || m["points_redeemed"].(float64) != 300 || m["points_discount"].(float64) != 30000 {
		t.Fatalf("redeem sale %d %v", c, m)
	}
	oid := int64(m["id"].(float64))
	if e.q1(`SELECT discount_amount FROM orders WHERE id=$1`, oid) != 30000 ||
		e.q1(`SELECT COALESCE(SUM(points),0) FROM loyalty_ledger WHERE order_id=$1 AND type='REDEEM'`, oid) != -300 {
		t.Fatal("order.discount_amount / REDEEM ledger wrong")
	}
	// tích điểm trên số tiền thực trả (170.000 -> 17 điểm), số dư = 500 - 300 + 17
	if b := e.balance(cust); b != 217 {
		t.Fatalf("balance %d, want 217", b)
	}
	if e.q1(`SELECT COALESCE(SUM(points),0) FROM loyalty_ledger WHERE customer_id=$1`, cust) != e.balance(cust) {
		t.Fatal("balance must equal SUM(ledger)")
	}
	// GET đơn trả points_*
	if c, m := e.call(auth.RoleStaff, "GET", fmt.Sprintf("/orders/%d", oid), "", false); c != 200 || m["points_redeemed"].(float64) != 300 {
		t.Fatalf("get order %d %v", c, m)
	}

	// vượt trần 50%: 1500 điểm = 150.000 > 100.000
	e.giveOpening(cust, 2000, future)
	if c, m := e.call(auth.RoleStaff, "POST", "/pos/orders", e.posBody(cust, unit, 8, 1500, 50000), true); c != 422 {
		t.Fatalf("over cap %d %v", c, m)
	}
	// thiếu điểm: chỉ còn khách khác với 10 điểm
	cust2 := e.q1(`INSERT INTO customers (phone, name, points_balance) VALUES ('84907654321','B',10) RETURNING id`)
	c, m = e.call(auth.RoleStaff, "POST", "/pos/orders", e.posBody(cust2, unit, 4, 200, 80000), true)
	if c != 422 || m["code"] != "INSUFFICIENT_POINTS" {
		t.Fatalf("insufficient %d %v", c, m)
	}
	// không khách -> 422; điểm âm -> 422
	noCust := fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":4}],"points_redeem":10,"payments":[{"method":"CASH","amount":100000}]}`, unit)
	if c, _ := e.call(auth.RoleStaff, "POST", "/pos/orders", noCust, true); c != 422 {
		t.Fatalf("no customer %d", c)
	}
	if c, _ := e.call(auth.RoleStaff, "POST", "/pos/orders", e.posBody(cust, unit, 4, -5, 100000), true); c != 422 {
		t.Fatalf("negative points %d", c)
	}
	if e.q1(`SELECT count(*) FROM orders`) != 1 || e.q1(`SELECT qty_on_hand FROM stock_batches LIMIT 1`) != 92 {
		t.Fatal("failed sales must roll back (orders/stock)")
	}

	// trả hàng: 2 lon -> hoàn floor(300×50000/200000)=75 điểm; trả nốt -> hoàn đủ 300
	before := e.balance(cust)
	item := e.q1(`SELECT id FROM order_items WHERE order_id=$1`, oid)
	body := fmt.Sprintf(`{"items":[{"order_item_id":%d,"qty":2}],"refund_method":"CASH"}`, item)
	if c, m := e.call(auth.RoleStaff, "POST", fmt.Sprintf("/orders/%d/returns", oid), body, true); c != 201 {
		t.Fatalf("return1 %d %v", c, m)
	}
	body = fmt.Sprintf(`{"items":[{"order_item_id":%d,"qty":6}],"refund_method":"CASH"}`, item)
	if c, m := e.call(auth.RoleStaff, "POST", fmt.Sprintf("/orders/%d/returns", oid), body, true); c != 201 {
		t.Fatalf("return2 %d %v", c, m)
	}
	if e.q1(`SELECT COALESCE(SUM(points),0) FROM loyalty_ledger WHERE order_id=$1 AND type='REFUND'`, oid) != 300 {
		t.Fatal("total REFUND must equal redeemed points")
	}
	// trả hết: điểm tích 17 bị thu hồi, 300 điểm đã đổi được hoàn -> +283 so với trước khi trả
	if b := e.balance(cust); b != before+283 {
		t.Fatalf("balance after returns %d, want %d", b, before+283)
	}
	if e.q1(`SELECT COALESCE(SUM(points),0) FROM loyalty_ledger WHERE customer_id=$1`, cust) != e.balance(cust) {
		t.Fatal("balance must equal SUM(ledger) after refunds")
	}
}

func TestRedeem_CancelHook_RefundsOnce(t *testing.T) {
	e := newEnv(t)
	_, cust := e.seed()
	e.giveOpening(cust, 100, time.Now().AddDate(1, 0, 0).Format("2006-01-02"))
	oid := e.q1(`INSERT INTO orders (code, channel, status, payment_status, fulfillment, customer_id, subtotal, discount_amount, total, points_redeemed, points_discount)
	             VALUES ('SM2612080099','WEB','NEW','UNPAID','DELIVERY',$1,60000,10000,50000,100,10000) RETURNING id`, cust)
	e.exec(`INSERT INTO loyalty_ledger (customer_id, type, points, order_id, note) VALUES ($1,'REDEEM',-100,$2,'x')`, cust, oid)
	e.exec(`UPDATE customers SET points_balance = points_balance - 100 WHERE id=$1`, cust)
	h := loyalty.CancelHook()
	for i := 0; i < 2; i++ { // lần 2 không hoàn thêm (idempotent)
		tx, err := e.app.Pool.Begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := h(context.Background(), tx, oid, &cust); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if e.balance(cust) != 100 || e.q1(`SELECT count(*) FROM loyalty_ledger WHERE order_id=$1 AND type='REFUND'`, oid) != 1 {
		t.Fatalf("balance %d", e.balance(cust))
	}
}

func TestLoyalty_ExpirePoints_FIFO_Idempotent(t *testing.T) {
	e := newEnv(t)
	_, cust := e.seed()
	past := time.Now().AddDate(0, 0, -2).Format("2006-01-02")
	soon := time.Now().AddDate(0, 0, 10).Format("2006-01-02")
	e.giveOpening(cust, 100, past)                                                                                // đã hết hạn
	e.giveOpening(cust, 50, soon)                                                                                 // còn hạn, sắp hết hạn
	e.exec(`INSERT INTO loyalty_ledger (customer_id, type, points, note) VALUES ($1,'ADJUST',-30,'spent')`, cust) // tiêu 30: trừ vào khoản cũ nhất
	e.exec(`UPDATE customers SET points_balance = points_balance - 30 WHERE id=$1`, cust)

	svc := loyalty.NewService(e.app.Pool)
	n, pts, err := svc.ExpirePoints(context.Background(), time.Now())
	if err != nil || n != 1 || pts != 70 {
		t.Fatalf("expire n=%d pts=%d err=%v", n, pts, err)
	}
	if e.balance(cust) != 50 || e.q1(`SELECT COALESCE(SUM(points),0) FROM loyalty_ledger WHERE customer_id=$1 AND type='EXPIRE'`, cust) != -70 {
		t.Fatalf("balance %d", e.balance(cust))
	}
	if n, pts, err = svc.ExpirePoints(context.Background(), time.Now()); err != nil || n != 0 || pts != 0 {
		t.Fatalf("second run n=%d pts=%d err=%v", n, pts, err)
	}
	if e.q1(`SELECT COALESCE(SUM(points),0) FROM loyalty_ledger WHERE customer_id=$1`, cust) != e.balance(cust) {
		t.Fatal("balance must equal SUM(ledger)")
	}
	a, err := loyalty.LoadAccount(context.Background(), e.app.Pool, cust, time.Now())
	if err != nil || a.ExpiringSoon == nil || a.ExpiringSoon.Points != 50 || a.ExpiringSoon.Date != soon {
		t.Fatalf("expiring_soon %+v err=%v", a.ExpiringSoon, err)
	}
	// điểm âm / không hết hạn: không bị trừ
	cust3 := e.q1(`INSERT INTO customers (phone, name, points_balance) VALUES ('84906666666','C',-5) RETURNING id`)
	e.exec(`INSERT INTO loyalty_ledger (customer_id, type, points, expires_at) VALUES ($1,'EARN',5,$2::date)`, cust3, past)
	if _, _, err := svc.ExpirePoints(context.Background(), time.Now()); err != nil || e.balance(cust3) != -5 {
		t.Fatalf("negative balance must not expire further: %d %v", e.balance(cust3), err)
	}
}
