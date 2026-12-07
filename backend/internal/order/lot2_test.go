package order_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

func (e *env) call(role auth.Role, method, path, body string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	if method == http.MethodPost {
		req.Header.Set("Idempotency-Key", uuid.NewString())
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func items(m map[string]any) []map[string]any {
	var out []map[string]any
	for _, v := range m["items"].([]any) {
		out = append(out, v.(map[string]any))
	}
	return out
}

// Lô 2: GET /orders lọc theo kênh/trạng thái/ngày/q, cursor, chi tiết kèm lô.
func TestLot2_OrderListAndDetail(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("L1")
	e.seedBatch(p, "A", 20, 50, 10000)
	phone := "0912345678"
	cust := e.seedCustomer(&phone, 1_000_000)
	var codes []string
	for i := 0; i < 3; i++ {
		body := fmt.Sprintf(`{"customer_id":%d,"items":[{"unit_id":%d,"qty":1}],"payments":%s}`, cust, p.lon, cash(25000))
		c, m := e.sell(auth.RoleStaff, body)
		if c != 201 {
			t.Fatalf("sell %d: %d %v", i, c, m)
		}
		codes = append(codes, code(m))
	}
	if _, err := e.app.Pool.Exec(context.Background(),
		`INSERT INTO orders (code, channel, status, payment_status, fulfillment, customer_name, customer_phone, subtotal, total)
		 VALUES ('SM2612060999','WEB','NEW','UNPAID','DELIVERY','Chị Lan','0988000111',50000,50000)`); err != nil {
		t.Fatal(err)
	}

	c, m := e.call(auth.RoleStaff, "GET", "/orders?limit=2", "")
	if c != 200 || len(items(m)) != 2 || m["next_cursor"] == nil {
		t.Fatalf("page1: %d %v", c, m)
	}
	first := items(m)[0]
	if first["code"] != "SM2612060999" || first["channel"] != "WEB" || first["customer"].(map[string]any)["name"] != "Chị Lan" {
		t.Fatalf("newest first: %v", first)
	}
	_, m2 := e.call(auth.RoleStaff, "GET", "/orders?limit=2&cursor="+m["next_cursor"].(string), "")
	if len(items(m2)) != 2 || m2["next_cursor"] != nil {
		t.Fatalf("page2: %v", m2)
	}
	it := items(m2)[0]
	if its := it["items"].([]any); len(its) != 1 || its[0].(map[string]any)["unit_name"] != "Lon" {
		t.Fatalf("list items: %v", it["items"])
	}
	if pays := it["payments"].([]any); len(pays) != 1 || pays[0].(map[string]any)["method"] != "CASH" {
		t.Fatalf("list payments: %v", it["payments"])
	}

	for q, want := range map[string]int{
		"channel=POS": 3, "channel=WEB": 1, "status=COMPLETED": 3, "status=NEW": 1, "q=0912345678": 3, "q=lan": 1,
		"q=" + codes[1]: 1, "from=2000-01-01&to=2000-01-02": 0, "from=2000-01-01": 4,
	} {
		c, m := e.call(auth.RoleOwner, "GET", "/orders?"+q, "")
		if c != 200 || len(items(m)) != want {
			t.Errorf("?%s => %d, %d items want %d", q, c, len(items(m)), want)
		}
	}
	for _, q := range []string{"channel=X", "status=Z", "from=01-01-2026", "limit=0", "cursor=abc"} {
		if c, _ := e.call(auth.RoleOwner, "GET", "/orders?"+q, ""); c != 422 {
			t.Errorf("?%s => %d want 422", q, c)
		}
	}

	var oid int64 = e.q1(`SELECT id FROM orders WHERE code=$1`, codes[0])
	c, d := e.call(auth.RoleStaff, "GET", fmt.Sprintf("/orders/%d", oid), "")
	b := d["items"].([]any)[0].(map[string]any)["batches"].([]any)
	if c != 200 || d["code"] != codes[0] || len(b) != 1 || b[0].(map[string]any)["batch_code"] != "A" {
		t.Fatalf("detail: %d %v", c, d)
	}
	if _, ok := d["cogs_amount"]; ok {
		t.Fatal("cogs must not be exposed")
	}
	if c, _ := e.call(auth.RoleStaff, "GET", "/orders/999999", ""); c != 404 {
		t.Fatalf("missing order: %d", c)
	}
	if c, _, _ := e.get("", "/v1/orders"); c != 401 {
		t.Fatalf("anon: %d", c)
	}
}

func (e *env) get(role auth.Role, path string) (int, map[string]any, http.Header) {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if role != "" {
		req.Header.Set("Authorization", "Bearer "+e.tok[role])
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m, rec.Header()
}

// Lô 2: meta.lines liệt kê MỌI dòng PRICE_CHANGED / INSUFFICIENT_STOCK.
func TestLot2_ProblemLines(t *testing.T) {
	e := newEnv(t)
	a, b, c3 := e.seedProduct("M1"), e.seedProduct("M2"), e.seedProduct("M3")
	e.seedBatch(a, "A", 30, 3, 10000)   // 3 lon
	e.seedBatch(c3, "C", 30, 20, 10000) // đủ hàng
	_ = b                               // M2 không có lô -> hết hàng

	// PRICE_CHANGED: 2 dòng lệch giá, 1 dòng đúng
	body := fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"unit_price":1},{"unit_id":%d,"qty":1,"unit_price":25000},{"unit_id":%d,"qty":1,"unit_price":2}],"payments":%s}`,
		a.lon, c3.lon, b.lon, cash(75000))
	code409, m := e.sell(auth.RoleStaff, body)
	meta, _ := m["meta"].(map[string]any)
	lines, _ := meta["lines"].([]any)
	if code409 != 409 || m["code"] != "PRICE_CHANGED" || len(lines) != 2 {
		t.Fatalf("price: %d %v", code409, m)
	}
	l0 := lines[0].(map[string]any)
	if l0["line_index"] != float64(0) || l0["reason"] != "PRICE_CHANGED" || l0["client_price"] != float64(1) || l0["server_price"] != float64(25000) || l0["unit_id"] != float64(a.lon) {
		t.Fatalf("line0: %v", l0)
	}
	if meta["unit_id"] != float64(a.lon) || meta["price"] != float64(25000) { // khóa cũ vẫn còn cho client cũ
		t.Fatalf("legacy meta: %v", meta)
	}

	// INSUFFICIENT_STOCK: dòng 0 thiếu (cần 12 lon = 2 thùng, có 3 lon -> có 0 thùng), dòng 1 hết hàng, dòng 2 đủ
	body = fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":2},{"unit_id":%d,"qty":1},{"unit_id":%d,"qty":1}],"payments":%s}`,
		a.thung, b.lon, c3.lon, cash(280000+25000+25000))
	code409, m = e.sell(auth.RoleStaff, body)
	meta, _ = m["meta"].(map[string]any)
	lines, _ = meta["lines"].([]any)
	if code409 != 409 || m["code"] != "INSUFFICIENT_STOCK" || len(lines) != 2 {
		t.Fatalf("stock: %d %v", code409, m)
	}
	s0, s1 := lines[0].(map[string]any), lines[1].(map[string]any)
	if s0["line_index"] != float64(0) || s0["reason"] != "INSUFFICIENT_STOCK" || s0["requested_qty"] != float64(2) || s0["available_qty"] != float64(0) {
		t.Fatalf("s0: %v", s0)
	}
	if s1["line_index"] != float64(1) || s1["reason"] != "OUT_OF_STOCK" || s1["available_qty"] != float64(0) {
		t.Fatalf("s1: %v", s1)
	}
	e.invariants()
}

// Lô 2: VietQR order_ref: checkout dùng ref làm mã đơn, ref chỉ dùng 1 lần, của người khác/lạ/hết hạn -> 409,
// giao dịch ngân hàng về trước được tự khớp.
func TestLot2_OrderRefCheckout(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for k, v := range map[string]string{"bank.bin": `"970436"`, "bank.account_no": `"0123456789"`} {
		if _, err := e.app.Pool.Exec(ctx, `INSERT INTO settings (key,value) VALUES ($1,$2::jsonb)`, k, v); err != nil {
			t.Fatal(err)
		}
	}
	p := e.seedProduct("R1")
	e.seedBatch(p, "A", 30, 50, 10000)

	qr := func(role auth.Role) string {
		c, m := e.call(role, "POST", "/pos/vietqr", `{"amount":25000}`)
		if c != 200 {
			t.Fatalf("vietqr: %d %v", c, m)
		}
		return m["ref"].(string)
	}
	bank := func(string) string { return `[{"method":"BANK_TRANSFER","amount":25000}]` }
	ref := qr(auth.RoleStaff)
	// CK về TRƯỚC khi tạo đơn: chưa có đơn nên nằm ở hàng đợi "chưa gán"
	if _, err := e.app.Pool.Exec(ctx,
		`INSERT INTO bank_transactions (provider, provider_txn_id, amount, content, txn_time, raw) VALUES ('sepay','T1',25000,$1,now(),'{"transferType":"in"}')`,
		"MBVCB.123 "+ref+" chuyen khoan"); err != nil {
		t.Fatal(err)
	}
	body := func(ref string) string {
		return fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1}],"payments":%s,"order_ref":"%s"}`, p.lon, bank(ref), ref)
	}
	// người khác dùng ref -> 409; ref lạ -> 409; sai định dạng -> 422
	if c, m := e.sell(auth.RoleOwner, body(ref)); c != 409 || m["code"] != "CONFLICT" {
		t.Fatalf("foreign ref: %d %v", c, m)
	}
	if c, _ := e.sell(auth.RoleStaff, body("SM9999999999")); c != 409 {
		t.Fatalf("unknown ref: %d", c)
	}
	if c, _ := e.sell(auth.RoleStaff, body("XYZ")); c != 422 {
		t.Fatalf("bad ref format: %d", c)
	}
	c, m := e.sell(auth.RoleStaff, body(ref))
	if c != 201 || code(m) != ref {
		t.Fatalf("checkout: %d %v", c, m)
	}
	if n := e.q1(`SELECT count(*) FROM bank_transactions WHERE provider_txn_id='T1' AND matched_order_id IS NOT NULL AND payment_id IS NOT NULL`); n != 1 {
		t.Fatal("early bank transaction was not matched at checkout")
	}
	if n := e.q1(`SELECT count(*) FROM payments p JOIN orders o ON o.id=p.order_id WHERE o.code=$1 AND p.bank_txn_id='sepay:T1'`, ref); n != 1 {
		t.Fatal("payment not linked to the bank transaction")
	}
	if n := e.q1(`SELECT count(*) FROM order_refs WHERE code=$1 AND used_at IS NOT NULL AND order_id IS NOT NULL`, ref); n != 1 {
		t.Fatal("ref not marked used")
	}
	// dùng lại -> 409, kho không đổi thêm
	if c, _ := e.sell(auth.RoleStaff, body(ref)); c != 409 {
		t.Fatalf("reuse: %d", c)
	}
	// ref hết hạn -> 409; checkout lỗi (hết hàng) thì ref chưa bị tiêu
	ref2 := qr(auth.RoleStaff)
	if _, err := e.app.Pool.Exec(ctx, `UPDATE order_refs SET expires_at=now()-interval '1 second' WHERE code=$1`, ref2); err != nil {
		t.Fatal(err)
	}
	if c, _ := e.sell(auth.RoleStaff, body(ref2)); c != 409 {
		t.Fatalf("expired: %d", c)
	}
	ref3 := qr(auth.RoleStaff)
	bad := fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":9999}],"payments":[{"method":"BANK_TRANSFER","amount":%d}],"order_ref":"%s"}`, p.lon, 9999*25000, ref3)
	if c, _ := e.sell(auth.RoleStaff, bad); c != 409 {
		t.Fatalf("stock: %d", c)
	}
	if n := e.q1(`SELECT count(*) FROM order_refs WHERE code=$1 AND used_at IS NULL`, ref3); n != 1 {
		t.Fatal("ref consumed by a failed checkout")
	}
	if c, m := e.sell(auth.RoleStaff, body(ref3)); c != 201 || code(m) != ref3 {
		t.Fatalf("retry with same ref: %d %v", c, m)
	}
	e.invariants()
}

// Lô 2: /reports/sales (OWNER) theo day/channel/method/product, điền ngày trống, kiểm tham số.
func TestLot2_ReportsSales(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("S1")
	e.seedBatch(p, "A", 30, 50, 10000)
	if c, m := e.sell(auth.RoleStaff, one(p.lon, 2, cash(50000))); c != 201 {
		t.Fatalf("sell: %d %v", c, m)
	}
	if c, m := e.sell(auth.RoleStaff, one(p.thung, 1, `[{"method":"BANK_TRANSFER","amount":140000}]`)); c != 201 {
		t.Fatalf("sell2: %d %v", c, m)
	}
	day := func() string {
		var d string
		_ = e.app.Pool.QueryRow(context.Background(), `SELECT to_char(now() AT TIME ZONE 'Asia/Ho_Chi_Minh','YYYY-MM-DD')`).Scan(&d)
		return d
	}()
	prev := func() string {
		var d string
		_ = e.app.Pool.QueryRow(context.Background(), `SELECT to_char((now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date - 2,'YYYY-MM-DD')`).Scan(&d)
		return d
	}()
	rows := func(q string) []map[string]any {
		c, m := e.call(auth.RoleOwner, "GET", "/reports/sales?"+q, "")
		if c != 200 {
			t.Fatalf("?%s: %d %v", q, c, m)
		}
		var out []map[string]any
		for _, v := range m["rows"].([]any) {
			out = append(out, v.(map[string]any))
		}
		return out
	}
	d := rows("from=" + prev + "&to=" + day + "&group_by=day")
	if len(d) != 3 || d[0]["revenue"] != float64(0) || d[2]["key"] != day || d[2]["orders"] != float64(2) ||
		d[2]["revenue"] != float64(190000) || d[2]["cogs"] != float64(80000) || d[2]["gross_profit"] != float64(110000) {
		t.Fatalf("day: %v", d)
	}
	ch := rows("from=" + day + "&to=" + day + "&group_by=channel")
	if len(ch) != 1 || ch[0]["key"] != "POS" || ch[0]["revenue"] != float64(190000) {
		t.Fatalf("channel: %v", ch)
	}
	me := rows("from=" + day + "&to=" + day + "&group_by=method")
	if len(me) != 2 || me[0]["key"] != "BANK_TRANSFER" || me[0]["revenue"] != float64(140000) || me[0]["cogs"] != float64(60000) ||
		me[1]["key"] != "CASH" || me[1]["revenue"] != float64(50000) || me[1]["cogs"] != float64(20000) {
		t.Fatalf("method: %v", me)
	}
	pr := rows("from=" + day + "&to=" + day + "&group_by=product")
	if len(pr) != 1 || pr[0]["key"] != "SP S1" || pr[0]["orders"] != float64(2) || pr[0]["revenue"] != float64(190000) {
		t.Fatalf("product: %v", pr)
	}
	// mặc định group_by=day; đơn hủy không tính
	if _, err := e.app.Pool.Exec(context.Background(), `UPDATE orders SET status='CANCELLED' WHERE total=50000`); err != nil {
		t.Fatal(err)
	}
	if ch := rows("from=" + day + "&to=" + day); len(ch) != 1 || ch[0]["revenue"] != float64(140000) {
		t.Fatalf("cancelled excluded: %v", ch)
	}
	for _, q := range []string{"", "from=2026-01-01", "from=2026-02-01&to=2026-01-01", "from=2024-01-01&to=2026-01-01", "from=2026-01-01&to=2026-01-02&group_by=zzz"} {
		if c, _ := e.call(auth.RoleOwner, "GET", "/reports/sales?"+q, ""); c != 422 {
			t.Errorf("?%s => %d want 422", q, c)
		}
	}
	if c, _ := e.call(auth.RoleStaff, "GET", "/reports/sales?from="+day+"&to="+day, ""); c != 403 {
		t.Errorf("staff => %d want 403", c)
	}
}

// Lô 2: /suppliers danh sách + tạo.
func TestLot2_Suppliers(t *testing.T) {
	e := newEnv(t)
	if c, _ := e.call(auth.RoleStaff, "POST", "/suppliers", `{"name":"x"}`); c != 403 {
		t.Fatalf("staff create: %d", c)
	}
	c, m := e.call(auth.RoleOwner, "POST", "/suppliers", `{"name":"Công ty Sữa Việt","phone":"0281234567","address":"Q1, HCM"}`)
	if c != 201 || m["code"] != "NCC001" || m["debt_balance"] != float64(0) || m["phone"] != "0281234567" {
		t.Fatalf("create: %d %v", c, m)
	}
	id := int64(m["id"].(float64))
	if c, m = e.call(auth.RoleOwner, "POST", "/suppliers", `{"name":"Bỉm Tự Nhập","code":"BIM-1"}`); c != 201 || m["code"] != "BIM-1" || m["phone"] != nil {
		t.Fatalf("create code: %d %v", c, m)
	}
	if c, _ = e.call(auth.RoleOwner, "POST", "/suppliers", `{"name":"Trùng mã","code":"BIM-1"}`); c != 409 {
		t.Fatalf("dup code: %d", c)
	}
	if c, _ = e.call(auth.RoleOwner, "POST", "/suppliers", `{"name":" "}`); c != 422 {
		t.Fatalf("blank name: %d", c)
	}
	if _, err := e.app.Pool.Exec(context.Background(), `INSERT INTO supplier_debt_ledger (supplier_id, type, amount) VALUES ($1,'OPENING',2500000)`, id); err != nil {
		t.Fatal(err)
	}
	c, m = e.call(auth.RoleStaff, "GET", "/suppliers", "")
	if c != 200 || len(items(m)) != 2 {
		t.Fatalf("list: %d %v", c, m)
	}
	for q, want := range map[string]int{"has_debt=true": 1, "has_debt=false": 2, "q=sữa": 1, "q=bim-1": 1, "q=0281": 1, "q=%25": 0} {
		if c, m := e.call(auth.RoleOwner, "GET", "/suppliers?"+q, ""); c != 200 || len(items(m)) != want {
			t.Errorf("?%s => %d, %d items want %d", q, c, len(items(m)), want)
		}
	}
	_, m = e.call(auth.RoleOwner, "GET", "/suppliers?has_debt=true", "")
	if items(m)[0]["debt_balance"] != float64(2500000) {
		t.Fatalf("balance: %v", m)
	}
	if c, _ := e.call(auth.RoleOwner, "GET", "/suppliers?has_debt=maybe", ""); c != 422 {
		t.Fatalf("bad has_debt: %d", c)
	}
}
