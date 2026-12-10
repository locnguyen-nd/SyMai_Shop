package inventory_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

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
			`INSERT INTO users (username, full_name, password_hash, role) VALUES ($1::citext,$1::text,'x',$2::user_role) RETURNING id`,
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

func (e *env) call(role auth.Role, method, path, body string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	if role != "" {
		req.Header.Set("Authorization", "Bearer "+e.tok[role])
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

type product struct{ id, baseUnit, boxUnit int64 }

// seedProduct chèn trực tiếp products/product_units (không dùng package catalog): Lon (base) + Thùng (factor 6).
func (e *env) seedProduct(sku string, track bool, minStock int) product {
	e.t.Helper()
	ctx := context.Background()
	var p product
	if err := e.app.Pool.QueryRow(ctx,
		`INSERT INTO products (sku, name, slug, base_unit_name, min_stock, track_expiry) VALUES ($1::text,$2,$1::text,'Lon',$3,$4) RETURNING id`,
		sku, "SP "+sku, minStock, track).Scan(&p.id); err != nil {
		e.t.Fatal(err)
	}
	if err := e.app.Pool.QueryRow(ctx,
		`INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Lon',1,true,25000) RETURNING id`, p.id).Scan(&p.baseUnit); err != nil {
		e.t.Fatal(err)
	}
	if err := e.app.Pool.QueryRow(ctx,
		`INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Thùng',6,false,140000) RETURNING id`, p.id).Scan(&p.boxUnit); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func today() time.Time {
	n := time.Now().In(time.FixedZone("ICT", 7*3600))
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func ds(t time.Time) string { return t.Format("2006-01-02") }

func num(m map[string]any, k string) int64 { return int64(m[k].(float64)) }

func (e *env) q1(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

// invariants: Σ movements = qty_on_hand mỗi lô; product_stock = Σ lô.
func (e *env) invariants() {
	e.t.Helper()
	if n := e.q1(`SELECT count(*) FROM stock_batches b WHERE b.qty_on_hand <> COALESCE((SELECT SUM(qty_delta) FROM stock_movements m WHERE m.batch_id=b.id),0)`); n != 0 {
		e.t.Fatalf("%d batches violate sum(movements)=qty_on_hand", n)
	}
	if n := e.q1(`SELECT count(*) FROM product_stock s WHERE s.qty_on_hand <> COALESCE((SELECT SUM(qty_on_hand) FROM stock_batches b WHERE b.product_id=s.product_id),0)`); n != 0 {
		e.t.Fatalf("%d product_stock rows differ from sum of batches", n)
	}
}

func (e *env) receipt(role auth.Role, body string) (int, map[string]any) {
	return e.call(role, http.MethodPost, "/inventory/receipts", body)
}

func (e *env) receiptAndComplete(body string) map[string]any {
	e.t.Helper()
	code, r := e.receipt(auth.RoleStaff, body)
	if code != 201 {
		e.t.Fatalf("create receipt %d %v", code, r)
	}
	code, r = e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/inventory/receipts/%d/complete", num(r, "id")), "")
	if code != 200 {
		e.t.Fatalf("complete %d %v", code, r)
	}
	return r
}

func TestAC1_AC2_ReceiptCreatesAndMergesBatch(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("SKU1", true, 0)
	exp := ds(today().AddDate(1, 0, 0))

	// DRAFT chưa đổi tồn
	code, r := e.receipt(auth.RoleStaff, fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":2,"unit_cost":100000,"batch_code":"B1","expiry_date":%q}]}`, p.boxUnit, exp))
	if code != 201 || r["status"] != "DRAFT" || !strings.HasPrefix(r["code"].(string), "PN") {
		t.Fatalf("create: %d %v", code, r)
	}
	if num(r, "total_amount") != 200000 {
		t.Fatalf("total %v", r["total_amount"])
	}
	if n := e.q1(`SELECT count(*) FROM stock_batches`); n != 0 {
		t.Fatal("draft must not create batches")
	}
	code, r = e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/inventory/receipts/%d/complete", num(r, "id")), "")
	if code != 200 || r["status"] != "COMPLETED" {
		t.Fatalf("complete: %d %v", code, r)
	}
	item := r["items"].([]any)[0].(map[string]any)
	if item["batch_id"] == nil || num(item, "base_qty") != 12 {
		t.Fatalf("item %v", item)
	}
	if q := e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, num(item, "batch_id")); q != 12 {
		t.Fatalf("batch qty %d", q)
	}
	// 100000/6 = 16666.67 -> làm tròn half-up 16667
	if c := e.q1(`SELECT unit_cost FROM stock_batches WHERE id=$1`, num(item, "batch_id")); c != 16667 {
		t.Fatalf("unit_cost %d", c)
	}
	if n := e.q1(`SELECT qty_delta FROM stock_movements WHERE batch_id=$1 AND type='RECEIPT'`, num(item, "batch_id")); n != 12 {
		t.Fatalf("movement %d", n)
	}
	if q := e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p.id); q != 12 {
		t.Fatalf("product_stock %d", q)
	}

	// AC2: cùng (product, batch_code, expiry) -> cộng dồn, giá vốn bình quân gia quyền.
	e.receiptAndComplete(fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":6,"unit_cost":20000,"batch_code":"B1","expiry_date":%q}]}`, p.baseUnit, exp))
	if n := e.q1(`SELECT count(*) FROM stock_batches WHERE product_id=$1`, p.id); n != 1 {
		t.Fatalf("batches=%d, want 1", n)
	}
	if q := e.q1(`SELECT qty_on_hand FROM stock_batches WHERE product_id=$1`, p.id); q != 18 {
		t.Fatalf("merged qty %d", q)
	}
	// (12*16667 + 6*20000)/18 = 320004/18 = 17778 (làm tròn)
	if c := e.q1(`SELECT unit_cost FROM stock_batches WHERE product_id=$1`, p.id); c != 17778 {
		t.Fatalf("avg cost %d", c)
	}
	if q := e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p.id); q != 18 {
		t.Fatalf("product_stock %d", q)
	}
	// HSD khác -> lô khác
	e.receiptAndComplete(fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"unit_cost":20000,"batch_code":"B1","expiry_date":%q}]}`, p.baseUnit, ds(today().AddDate(2, 0, 0))))
	if n := e.q1(`SELECT count(*) FROM stock_batches WHERE product_id=$1`, p.id); n != 2 {
		t.Fatalf("batches=%d, want 2", n)
	}
	e.invariants()
}

func TestAC3_CompleteIdempotentAndCancelled(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("SKU3", true, 0)
	exp := ds(today().AddDate(1, 0, 0))
	r1 := e.receiptAndComplete(fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"unit_cost":60000,"batch_code":"X","expiry_date":%q}]}`, p.boxUnit, exp))
	id := num(r1, "id")
	for i := 0; i < 2; i++ {
		code, r2 := e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/inventory/receipts/%d/complete", id), "")
		if code != 200 || num(r2, "id") != id || r2["status"] != "COMPLETED" {
			t.Fatalf("replay: %d %v", code, r2)
		}
	}
	if q := e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p.id); q != 6 {
		t.Fatalf("stock re-added: %d", q)
	}
	if n := e.q1(`SELECT count(*) FROM stock_movements`); n != 1 {
		t.Fatalf("movements=%d", n)
	}

	// CANCELLED -> 409
	_, d := e.receipt(auth.RoleStaff, fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"unit_cost":60000,"batch_code":"Y","expiry_date":%q}]}`, p.boxUnit, exp))
	if _, err := e.app.Pool.Exec(context.Background(), `UPDATE goods_receipts SET status='CANCELLED' WHERE id=$1`, num(d, "id")); err != nil {
		t.Fatal(err)
	}
	code, _ := e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/inventory/receipts/%d/complete", num(d, "id")), "")
	if code != 409 {
		t.Fatalf("cancelled complete: %d", code)
	}
	if code, _ := e.call(auth.RoleStaff, http.MethodPost, "/inventory/receipts/999999/complete", ""); code != 404 {
		t.Fatalf("missing receipt: %d", code)
	}
	e.invariants()
}

func TestAC4_ExpiryRules(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("SKU4", true, 0)
	np := e.seedProduct("SKU4N", false, 0)
	past := ds(today().AddDate(0, 0, -1))

	body := func(unit int64, extra string) string {
		return fmt.Sprintf(`{%s"items":[{"unit_id":%d,"qty":1,"unit_cost":1000,"batch_code":"L"%s}]}`, "", unit, extra)
	}
	if code, _ := e.receipt(auth.RoleStaff, body(p.baseUnit, "")); code != 422 {
		t.Fatalf("missing expiry: %d", code)
	}
	if code, _ := e.receipt(auth.RoleStaff, body(p.baseUnit, `,"expiry_date":"`+past+`"`)); code != 422 {
		t.Fatalf("past expiry: %d", code)
	}
	if code, _ := e.receipt(auth.RoleStaff, body(p.baseUnit, `,"expiry_date":"2027-13-40"`)); code != 422 {
		t.Fatalf("bad date: %d", code)
	}
	// hôm nay vẫn hợp lệ
	if code, _ := e.receipt(auth.RoleStaff, body(p.baseUnit, `,"expiry_date":"`+ds(today())+`"`)); code != 201 {
		t.Fatalf("today expiry: %d", code)
	}
	pastBody := fmt.Sprintf(`{"allow_past_expiry":true,"items":[{"unit_id":%d,"qty":3,"unit_cost":1000,"batch_code":"OLD","expiry_date":%q}]}`, p.baseUnit, past)
	if code, _ := e.receipt(auth.RoleStaff, pastBody); code != 403 {
		t.Fatalf("warehouse with flag: %d", code)
	}
	if code, _ := e.receipt(auth.RoleStaff, pastBody); code != 403 {
		t.Fatalf("cashier: %d", code)
	}
	code, r := e.receipt(auth.RoleOwner, pastBody)
	if code != 201 {
		t.Fatalf("manager with flag: %d %v", code, r)
	}
	id := num(r, "id")
	// complete không kèm cờ -> 422; kèm cờ (OWNER) -> OK
	if code, _ := e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/inventory/receipts/%d/complete", id), ""); code != 422 {
		t.Fatalf("complete past without flag: %d", code)
	}
	if code, r := e.call(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/inventory/receipts/%d/complete", id), `{"allow_past_expiry":true}`); code != 200 {
		t.Fatalf("complete past with flag: %d %v", code, r)
	}
	if q := e.q1(`SELECT qty_on_hand FROM stock_batches WHERE product_id=$1 AND batch_code='OLD'`, p.id); q != 3 {
		t.Fatalf("qty %d", q)
	}
	// không theo dõi HSD: không cần HSD; HSD gửi lên bị bỏ (NULL)
	r2 := e.receiptAndComplete(fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":2,"unit_cost":1000,"expiry_date":"2030-01-01"}]}`, np.baseUnit))
	bid := num(r2["items"].([]any)[0].(map[string]any), "batch_id")
	if n := e.q1(`SELECT count(*) FROM stock_batches WHERE id=$1 AND expiry_date IS NULL AND batch_code='NOLOT'`, bid); n != 1 {
		t.Fatal("non-tracked product must have NULL expiry and NOLOT")
	}
	// 2 lần nhập NOLOT không HSD gộp 1 lô (NULLS NOT DISTINCT)
	e.receiptAndComplete(fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":2,"unit_cost":1000}]}`, np.baseUnit))
	if n := e.q1(`SELECT count(*) FROM stock_batches WHERE product_id=$1`, np.id); n != 1 {
		t.Fatalf("NOLOT batches=%d", n)
	}
	e.invariants()
}

func TestReceiptValidationAndAuthz(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("SKUV", true, 0)
	exp := ds(today().AddDate(1, 0, 0))
	it := func(s string) string {
		return fmt.Sprintf(`{"items":[{"unit_id":%d,"batch_code":"A","expiry_date":%q,%s}]}`, p.baseUnit, exp, s)
	}
	cases := map[string]string{
		"qty0":        it(`"qty":0,"unit_cost":1`),
		"neg cost":    it(`"qty":1,"unit_cost":-1`),
		"empty items": `{"items":[]}`,
		"bad unit":    `{"items":[{"unit_id":999999,"qty":1,"unit_cost":1}]}`,
		"overpaid":    fmt.Sprintf(`{"paid_amount":5,"items":[{"unit_id":%d,"qty":1,"unit_cost":1,"batch_code":"A","expiry_date":%q}]}`, p.baseUnit, exp),
		"bad supp":    fmt.Sprintf(`{"supplier_id":777,"items":[{"unit_id":%d,"qty":1,"unit_cost":1,"batch_code":"A","expiry_date":%q}]}`, p.baseUnit, exp),
		"unknown fld": `{"foo":1,"items":[]}`,
	}
	for name, b := range cases {
		if code, _ := e.receipt(auth.RoleStaff, b); code != 422 {
			t.Errorf("%s: want 422 got %d", name, code)
		}
	}
	ok := it(`"qty":1,"unit_cost":5`)
	if code, _ := e.receipt("", ok); code != 401 {
		t.Errorf("anon: %d", code)
	}
	if code, _ := e.receipt(auth.RoleStaff, ok); code != 201 {
		t.Errorf("staff create receipt: %d", code)
	}
}

func TestAC5_Alerts(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	td := today()
	p := e.seedProduct("SKUA", true, 5)
	mk := func(code string, offset int, qty int) {
		if _, err := e.app.Pool.Exec(ctx,
			`INSERT INTO stock_batches (product_id,batch_code,expiry_date,qty_on_hand,qty_received) VALUES ($1,$2,$3,$4,$4)`,
			p.id, code, td.AddDate(0, 0, offset), qty); err != nil {
			t.Fatal(err)
		}
	}
	mk("m1", -1, 1)  // EXPIRED
	mk("d0", 0, 1)   // LT_90, days_left 0
	mk("d89", 89, 1) // LT_90
	mk("d90", 90, 1) // LT_180
	mk("d179", 179, 1)
	mk("d180", 180, 1) // ngoài
	mk("empty", 10, 0) // hết hàng, bỏ qua
	want := map[string]string{"m1": "EXPIRED", "d0": "LT_90", "d89": "LT_90", "d90": "LT_180", "d179": "LT_180"}

	code, r := e.call(auth.RoleStaff, http.MethodGet, "/inventory/alerts", "")
	if code != 200 {
		t.Fatalf("%d %v", code, r)
	}
	got := map[string]string{}
	for _, x := range r["near_expiry"].([]any) {
		m := x.(map[string]any)
		got[m["batch_code"].(string)] = m["bucket"].(string)
		if _, has := m["unit_cost"]; has {
			t.Error("unit_cost leaked to STAFF in alerts")
		}
		if m["batch_code"] == "d89" && num(m, "days_left") != 89 {
			t.Errorf("days_left %v", m["days_left"])
		}
	}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: bucket %q want %q", k, got[k], v)
		}
	}

	// low stock: available = on_hand - reserved <= min_stock
	low := func(id int64) (bool, int64) {
		_, r := e.call(auth.RoleStaff, http.MethodGet, "/inventory/alerts", "")
		for _, x := range r["low_stock"].([]any) {
			m := x.(map[string]any)
			if num(m, "product_id") == id {
				return true, num(m, "available_base_qty")
			}
		}
		return false, 0
	}
	set := func(on, res int) {
		if _, err := e.app.Pool.Exec(ctx,
			`INSERT INTO product_stock (product_id,qty_on_hand,qty_reserved) VALUES ($1,$2,$3)
			 ON CONFLICT (product_id,warehouse_id) DO UPDATE SET qty_on_hand=$2, qty_reserved=$3`, p.id, on, res); err != nil {
			t.Fatal(err)
		}
	}
	set(10, 4) // available 6 > 5
	if in, _ := low(p.id); in {
		t.Error("available 6 > min 5 must not alert")
	}
	set(10, 5) // available 5 <= 5
	if in, av := low(p.id); !in || av != 5 {
		t.Errorf("available 5 must alert, in=%v av=%d", in, av)
	}
	set(3, 0)
	if in, av := low(p.id); !in || av != 3 {
		t.Errorf("in=%v av=%d", in, av)
	}
}

func TestAC8_UnitCostVisibility(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("SKU8", true, 0)
	exp := ds(today().AddDate(1, 0, 0))
	e.receiptAndComplete(fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"unit_cost":9000,"batch_code":"C","expiry_date":%q}]}`, p.baseUnit, exp))
	for role, want := range map[auth.Role]bool{auth.RoleOwner: true, auth.RoleStaff: false} {
		code, r := e.call(role, http.MethodGet, fmt.Sprintf("/inventory/batches?product_id=%d", p.id), "")
		if code != 200 {
			t.Fatalf("%s: %d", role, code)
		}
		items := r["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("%s: %v", role, r)
		}
		m := items[0].(map[string]any)
		_, has := m["unit_cost"]
		if has != want {
			t.Errorf("%s: unit_cost present=%v want %v", role, has, want)
		}
		if want && num(m, "unit_cost") != 9000 {
			t.Errorf("unit_cost %v", m["unit_cost"])
		}
		if m["product_name"] != "SP SKU8" || m["expiry_date"] != exp {
			t.Errorf("batch %v", m)
		}
	}
	// filter expiry_before
	_, r := e.call(auth.RoleOwner, http.MethodGet, "/inventory/batches?expiry_before="+ds(today()), "")
	if len(r["items"].([]any)) != 0 {
		t.Error("expiry_before filter")
	}
	if code, _ := e.call(auth.RoleOwner, http.MethodGet, "/inventory/batches?expiry_before=zz", ""); code != 422 {
		t.Errorf("bad filter: %d", code)
	}
	if code, _ := e.call("", http.MethodGet, "/inventory/batches", ""); code != 401 {
		t.Errorf("anon: %d", code)
	}
}

func TestAC6_Adjustments(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("SKU6", true, 0)
	exp := ds(today().AddDate(1, 0, 0))
	r := e.receiptAndComplete(fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":2,"unit_cost":60000,"batch_code":"B1","expiry_date":%q}]}`, p.boxUnit, exp))
	bid := num(r["items"].([]any)[0].(map[string]any), "batch_id")

	// reason bắt buộc, kind hợp lệ
	bad := fmt.Sprintf(`{"kind":"STOCKTAKE","reason":"  ","items":[{"batch_id":%d,"actual_qty":1}]}`, bid)
	if code, _ := e.call(auth.RoleStaff, http.MethodPost, "/inventory/adjustments", bad); code != 422 {
		t.Fatalf("empty reason: %d", code)
	}
	if code, _ := e.call(auth.RoleStaff, http.MethodPost, "/inventory/adjustments",
		fmt.Sprintf(`{"kind":"NOPE","reason":"x","items":[{"batch_id":%d,"actual_qty":1}]}`, bid)); code != 422 {
		t.Fatalf("bad kind: %d", code)
	}

	// Tạo (STAFF) — chưa đổi tồn
	newExp := ds(today().AddDate(0, 6, 0))
	body := fmt.Sprintf(`{"kind":"STOCKTAKE","reason":"Kiểm kê tháng 12","items":[
		{"batch_id":%d,"actual_qty":10},
		{"product_id":%d,"batch_code":"NEW1","expiry_date":%q,"actual_qty":4,"unit_cost":18000}]}`, bid, p.id, newExp)
	code, a := e.call(auth.RoleStaff, http.MethodPost, "/inventory/adjustments", body)
	if code != 201 || a["status"] != "DRAFT" {
		t.Fatalf("create adj: %d %v", code, a)
	}
	if q := e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, bid); q != 12 {
		t.Fatalf("draft changed stock: %d", q)
	}
	path := fmt.Sprintf("/inventory/adjustments/%d/complete", num(a, "id"))
	if code, _ := e.call(auth.RoleStaff, http.MethodPost, path, ""); code != 403 {
		t.Fatalf("warehouse complete: %d", code)
	}
	if code, _ := e.call(auth.RoleStaff, http.MethodPost, path, ""); code != 403 {
		t.Fatalf("cashier complete: %d", code)
	}
	code, a = e.call(auth.RoleOwner, http.MethodPost, path, "")
	if code != 200 || a["status"] != "COMPLETED" || num(a, "approved_by") != e.uid[auth.RoleOwner] {
		t.Fatalf("complete: %d %v", code, a)
	}
	if q := e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, bid); q != 10 {
		t.Fatalf("qty %d want 10", q)
	}
	if d := e.q1(`SELECT qty_delta FROM stock_movements WHERE batch_id=$1 AND type='ADJUST'`, bid); d != -2 {
		t.Fatalf("delta %d", d)
	}
	if q := e.q1(`SELECT qty_on_hand FROM stock_batches WHERE product_id=$1 AND batch_code='NEW1'`, p.id); q != 4 {
		t.Fatalf("new batch qty %d", q)
	}
	if c := e.q1(`SELECT unit_cost FROM stock_batches WHERE product_id=$1 AND batch_code='NEW1'`, p.id); c != 18000 {
		t.Fatalf("new batch cost %d", c)
	}
	if q := e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p.id); q != 14 {
		t.Fatalf("product_stock %d want 14", q)
	}
	items := a["items"].([]any)
	if num(items[0].(map[string]any), "system_qty") != 12 {
		t.Fatalf("system_qty %v", items[0])
	}
	// complete lần 2: không đổi gì
	code, _ = e.call(auth.RoleOwner, http.MethodPost, path, "")
	if code != 200 || e.q1(`SELECT count(*) FROM stock_movements WHERE type='ADJUST'`) != 2 {
		t.Fatalf("replay adj: %d", code)
	}
	// điều chỉnh tăng + về 0 qua lô cũ theo khóa tự nhiên
	_, a = e.call(auth.RoleOwner, http.MethodPost, "/inventory/adjustments",
		fmt.Sprintf(`{"kind":"DAMAGE","reason":"Hỏng","items":[{"product_id":%d,"batch_code":"NEW1","expiry_date":%q,"actual_qty":0},{"batch_id":%d,"actual_qty":15}]}`, p.id, newExp, bid))
	if code, _ = e.call(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/inventory/adjustments/%d/complete", num(a, "id")), ""); code != 200 {
		t.Fatalf("second adj: %d", code)
	}
	if q := e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, bid); q != 15 {
		t.Fatalf("qty %d", q)
	}
	if q := e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p.id); q != 15 {
		t.Fatalf("product_stock %d want 15", q)
	}
	// validate: lô không tồn tại, lô mới với actual 0, thiếu HSD
	for name, b := range map[string]string{
		"no batch": `{"kind":"OTHER","reason":"x","items":[{"batch_id":424242,"actual_qty":1}]}`,
		"new zero": fmt.Sprintf(`{"kind":"OTHER","reason":"x","items":[{"product_id":%d,"batch_code":"Z","expiry_date":%q,"actual_qty":0}]}`, p.id, exp),
		"no exp":   fmt.Sprintf(`{"kind":"OTHER","reason":"x","items":[{"product_id":%d,"batch_code":"Z","actual_qty":1}]}`, p.id),
		"neg":      fmt.Sprintf(`{"kind":"OTHER","reason":"x","items":[{"batch_id":%d,"actual_qty":-1}]}`, bid),
		"mismatch": fmt.Sprintf(`{"kind":"OTHER","reason":"x","items":[{"batch_id":%d,"product_id":99999,"actual_qty":1}]}`, bid),
	} {
		if code, _ := e.call(auth.RoleOwner, http.MethodPost, "/inventory/adjustments", b); code != 422 {
			t.Errorf("%s: %d", name, code)
		}
	}
	e.invariants()
}

func TestAC7_ConcurrentReceiptsSameBatch(t *testing.T) {
	e := newEnv(t)
	a := e.seedProduct("SKUC1", true, 0)
	b := e.seedProduct("SKUC2", true, 0)
	exp := ds(today().AddDate(1, 0, 0))
	const n = 20
	var wg sync.WaitGroup
	errs := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			// đảo thứ tự sản phẩm giữa các phiếu để thử deadlock
			first, second := a, b
			if i%2 == 1 {
				first, second = b, a
			}
			body := fmt.Sprintf(`{"items":[
				{"unit_id":%d,"qty":1,"unit_cost":60000,"batch_code":"S","expiry_date":%q},
				{"unit_id":%d,"qty":1,"unit_cost":30000,"batch_code":"S","expiry_date":%q}]}`,
				first.boxUnit, exp, second.baseUnit, exp)
			code, r := e.receipt(auth.RoleStaff, body)
			if code != 201 {
				errs <- fmt.Sprintf("create %d %v", code, r)
				return
			}
			code, r = e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/inventory/receipts/%d/complete", num(r, "id")), "")
			if code != 200 {
				errs <- fmt.Sprintf("complete %d %v", code, r)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for m := range errs {
		t.Error(m)
	}
	// a: 10 phiếu * 6 (thùng) + 10 phiếu * 1 (lon) = 70 ; b tương tự
	for _, p := range []product{a, b} {
		if q := e.q1(`SELECT qty_on_hand FROM stock_batches WHERE product_id=$1 AND batch_code='S'`, p.id); q != 70 {
			t.Errorf("product %d qty %d want 70", p.id, q)
		}
		if c := e.q1(`SELECT count(*) FROM stock_batches WHERE product_id=$1`, p.id); c != 1 {
			t.Errorf("duplicate batches: %d", c)
		}
	}
	e.invariants()
}

func TestAC7_ConcurrentCompleteSameReceipt(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("SKUR", true, 0)
	exp := ds(today().AddDate(1, 0, 0))
	_, r := e.receipt(auth.RoleStaff, fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"unit_cost":6000,"batch_code":"Q","expiry_date":%q}]}`, p.boxUnit, exp))
	path := fmt.Sprintf("/inventory/receipts/%d/complete", num(r, "id"))
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if code, _ := e.call(auth.RoleStaff, http.MethodPost, path, ""); code != 200 {
				t.Errorf("complete: %d", code)
			}
		}()
	}
	wg.Wait()
	if q := e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p.id); q != 6 {
		t.Fatalf("stock %d want 6 (counted once)", q)
	}
	e.invariants()
}

func TestGetReceiptDetail(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("SKUG", true, 0)
	exp := ds(today().AddDate(1, 0, 0))
	code, r := e.receipt(auth.RoleStaff, fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":2,"unit_cost":100000,"batch_code":"BG","expiry_date":%q}]}`, p.boxUnit, exp))
	if code != 201 {
		t.Fatalf("create %d %v", code, r)
	}
	path := fmt.Sprintf("/inventory/receipts/%d", num(r, "id"))
	code, g := e.call(auth.RoleStaff, http.MethodGet, path, "")
	if code != 200 || g["status"] != "DRAFT" || num(g, "total_amount") != 200000 {
		t.Fatalf("get draft %d %v", code, g)
	}
	it := g["items"].([]any)[0].(map[string]any)
	if it["batch_code"] != "BG" || it["expiry_date"] != exp || it["unit_name"] == "" || it["product_name"] == "" || it["batch_id"] != nil {
		t.Fatalf("item %v", it)
	}
	if code, _ = e.call(auth.RoleStaff, http.MethodGet, "/inventory/receipts/999999", ""); code != 404 {
		t.Fatalf("missing want 404 got %d", code)
	}
	if code, _ = e.call("", http.MethodGet, path, ""); code != 401 {
		t.Fatalf("anon want 401 got %d", code)
	}
}
