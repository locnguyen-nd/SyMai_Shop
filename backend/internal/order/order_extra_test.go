package order_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/order"
	"github.com/symaishop/symaishop/internal/platform/auth"
)

// Hook lỗi sau khi mọi bản ghi đã ghi -> rollback toàn bộ: không đơn, không trừ kho, không movement, không nợ, không outbox, không counter.
func TestTxRollback_HookFailureLeavesNothing(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("R1")
	a := e.seedBatch(p, "A", 10, 3, 10000)
	b := e.seedBatch(p, "B", 60, 5, 12000)
	phone := "84900000111"
	cust := e.seedCustomer(&phone, 1000000)

	svc := order.NewService(e.app.Pool)
	boom := errors.New("boom")
	svc.AfterComplete = append(svc.AfterComplete, func(ctx context.Context, tx pgx.Tx, o *order.Order) error {
		var n int64
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM orders WHERE id=$1`, o.ID).Scan(&n); err != nil || n != 1 {
			return fmt.Errorf("order must be visible inside tx: %d %v", n, err)
		}
		return boom
	})
	in := order.PosOrderInput{
		CustomerID: &cust,
		Items:      []order.ItemInput{{UnitID: p.thung, Qty: 1}},
		Payments: []order.PaymentInput{
			{Method: "CASH", Amount: 100000},
			{Method: "DEBT", Amount: 40000},
		},
	}
	_, err := svc.CreatePosOrder(context.Background(), auth.Principal{UserID: e.uid[auth.RoleCashier], Role: auth.RoleCashier}, in)
	if !errors.Is(err, boom) {
		t.Fatalf("want boom, got %v", err)
	}
	if e.qty(a) != 3 || e.qty(b) != 5 {
		t.Fatalf("stock changed A=%d B=%d", e.qty(a), e.qty(b))
	}
	for _, tb := range []string{"orders", "order_items", "order_item_batches", "payments", "outbox_events", "daily_counters", "customer_debt_ledger", "order_status_history"} {
		if n := e.q1(`SELECT count(*) FROM ` + tb); n != 0 {
			t.Fatalf("%s has %d rows after rollback", tb, n)
		}
	}
	if n := e.q1(`SELECT count(*) FROM stock_movements WHERE type='SALE'`); n != 0 {
		t.Fatalf("SALE movements = %d", n)
	}
	if got := e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p.id); got != 8 {
		t.Fatalf("product_stock = %d", got)
	}
	e.invariants()

	// Service vẫn dùng được sau lỗi (khóa đã nhả): hook thành công -> đơn tạo bình thường.
	svc.AfterComplete = nil
	o, err := svc.CreatePosOrder(context.Background(), auth.Principal{UserID: e.uid[auth.RoleCashier], Role: auth.RoleCashier}, in)
	if err != nil || o.COGS() != 66000 {
		t.Fatalf("retry: %v %+v", err, o)
	}
	e.invariants()
}

// CASH + BANK_TRANSFER + DEBT trong 1 đơn, đơn vị Thùng; kiểm bất biến movements và order_item_batches.
func TestMixedPayments_ThungConversion_Movements(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("M1")
	a := e.seedBatch(p, "A", 10, 5, 10000)
	b := e.seedBatch(p, "B", 40, 10, 12000)
	phone := "84900000222"
	cust := e.seedCustomer(&phone, 500000)

	// 2 Thùng (12 Lon) + 1 Lon = 13 Lon -> A=5, B=8 ; total = 280000 + 25000 = 305000
	pay := `[{"method":"CASH","amount":100000,"cash_received":150000},{"method":"BANK_TRANSFER","amount":105000},{"method":"DEBT","amount":100000}]`
	body := fmt.Sprintf(`{"customer_id":%d,"items":[{"unit_id":%d,"qty":2},{"unit_id":%d,"qty":1}],"payments":%s}`, cust, p.thung, p.lon, pay)
	c, m := e.sell(auth.RoleCashier, body)
	if c != 201 {
		t.Fatalf("%d %v", c, m)
	}
	id := num(m, "id")
	if m["payment_status"] != "PARTIAL" || num(m, "total") != 305000 || num(m, "paid_amount") != 205000 || num(m, "change_amount") != 50000 {
		t.Fatalf("order %v", m)
	}
	if e.qty(a) != 0 || e.qty(b) != 2 {
		t.Fatalf("stock A=%d B=%d", e.qty(a), e.qty(b))
	}
	if got := e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p.id); got != 2 {
		t.Fatalf("product_stock %d", got)
	}
	// payments
	for method, amt := range map[string]int64{"CASH": 100000, "BANK_TRANSFER": 105000, "DEBT": 100000} {
		if n := e.q1(`SELECT count(*) FROM payments WHERE order_id=$1 AND method=$2::payment_method AND amount=$3`, id, method, amt); n != 1 {
			t.Fatalf("payment %s rows=%d", method, n)
		}
	}
	if got := e.q1(`SELECT change_amount FROM payments WHERE order_id=$1 AND method='CASH'`, id); got != 50000 {
		t.Fatalf("cash change %d", got)
	}
	if bal := e.q1(`SELECT SUM(amount) FROM customer_debt_ledger WHERE customer_id=$1`, cust); bal != 100000 {
		t.Fatalf("debt %d", bal)
	}
	// order_item_batches: tổng base_qty = 13; theo dòng Thùng = 12, factor lưu = 6
	if got := e.q1(`SELECT SUM(oib.base_qty) FROM order_item_batches oib JOIN order_items oi ON oi.id=oib.order_item_id WHERE oi.order_id=$1`, id); got != 13 {
		t.Fatalf("sum base_qty %d", got)
	}
	if got := e.q1(`SELECT SUM(oib.base_qty) FROM order_item_batches oib JOIN order_items oi ON oi.id=oib.order_item_id WHERE oi.order_id=$1 AND oi.unit_id=$2`, id, p.thung); got != 12 {
		t.Fatalf("thung base_qty %d", got)
	}
	if got := e.q1(`SELECT factor FROM order_items WHERE order_id=$1 AND unit_id=$2`, id, p.thung); got != 6 {
		t.Fatalf("factor %d", got)
	}
	// FEFO: dòng Thùng lấy hết A(5)+7 B; dòng Lon lấy B. COGS = 5*10000 + 8*12000 = 146000
	if got := e.q1(`SELECT cogs_amount FROM orders WHERE id=$1`, id); got != 146000 {
		t.Fatalf("cogs %d", got)
	}
	// movements SALE của đơn: Σ = -13, ref đúng đơn; mỗi dòng/lô có movement
	if got := e.q1(`SELECT SUM(qty_delta) FROM stock_movements WHERE type='SALE' AND ref_type='order' AND ref_id=$1`, id); got != -13 {
		t.Fatalf("SALE movements sum %d", got)
	}
	if n := e.q1(`SELECT count(*) FROM stock_movements WHERE type='SALE' AND ref_id=$1 AND qty_delta >= 0`, id); n != 0 {
		t.Fatalf("non-negative SALE movements %d", n)
	}
	e.invariants()
}

// Tổng trừ = tổng bán sau bán đồng thời nhiều SKU/nhiều lô (movements khớp từng lô).
func TestConcurrentMultiSKU_SumMovementsEqualsSold(t *testing.T) {
	e := newEnv(t)
	p1 := e.seedProduct("C1")
	p2 := e.seedProduct("C2")
	e.seedBatch(p1, "A", 10, 7, 10000)
	e.seedBatch(p1, "B", 40, 7, 10000)
	e.seedBatch(p2, "A", 10, 7, 10000)
	e.seedBatch(p2, "B", 40, 7, 10000)
	const n = 24
	done := make(chan int, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			// đảo thứ tự dòng để kiểm tra không deadlock (khóa theo product_id tăng dần)
			a, b := p1.lon, p2.lon
			if i%2 == 1 {
				a, b = b, a
			}
			body := fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1},{"unit_id":%d,"qty":1}],"payments":%s}`, a, b, cash(50000))
			c, _ := e.sell(auth.RoleCashier, body)
			done <- c
		}(i)
	}
	ok := 0
	for i := 0; i < n; i++ {
		switch c := <-done; c {
		case 201:
			ok++
		case 409:
		default:
			t.Fatalf("status %d", c)
		}
	}
	if ok != 14 {
		t.Fatalf("ok=%d want 14", ok)
	}
	if got := e.q1(`SELECT -SUM(qty_delta) FROM stock_movements WHERE type='SALE'`); got != int64(ok*2) {
		t.Fatalf("sold movements %d want %d", got, ok*2)
	}
	if got := e.q1(`SELECT SUM(qty_on_hand) FROM stock_batches`); got != 0 {
		t.Fatalf("stock left %d", got)
	}
	if got := e.q1(`SELECT count(*) FROM orders`); got != int64(ok) {
		t.Fatalf("orders %d", got)
	}
	e.invariants()
}

func TestMoreValidationAndErrors(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("V2")
	e.seedBatch(p, "B", 30, 50, 10000)
	phone := "84900000333"
	cust := e.seedCustomer(&phone, 0)
	big := int64(100_000_000_001)
	cases := []struct {
		name, body string
		status     int
		code       string
	}{
		{"bad json", `{`, 422, "VALIDATION_ERROR"},
		{"bad method", one(p.lon, 1, `[{"method":"CARD","amount":25000}]`), 422, "VALIDATION_ERROR"},
		{"amount zero", one(p.lon, 1, `[{"method":"CASH","amount":0}]`), 422, "VALIDATION_ERROR"},
		{"cash_received on bank", one(p.lon, 1, `[{"method":"BANK_TRANSFER","amount":25000,"cash_received":25000}]`), 422, "VALIDATION_ERROR"},
		{"no payments", fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1}],"payments":[]}`, p.lon), 422, "VALIDATION_ERROR"},
		{"neg discount", fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"discount_amount":-1}],"payments":%s}`, p.lon, cash(25000)), 422, "VALIDATION_ERROR"},
		{"neg unit_price", fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"unit_price":-1}],"payments":%s}`, p.lon, cash(25000)), 422, "VALIDATION_ERROR"},
		{"qty too big", one(p.lon, 100001, cash(25000)), 422, "VALIDATION_ERROR"},
		{"neg order discount", fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1}],"order_discount":-5,"payments":%s}`, p.lon, cash(25000)), 422, "VALIDATION_ERROR"},
		{"order discount > subtotal", fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1}],"order_discount":30000,"payments":%s}`, p.lon, cash(1)), 422, "VALIDATION_ERROR"},
		{"points unsupported", fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1}],"points_redeem":5,"payments":%s}`, p.lon, cash(25000)), 422, "VALIDATION_ERROR"},
		{"note too long", fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1}],"note":"%s","payments":%s}`, p.lon, string(make([]byte, 0))+repeat("x", 501), cash(25000)), 422, "VALIDATION_ERROR"},
		{"money overflow", fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"discount_amount":%d}],"payments":%s}`, p.lon, big, cash(1)), 422, "VALIDATION_ERROR"},
		{"debt unknown customer", fmt.Sprintf(`{"customer_id":999999,"items":[{"unit_id":%d,"qty":1}],"payments":[{"method":"DEBT","amount":25000}]}`, p.lon), 422, "VALIDATION_ERROR"},
		{"debt limit zero cashier", fmt.Sprintf(`{"customer_id":%d,"items":[{"unit_id":%d,"qty":1}],"payments":[{"method":"DEBT","amount":25000}]}`, cust, p.lon), 403, "DEBT_LIMIT_EXCEEDED"},
	}
	for _, c := range cases {
		st, m := e.sell(auth.RoleCashier, c.body)
		if st != c.status || (c.code != "" && code(m) != c.code) {
			t.Errorf("%s: got %d %v", c.name, st, m)
		}
	}
	// unit không sellable / sản phẩm ngừng bán
	e.q1(`WITH u AS (UPDATE product_units SET is_sellable=false WHERE id=$1 RETURNING 1) SELECT count(*) FROM u`, p.thung)
	if st, m := e.sell(auth.RoleCashier, one(p.thung, 1, cash(140000))); st != 422 {
		t.Errorf("unsellable: %d %v", st, m)
	}
	e.q1(`WITH u AS (UPDATE products SET is_active=false WHERE id=$1 RETURNING 1) SELECT count(*) FROM u`, p.id)
	if st, m := e.sell(auth.RoleCashier, one(p.lon, 1, cash(25000))); st != 422 {
		t.Errorf("inactive product: %d %v", st, m)
	}
	// không token
	req := e.app.Router
	_ = req
	if n := e.q1(`SELECT count(*) FROM orders`); n != 0 {
		t.Fatalf("orders %d", n)
	}
	e.invariants()
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for i := 0; i < n; i++ {
		out = append(out, s...)
	}
	return string(out)
}
