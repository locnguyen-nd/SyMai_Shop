package order_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/order"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

type env struct {
	t   *testing.T
	app *testutil.App
	tok map[auth.Role]string
	uid map[auth.Role]int64
	n   int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, app: testutil.NewApp(t), tok: map[auth.Role]string{}, uid: map[auth.Role]int64{}}
	for _, r := range []auth.Role{auth.RoleOwner, auth.RoleManager, auth.RoleCashier, auth.RoleWarehouse} {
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

func (e *env) post(role auth.Role, body, key string) (int, map[string]any, http.Header) {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/pos/orders", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m, rec.Header()
}

func (e *env) sell(role auth.Role, body string) (int, map[string]any) {
	e.t.Helper()
	c, m, _ := e.post(role, body, uuid.NewString())
	return c, m
}

type product struct{ id, lon, thung int64 }

func (e *env) seedProduct(sku string) product {
	e.t.Helper()
	ctx := context.Background()
	var p product
	if err := e.app.Pool.QueryRow(ctx,
		`INSERT INTO products (sku, name, slug, base_unit_name) VALUES ($1::text,$2,$1::text,'Lon') RETURNING id`, sku, "SP "+sku).Scan(&p.id); err != nil {
		e.t.Fatal(err)
	}
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Lon',1,true,25000) RETURNING id`, p.id).Scan(&p.lon); err != nil {
		e.t.Fatal(err)
	}
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Thùng',6,false,140000) RETURNING id`, p.id).Scan(&p.thung); err != nil {
		e.t.Fatal(err)
	}
	return p
}

// seedBatch tạo lô + movement RECEIPT + cộng product_stock (giống CompleteReceipt) để các bất biến kho đúng.
func (e *env) seedBatch(p product, code string, expiryDays int, qty int, cost int64) int64 {
	e.t.Helper()
	ctx := context.Background()
	exp := time.Now().In(time.FixedZone("ICT", 7*3600)).AddDate(0, 0, expiryDays).Format("2006-01-02")
	var id int64
	if err := e.app.Pool.QueryRow(ctx,
		`INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand) VALUES ($1,$2,$3::date,$4,$5,$5) RETURNING id`,
		p.id, code, exp, cost, qty).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.app.Pool.Exec(ctx, `INSERT INTO stock_movements (batch_id, product_id, type, qty_delta, ref_type, ref_id) VALUES ($1,$2,'RECEIPT',$3,'receipt',1)`, id, p.id, qty); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.app.Pool.Exec(ctx,
		`INSERT INTO product_stock (product_id, qty_on_hand) VALUES ($1,$2) ON CONFLICT (product_id, warehouse_id) DO UPDATE SET qty_on_hand = product_stock.qty_on_hand + $2`, p.id, qty); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) seedCustomer(phone *string, limit int64) int64 {
	e.t.Helper()
	e.n++
	var id int64
	if err := e.app.Pool.QueryRow(context.Background(),
		`INSERT INTO customers (phone, name, debt_limit) VALUES ($1,$2,$3) RETURNING id`, phone, fmt.Sprintf("KH %d", e.n), limit).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) q1(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func (e *env) qty(batch int64) int64 {
	return e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, batch)
}

func (e *env) invariants() {
	e.t.Helper()
	if n := e.q1(`SELECT count(*) FROM stock_batches b WHERE b.qty_on_hand <> COALESCE((SELECT SUM(qty_delta) FROM stock_movements m WHERE m.batch_id=b.id),0)`); n != 0 {
		e.t.Fatalf("%d batches violate sum(movements)=qty_on_hand", n)
	}
	if n := e.q1(`SELECT count(*) FROM product_stock s WHERE s.qty_on_hand <> COALESCE((SELECT SUM(qty_on_hand) FROM stock_batches b WHERE b.product_id=s.product_id),0)`); n != 0 {
		e.t.Fatalf("%d product_stock rows differ from sum of batches", n)
	}
}

func cash(amount int64) string {
	return fmt.Sprintf(`[{"method":"CASH","amount":%d,"cash_received":%d}]`, amount, amount)
}

func one(unit int64, qty int, payments string) string {
	return fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":%d}],"payments":%s}`, unit, qty, payments)
}

func code(m map[string]any) string { s, _ := m["code"].(string); return s }
func num(m map[string]any, k string) int64 {
	f, _ := m[k].(float64)
	return int64(f)
}

func TestAC1_FEFOSplitsAcrossBatches(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("A1")
	a := e.seedBatch(p, "A", 14, 3, 10000)
	b := e.seedBatch(p, "B", 90, 5, 12000)
	c, m := e.sell(auth.RoleCashier, one(p.thung, 1, cash(140000)))
	if c != 201 {
		t.Fatalf("status %d %v", c, m)
	}
	if e.qty(a) != 0 || e.qty(b) != 2 {
		t.Fatalf("stock A=%d B=%d", e.qty(a), e.qty(b))
	}
	if n := e.q1(`SELECT count(*) FROM order_item_batches`); n != 2 {
		t.Fatalf("order_item_batches rows = %d", n)
	}
	items := m["items"].([]any)
	bs := items[0].(map[string]any)["batches"].([]any)
	if len(bs) != 2 || num(bs[0].(map[string]any), "base_qty") != 3 || num(bs[1].(map[string]any), "base_qty") != 3 {
		t.Fatalf("batches %v", bs)
	}
	if bs[0].(map[string]any)["batch_code"] != "A" {
		t.Fatalf("first batch must be earliest expiry: %v", bs)
	}
	if m["status"] != "COMPLETED" || m["payment_status"] != "PAID" || num(m, "total") != 140000 {
		t.Fatalf("order %v", m)
	}
	want := "SM" + time.Now().In(time.FixedZone("ICT", 7*3600)).Format("060102") + "0001"
	if code(m) != want && !strings.HasPrefix(code(m), want[:8]) {
		t.Fatalf("code %q want prefix of %q", code(m), want)
	}
	if n := e.q1(`SELECT count(*) FROM outbox_events WHERE event_type='order.created' AND status='PENDING'`); n != 1 {
		t.Fatalf("outbox = %d", n)
	}
	e.invariants()
}

func TestAC2_ExpiredBatchNotSold_InsufficientStock(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("A2")
	x := e.seedBatch(p, "X", -1, 9, 10000) // hết hạn hôm qua
	y := e.seedBatch(p, "Y", 30, 2, 10000)
	c, m := e.sell(auth.RoleCashier, one(p.lon, 3, cash(75000)))
	if c != 409 || code(m) != "INSUFFICIENT_STOCK" {
		t.Fatalf("got %d %v", c, m)
	}
	if e.qty(x) != 9 || e.qty(y) != 2 {
		t.Fatalf("stock changed X=%d Y=%d", e.qty(x), e.qty(y))
	}
	for _, tb := range []string{"orders", "order_items", "payments", "outbox_events", "daily_counters"} {
		if n := e.q1(`SELECT count(*) FROM ` + tb); n != 0 {
			t.Fatalf("%s has %d rows after failed order", tb, n)
		}
	}
	if n := e.q1(`SELECT count(*) FROM stock_movements WHERE type='SALE'`); n != 0 {
		t.Fatalf("SALE movements = %d", n)
	}
	e.invariants()
}

func TestAC3_Concurrent20Requests(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("A3")
	b1 := e.seedBatch(p, "B1", 20, 4, 10000)
	b2 := e.seedBatch(p, "B2", 60, 6, 11000)
	const n = 20
	var wg sync.WaitGroup
	codes := make([]int, n)
	bodies := make([]map[string]any, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			role := auth.RoleCashier
			if i%2 == 1 {
				role = auth.RoleManager
			}
			codes[i], bodies[i] = e.sell(role, one(p.lon, 1, cash(25000)))
		}(i)
	}
	close(start)
	wg.Wait()
	ok, conflict := 0, 0
	for i, c := range codes {
		switch c {
		case 201:
			ok++
		case 409:
			conflict++
			if code(bodies[i]) != "INSUFFICIENT_STOCK" {
				t.Fatalf("409 with code %q", code(bodies[i]))
			}
		default:
			t.Fatalf("unexpected status %d %v", c, bodies[i])
		}
	}
	if ok != 10 || conflict != 10 {
		t.Fatalf("ok=%d conflict=%d", ok, conflict)
	}
	if e.qty(b1) != 0 || e.qty(b2) != 0 {
		t.Fatalf("stock left b1=%d b2=%d", e.qty(b1), e.qty(b2))
	}
	if got := e.q1(`SELECT count(DISTINCT code) FROM orders`); got != 10 {
		t.Fatalf("distinct order codes = %d", got)
	}
	e.invariants()
}

func TestAC4_IdempotencyReplay(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("A4")
	e.seedBatch(p, "B", 30, 10, 10000)
	key := uuid.NewString()
	body := one(p.lon, 2, cash(50000))
	c1, m1, _ := e.post(auth.RoleCashier, body, key)
	c2, m2, h2 := e.post(auth.RoleCashier, body, key)
	if c1 != 201 || c2 != 201 {
		t.Fatalf("%d %d %v", c1, c2, m2)
	}
	if h2.Get("Idempotent-Replayed") != "true" || num(m1, "id") != num(m2, "id") || code(m1) != code(m2) {
		t.Fatalf("replay mismatch %v vs %v", m1, m2)
	}
	if n := e.q1(`SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("orders = %d", n)
	}
	if n := e.q1(`SELECT SUM(qty_on_hand) FROM stock_batches`); n != 8 {
		t.Fatalf("stock = %d", n)
	}
	// cùng key, body khác -> 409 IDEMPOTENCY_CONFLICT
	if c, m, _ := e.post(auth.RoleCashier, one(p.lon, 3, cash(75000)), key); c != 409 || code(m) != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("got %d %v", c, m)
	}
	// cùng key nhưng user khác -> không phát lại đơn của người khác
	c3, m3, h3 := e.post(auth.RoleManager, body, key)
	if c3 != 201 || h3.Get("Idempotent-Replayed") != "" || num(m3, "id") == num(m1, "id") {
		t.Fatalf("other user must create own order: %d %v", c3, m3)
	}
	// thiếu key
	if c, m, _ := e.post(auth.RoleCashier, body, ""); c != 422 {
		t.Fatalf("missing key: %d %v", c, m)
	}
}

func TestAC4_ConcurrentSameKeyCreatesOneOrder(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("A4b")
	e.seedBatch(p, "B", 30, 10, 10000)
	key := uuid.NewString()
	body := one(p.lon, 1, cash(25000))
	var wg sync.WaitGroup
	ids := make([]int64, 5)
	sts := make([]int, 5)
	for i := range ids {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, m, _ := e.post(auth.RoleCashier, body, key)
			sts[i] = c
			if c == 201 {
				ids[i] = num(m, "id")
			}
		}(i)
	}
	wg.Wait()
	if n := e.q1(`SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("orders = %d", n)
	}
	// request chờ quá WaitTimeout của middleware (máy chậm) có thể nhận 409 "đang xử lý"; các 201 phải cùng 1 đơn.
	var first int64
	for i, id := range ids {
		if sts[i] != 201 && sts[i] != 409 {
			t.Fatalf("statuses %v", sts)
		}
		if id != 0 && first != 0 && id != first {
			t.Fatalf("ids %v statuses %v", ids, sts)
		}
		if id != 0 {
			first = id
		}
	}
	if first == 0 {
		t.Fatalf("no request succeeded: %v", sts)
	}
}

func issue(t *testing.T, e *env, action string) string {
	t.Helper()
	tok, err := order.IssueApproval(context.Background(), e.app.Pool, e.uid[auth.RoleManager], action, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestAC5_DiscountApproval(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("A5")
	b := e.seedBatch(p, "B", 30, 20, 10000)
	// 10% của 100.000 (4 Lon) = 10.000 > 5%
	body := func(extra string) string {
		return fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":4,"discount_amount":10000}],"payments":%s%s}`, p.lon, cash(90000), extra)
	}
	c, m := e.sell(auth.RoleCashier, body(""))
	if c != 403 || code(m) != "APPROVAL_REQUIRED" {
		t.Fatalf("got %d %v", c, m)
	}
	if e.qty(b) != 20 || e.q1(`SELECT count(*) FROM orders`) != 0 {
		t.Fatal("DB changed on 403")
	}
	// giảm đúng 5% (5.000) được phép
	if c, m := e.sell(auth.RoleCashier, fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":4,"discount_amount":5000}],"payments":%s}`, p.lon, cash(95000))); c != 201 {
		t.Fatalf("5%% discount: %d %v", c, m)
	}
	// token sai / sai action
	if c, m := e.sell(auth.RoleCashier, body(`,"approval_token":"nope"`)); c != 403 || code(m) != "APPROVAL_REQUIRED" {
		t.Fatalf("bad token: %d %v", c, m)
	}
	wrong := issue(t, e, order.ActionDebtOverLimit)
	if c, m := e.sell(auth.RoleCashier, body(`,"approval_token":"`+wrong+`"`)); c != 403 {
		t.Fatalf("wrong action token: %d %v", c, m)
	}
	// token đúng dùng được 1 lần
	tok := issue(t, e, order.ActionDiscountOverLimit)
	if c, m := e.sell(auth.RoleCashier, body(`,"approval_token":"`+tok+`"`)); c != 201 {
		t.Fatalf("with token: %d %v", c, m)
	}
	if c, m := e.sell(auth.RoleCashier, body(`,"approval_token":"`+tok+`"`)); c != 403 || code(m) != "APPROVAL_REQUIRED" {
		t.Fatalf("token reuse: %d %v", c, m)
	}
	// MANAGER không cần token
	if c, m := e.sell(auth.RoleManager, body("")); c != 201 {
		t.Fatalf("manager: %d %v", c, m)
	}
	// giảm cấp đơn cũng tính
	if c, m := e.sell(auth.RoleCashier, fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":4}],"order_discount":20000,"payments":%s}`, p.lon, cash(80000))); c != 403 {
		t.Fatalf("order discount: %d %v", c, m)
	}
	e.invariants()
}

func TestAC6_DebtLimit(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("A6")
	b := e.seedBatch(p, "B", 30, 100, 10000)
	phone := "84912345678"
	cust := e.seedCustomer(&phone, 200000)
	pay := `[{"method":"CASH","amount":500000,"cash_received":500000},{"method":"DEBT","amount":300000}]`
	body := func(extra string) string {
		return fmt.Sprintf(`{"customer_id":%d,"items":[{"unit_id":%d,"qty":32}],"payments":%s%s}`, cust, p.lon, pay, extra)
	}
	c, m := e.sell(auth.RoleCashier, body("")) // 32*25000 = 800000
	if c != 403 || code(m) != "DEBT_LIMIT_EXCEEDED" {
		t.Fatalf("got %d %v", c, m)
	}
	if e.qty(b) != 100 || e.q1(`SELECT count(*) FROM orders`) != 0 || e.q1(`SELECT count(*) FROM customer_debt_ledger`) != 0 {
		t.Fatal("DB changed on 403")
	}
	// token DEBT_OVER_LIMIT cho phép
	tok := issue(t, e, order.ActionDebtOverLimit)
	c, m = e.sell(auth.RoleCashier, body(`,"approval_token":"`+tok+`"`))
	if c != 201 || m["payment_status"] != "PARTIAL" || num(m, "paid_amount") != 500000 {
		t.Fatalf("with token: %d %v", c, m)
	}
	if bal := e.q1(`SELECT SUM(amount) FROM customer_debt_ledger WHERE customer_id=$1`, cust); bal != 300000 {
		t.Fatalf("debt balance %d", bal)
	}
	if n := e.q1(`SELECT count(*) FROM payments WHERE method='DEBT' AND amount=300000`); n != 1 {
		t.Fatalf("debt payment rows %d", n)
	}
	// MANAGER bỏ qua hạn mức
	if c, m := e.sell(auth.RoleManager, body("")); c != 201 {
		t.Fatalf("manager bypass: %d %v", c, m)
	}
	// trong hạn mức: khách mới limit 400k
	cust2 := e.seedCustomer(&phone2, 400000)
	ok := fmt.Sprintf(`{"customer_id":%d,"items":[{"unit_id":%d,"qty":4}],"payments":[{"method":"DEBT","amount":100000}]}`, cust2, p.lon)
	if c, m := e.sell(auth.RoleCashier, ok); c != 201 || m["payment_status"] != "UNPAID" {
		t.Fatalf("within limit: %d %v", c, m)
	}
	// khách không SĐT không được nợ
	cust3 := e.seedCustomer(nil, 1000000)
	nophone := fmt.Sprintf(`{"customer_id":%d,"items":[{"unit_id":%d,"qty":1}],"payments":[{"method":"DEBT","amount":25000}]}`, cust3, p.lon)
	if c, m := e.sell(auth.RoleManager, nophone); c != 422 || code(m) != "CUSTOMER_PHONE_REQUIRED" {
		t.Fatalf("no phone: %d %v", c, m)
	}
	// DEBT không có khách
	if c, _ := e.sell(auth.RoleCashier, one(p.lon, 1, `[{"method":"DEBT","amount":25000}]`)); c != 422 {
		t.Fatalf("debt without customer: %d", c)
	}
	e.invariants()
}

var phone2 = "84987654321"

func TestAC7_COGSFromBatchCosts(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("A7")
	e.seedBatch(p, "A", 10, 3, 10000)
	e.seedBatch(p, "B", 50, 5, 12000)
	body := fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1},{"unit_id":%d,"qty":1}],"payments":%s}`, p.thung, p.lon, cash(165000))
	c, m := e.sell(auth.RoleCashier, body)
	if c != 201 {
		t.Fatalf("%d %v", c, m)
	}
	// Thùng 6 Lon: 3*10000 + 3*12000 = 66000; Lon: 1*12000
	id := num(m, "id")
	if got := e.q1(`SELECT cogs_amount FROM orders WHERE id=$1`, id); got != 78000 {
		t.Fatalf("orders.cogs_amount = %d want 78000", got)
	}
	if got := e.q1(`SELECT SUM(base_qty*unit_cost) FROM order_item_batches oib JOIN order_items oi ON oi.id=oib.order_item_id WHERE oi.order_id=$1`, id); got != 78000 {
		t.Fatalf("sum batches = %d", got)
	}
	if got := e.q1(`SELECT SUM(cogs_amount) FROM order_items WHERE order_id=$1`, id); got != 78000 {
		t.Fatalf("sum items = %d", got)
	}
	e.invariants()
}

func TestValidationAndPriceChanged(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("V1")
	b := e.seedBatch(p, "B", 30, 10, 10000)
	cases := []struct {
		name, body string
		role       auth.Role
		status     int
		code       string
	}{
		{"price changed", fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"unit_price":20000}],"payments":%s}`, p.lon, cash(20000)), auth.RoleCashier, 409, "PRICE_CHANGED"},
		{"payments mismatch", one(p.lon, 1, cash(24000)), auth.RoleCashier, 422, "VALIDATION_ERROR"},
		{"unknown unit", one(999999, 1, cash(25000)), auth.RoleCashier, 422, "VALIDATION_ERROR"},
		{"qty zero", one(p.lon, 0, cash(25000)), auth.RoleCashier, 422, "VALIDATION_ERROR"},
		{"empty items", `{"items":[],"payments":` + cash(1) + `}`, auth.RoleCashier, 422, "VALIDATION_ERROR"},
		{"cash_received < amount", one(p.lon, 1, `[{"method":"CASH","amount":25000,"cash_received":1000}]`), auth.RoleCashier, 422, "VALIDATION_ERROR"},
		{"voucher unsupported", fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1}],"voucher_code":"X","payments":%s}`, p.lon, cash(25000)), auth.RoleCashier, 422, "VALIDATION_ERROR"},
		{"warehouse forbidden", one(p.lon, 1, cash(25000)), auth.RoleWarehouse, 403, "FORBIDDEN"},
		{"discount > line", fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"discount_amount":30000}],"payments":%s}`, p.lon, cash(1)), auth.RoleOwner, 422, "VALIDATION_ERROR"},
	}
	for _, c := range cases {
		st, m := e.sell(c.role, c.body)
		if st != c.status || code(m) != c.code {
			t.Errorf("%s: got %d %v", c.name, st, m)
		}
	}
	if e.qty(b) != 10 || e.q1(`SELECT count(*) FROM orders`) != 0 {
		t.Fatal("DB changed by rejected requests")
	}
	// tiền thừa
	c, m := e.sell(auth.RoleCashier, one(p.lon, 1, `[{"method":"CASH","amount":25000,"cash_received":50000}]`))
	if c != 201 || num(m, "change_amount") != 25000 {
		t.Fatalf("change: %d %v", c, m)
	}
	// nhiều dòng cùng sản phẩm + 2 đơn vị khác nhau; mã đơn tuần tự
	c, m2 := e.sell(auth.RoleCashier, fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1},{"unit_id":%d,"qty":2}],"payments":%s}`, p.thung, p.lon, cash(190000)))
	if c != 201 {
		t.Fatalf("%d %v", c, m2)
	}
	codes := []string{code(m), code(m2)}
	if !sort.StringsAreSorted(codes) || codes[0] == codes[1] || !strings.HasPrefix(codes[0], "SM") || len(codes[0]) != 12 {
		t.Fatalf("codes %v", codes)
	}
	e.invariants()
}

// AC8: đo p95 đơn 5 dòng tuần tự (ngưỡng spec 150ms trên VPS 1 vCPU; máy test chạy chung nhiều tiến trình nên chỉ log + ngưỡng lỏng).
func TestAC8_LatencyFiveLines(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	e := newEnv(t)
	var units []int64
	for i := 0; i < 5; i++ {
		p := e.seedProduct(fmt.Sprintf("P%d", i))
		e.seedBatch(p, "B1", 30, 500, 10000)
		e.seedBatch(p, "B2", 200, 500, 11000)
		units = append(units, p.lon)
	}
	var items []string
	for _, u := range units {
		items = append(items, fmt.Sprintf(`{"unit_id":%d,"qty":2}`, u))
	}
	body := `{"items":[` + strings.Join(items, ",") + `],"payments":` + cash(250000) + `}`
	const n = 100
	d := make([]time.Duration, 0, n)
	for i := 0; i < n; i++ {
		t0 := time.Now()
		c, m, _ := e.post(auth.RoleCashier, body, uuid.NewString())
		if c != 201 {
			t.Fatalf("%d %v", c, m)
		}
		d = append(d, time.Since(t0))
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	p95 := d[n*95/100-1]
	t.Logf("5-line POS order: n=%d p50=%v p95=%v max=%v", n, d[n/2], p95, d[n-1])
	// Ngưỡng cứng chỉ bật khi chạy trên máy đo (BENCH_STRICT=1); máy dev chạy chung nhiều tiến trình sẽ chậm bất thường.
	if os.Getenv("BENCH_STRICT") == "1" && p95 > 150*time.Millisecond {
		t.Errorf("p95 %v exceeds 150ms", p95)
	}
	e.invariants()
}
