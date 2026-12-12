package store_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
	"github.com/symaishop/symaishop/internal/store"
	"github.com/symaishop/symaishop/migrations"
)

type env struct {
	t   *testing.T
	app *testutil.App
	svc *store.Service
	r   chi.Router
	seq int
}

func newEnv(t *testing.T, mod ...func(*store.Config)) *env {
	t.Helper()
	app := testutil.NewApp(t)
	cfg := store.Config{PublicBaseURL: "https://img.test"}
	for _, m := range mod {
		m(&cfg)
	}
	svc := store.NewService(app.Pool, slog.New(slog.NewTextHandler(io.Discard, nil)), cfg)
	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	store.Mount(r, svc, app.Idem)
	return &env{t: t, app: app, svc: svc, r: r}
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) one(sql string, args ...any) int64 {
	e.t.Helper()
	var n int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

type prod struct {
	id, lon, thung int64
	slug           string
}

// seed tạo SP web 2 đơn vị (Lon 25.000 / Thùng 12 lon 280.000, web_price 270.000) + 1 lô qty còn hạn.
func (e *env) seed(slug string, qty int) prod {
	e.t.Helper()
	e.seq++
	p := prod{slug: slug}
	brand := e.one(`INSERT INTO brands (name, slug) VALUES ($1, $1) ON CONFLICT (name) DO UPDATE SET name = excluded.name RETURNING id`, "Hang"+slug[:1])
	p.id = e.one(`INSERT INTO products (sku, name, slug, base_unit_name, brand_id, size_label, age_ranges, images) VALUES ($4,$2,$1,'Lon',$3,'900g','{6_12M}', '[{"key":"p/1/a.webp","w":800}]') RETURNING id`, slug, "Sữa "+slug, brand, "SKU-"+slug)
	p.lon = e.one(`INSERT INTO product_units (product_id,name,factor,is_base,price,sort_order) VALUES ($1,'Lon',1,true,25000,0) RETURNING id`, p.id)
	p.thung = e.one(`INSERT INTO product_units (product_id,name,factor,price,web_price,compare_at_price,sort_order) VALUES ($1,'Thùng',12,280000,270000,300000,1) RETURNING id`, p.id)
	e.exec(`INSERT INTO barcodes (code, unit_id) VALUES ($1,$2)`, "89350"+fmt.Sprint(e.seq*1000+7), p.lon)
	e.exec(`INSERT INTO product_stock (product_id) VALUES ($1) ON CONFLICT DO NOTHING`, p.id)
	if qty > 0 {
		e.exec(`INSERT INTO stock_batches (product_id,batch_code,expiry_date,unit_cost,qty_received,qty_on_hand) VALUES ($1,'L1', current_date + 400, 20000, $2, $2)`, p.id, qty)
		e.exec(`UPDATE product_stock SET qty_on_hand = $2 WHERE product_id=$1`, p.id, qty)
	}
	return p
}

func (e *env) do(method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.r.ServeHTTP(rec, req)
	return rec
}

func (e *env) getJSON(path string) (int, map[string]any, http.Header) {
	e.t.Helper()
	rec := e.do("GET", path, "", nil)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m, rec.Header()
}

var phoneSeq int

func (e *env) order(body string, ip string) (int, map[string]any) {
	e.t.Helper()
	rec := e.do("POST", "/store/orders", body, map[string]string{"Idempotency-Key": uuid.NewString(), "X-Forwarded-For": ip, "Content-Type": "application/json"})
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func orderBody(phone string, items string) string {
	return fmt.Sprintf(`{"turnstile_token":"x","name":"Lan","phone":%q,"fulfillment":"DELIVERY","address":"12 Le Loi","payment_method":"COD","items":%s}`, phone, items)
}

func nextPhone() string {
	phoneSeq++
	return fmt.Sprintf("09123%05d", phoneSeq)
}

func TestCatalogAndProduct(t *testing.T) {
	e := newEnv(t)
	a := e.seed("alpha", 30)
	b := e.seed("beta", 0)
	h := e.seed("hidden", 5)
	e.exec(`UPDATE products SET is_web_visible=false WHERE id=$1`, h.id)

	code, m, hdr := e.getJSON("/store/catalog")
	if code != 200 {
		t.Fatalf("catalog %d %v", code, m)
	}
	if !strings.Contains(hdr.Get("Cache-Control"), "s-maxage=60") {
		t.Fatalf("cache header %q", hdr.Get("Cache-Control"))
	}
	items := m["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("want 2 items (hidden excluded) got %d", len(items))
	}
	raw, _ := json.Marshal(m)
	for _, bad := range []string{"qty_on_hand", "qty_reserved", "unit_cost", "batch"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("response leaks %q", bad)
		}
	}
	byslug := map[string]map[string]any{}
	for _, it := range items {
		x := it.(map[string]any)
		byslug[x["slug"].(string)] = x
	}
	if byslug["hidden"] != nil {
		t.Fatal("hidden product listed")
	}
	al := byslug["alpha"]
	units := al["units"].([]any)
	if units[0].(map[string]any)["in_stock"] != true || units[1].(map[string]any)["price"].(float64) != 270000 {
		t.Fatalf("alpha units %v", units)
	}
	if byslug["beta"]["units"].([]any)[0].(map[string]any)["in_stock"] != false {
		t.Fatal("beta must be out of stock")
	}
	if al["labels"] == nil || len(al["labels"].([]any)) != 0 || al["flash"] != nil {
		t.Fatalf("labels must be [] and flash null: %v %v", al["labels"], al["flash"])
	}
	if al["sku"] != "SKU-alpha" || al["gtin"] == nil || al["updated_at"] == nil || al["nearest_expiry_month"] == nil || al["image"] != "https://img.test/p/1/a.webp" {
		t.Fatalf("new fields: %v", al)
	}
	// lọc
	for path, want := range map[string]int{
		"/store/catalog?brand=Hanga":             1,
		"/store/catalog?brand=Hanga,Hangb":       2,
		"/store/catalog?brand=Nope":              0,
		"/store/catalog?q=sua+alpha":             1,
		"/store/catalog?q=zzz":                   0,
		"/store/catalog?age=6_12M":               2,
		"/store/catalog?age=0_6M":                0,
		"/store/catalog?size=900G":               2,
		"/store/catalog?price_min=26000":         0,
		"/store/catalog?price_max=25000":         2,
		"/store/catalog?sort=price_desc&limit=1": 1,
	} {
		_, mm, _ := e.getJSON(path)
		if mm["items"] == nil {
			t.Fatalf("%s: %v", path, mm)
		}
		if got := len(mm["items"].([]any)); got != want {
			t.Errorf("%s: got %d want %d", path, got, want)
		}
	}
	// phân trang theo cursor
	_, p1, _ := e.getJSON("/store/catalog?limit=1&sort=newest")
	if p1["next_cursor"] == nil || len(p1["items"].([]any)) != 1 {
		t.Fatalf("page1 %v", p1)
	}
	_, p2, _ := e.getJSON("/store/catalog?limit=1&sort=newest&cursor=" + p1["next_cursor"].(string))
	if p2["next_cursor"] != nil || p2["items"].([]any)[0].(map[string]any)["slug"] == p1["items"].([]any)[0].(map[string]any)["slug"] {
		t.Fatalf("page2 %v", p2)
	}
	if c, _, _ := e.getJSON("/store/catalog?sort=bad"); c != 422 {
		t.Fatalf("bad sort %d", c)
	}

	// chi tiết
	if c, pm, _ := e.getJSON("/store/products/" + a.slug); c != 200 || pm["name"] != "Sữa alpha" {
		t.Fatalf("product %d %v", c, pm)
	}
	for _, s := range []string{"hidden", "nope"} {
		if c, _, _ := e.getJSON("/store/products/" + s); c != 404 {
			t.Fatalf("%s want 404 got %d", s, c)
		}
	}
	_ = b
}

func TestLabelsWhenTableExists(t *testing.T) {
	e := newEnv(t)
	p := e.seed("lab", 10)
	e.exec(`DELETE FROM product_label_links; DELETE FROM product_labels`)
	e.exec(`INSERT INTO product_labels (code,name,icon_key,color_key,sort_order,is_active) VALUES ('lbl_b','Bbb','gift','amber',20,true),('lbl_a','Aaa','gift','mint',10,true),('lbl_off','Off','x','mint',5,false)`)
	e.exec(`INSERT INTO product_label_links SELECT $1, id FROM product_labels`, p.id)
	_, m, _ := e.getJSON("/store/availability?slugs=lab")
	ls := m["items"].([]any)[0].(map[string]any)["labels"].([]any)
	if len(ls) != 2 || ls[0].(map[string]any)["code"] != "lbl_a" || ls[1].(map[string]any)["code"] != "lbl_b" {
		t.Fatalf("labels order/active filter: %v", ls)
	}
}

func TestAvailability(t *testing.T) {
	e := newEnv(t)
	a := e.seed("alpha", 30)
	e.seed("beta", 0)
	c, m, hdr := e.getJSON("/store/availability?slugs=alpha,beta,unknown,alpha")
	if c != 200 {
		t.Fatalf("%d %v", c, m)
	}
	if hdr.Get("Cache-Control") != "public, s-maxage=60, stale-while-revalidate=300" {
		t.Fatalf("cache %q", hdr.Get("Cache-Control"))
	}
	items := m["items"].([]any)
	if len(items) != 2 || m["server_now"] == nil {
		t.Fatalf("items %v", m)
	}
	raw, _ := json.Marshal(m)
	for _, bad := range []string{"qty", "unit_cost", "batch_code"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("leak %q", bad)
		}
	}
	// 11 lon bị giữ chỗ -> còn 19: Thùng (12) vẫn bán, sau đó giữ thêm 10 -> còn 9: Thùng hết, Lon còn
	e.exec(`UPDATE product_stock SET qty_reserved = 11 WHERE product_id=$1`, a.id)
	u := func() []any {
		_, mm, _ := e.getJSON("/store/availability?slugs=alpha")
		return mm["items"].([]any)[0].(map[string]any)["units"].([]any)
	}
	if u()[1].(map[string]any)["in_stock"] != true {
		t.Fatal("thung should be in stock")
	}
	e.exec(`UPDATE product_stock SET qty_reserved = 21 WHERE product_id=$1`, a.id)
	if us := u(); us[1].(map[string]any)["in_stock"] != false || us[0].(map[string]any)["in_stock"] != true {
		t.Fatalf("units %v", us)
	}
	// lô hết hạn / bị khóa không tính
	e.exec(`UPDATE product_stock SET qty_reserved = 0 WHERE product_id=$1`, a.id)
	e.exec(`UPDATE stock_batches SET expiry_date = current_date - 1 WHERE product_id=$1`, a.id)
	if us := u(); us[0].(map[string]any)["in_stock"] != false {
		t.Fatal("expired batch must not count")
	}
	e.exec(`UPDATE stock_batches SET expiry_date = current_date + 100, is_blocked = true WHERE product_id=$1`, a.id)
	if us := u(); us[0].(map[string]any)["in_stock"] != false {
		t.Fatal("blocked batch must not count")
	}
	e.exec(`UPDATE stock_batches SET is_blocked = false WHERE product_id=$1`, a.id)

	// flash sale (BR-10): giá flash thắng KM thường và web_price; hết quota thì rơi về KM thường
	e.exec(`INSERT INTO promotions (id, slug, name, type, starts_at, ends_at, priority) VALUES (1,'f','F','FLASH_SALE', now()-interval '1 hour', now()+interval '1 hour', 1),
	        (2,'i','I','ITEM_PRICE', now()-interval '1 hour', now()+interval '1 hour', 9)`)
	e.exec(`INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, sold_qty) VALUES (1,$1,200000,5,4),(2,$1,250000,NULL,0)`, a.thung)
	_, mm, _ := e.getJSON("/store/availability?slugs=alpha")
	it := mm["items"].([]any)[0].(map[string]any)
	th := it["units"].([]any)[1].(map[string]any)
	if th["price"].(float64) != 200000 || th["compare_at_price"].(float64) != 270000 {
		t.Fatalf("flash price %v", th)
	}
	fl := it["flash"].(map[string]any)
	if fl["qty_limit"].(float64) != 5 || fl["sold_qty"].(float64) != 4 || fl["ends_at"] == nil || fl["server_now"] == nil {
		t.Fatalf("flash %v", fl)
	}
	e.exec(`UPDATE promotion_items SET sold_qty = 5 WHERE promotion_id = 1`)
	_, mm, _ = e.getJSON("/store/availability?slugs=alpha")
	it = mm["items"].([]any)[0].(map[string]any)
	if p := it["units"].([]any)[1].(map[string]any)["price"].(float64); p != 250000 || it["flash"] != nil {
		t.Fatalf("after quota price=%v flash=%v", p, it["flash"])
	}

	// validate
	var many []string
	for i := 0; i < 51; i++ {
		many = append(many, fmt.Sprintf("s%d", i))
	}
	if c, _, _ := e.getJSON("/store/availability?slugs=" + strings.Join(many, ",")); c != 422 {
		t.Fatalf("51 slugs want 422 got %d", c)
	}
	if c, _, _ := e.getJSON("/store/availability?slugs=" + strings.Join(many[:50], ",")); c != 200 {
		t.Fatalf("50 slugs want 200 got %d", c)
	}
	if c, _, _ := e.getJSON("/store/availability"); c != 422 {
		t.Fatalf("missing slugs want 422 got %d", c)
	}
}

func TestCreateOrder(t *testing.T) {
	e := newEnv(t)
	a := e.seed("alpha", 30)
	b := e.seed("beta", 3)
	e.exec(`INSERT INTO settings (key,value) VALUES ('bank.bin','"970436"'),('bank.account_no','"0123456789"'),('bank.account_name','"SY MAI"'),('shop_zalo_url','"https://zalo.me/1"'),('shop_messenger_url','"https://m.me/x"')`)
	ph := nextPhone()
	// 2 lon + 1 thùng(web_price 270000) = 50000 + 270000; client không quyết định giá
	code, m := e.order(orderBody(ph, fmt.Sprintf(`[{"unit_id":%d,"qty":2},{"unit_id":%d,"qty":1}]`, a.lon, a.thung)), "10.0.0.1")
	if code != 201 {
		t.Fatalf("create %d %v", code, m)
	}
	if m["total"].(float64) != 320000 || m["status"] != "NEW" || !strings.HasPrefix(m["code"].(string), "SM") {
		t.Fatalf("resp %v", m)
	}
	if _, ok := m["shipping_fee"]; ok || m["vietqr"] == nil || m["zalo_link"] != "https://zalo.me/1" ||
		m["messenger_link"] != "https://m.me/x?ref=order_"+m["code"].(string) {
		t.Fatalf("resp fields %v", m)
	}
	if qr := m["vietqr"].(map[string]any); qr["ref"] != m["code"] || qr["amount"].(float64) != 320000 {
		t.Fatalf("vietqr %v", qr)
	}
	oc := m["code"].(string)
	if n := e.one(`SELECT count(*) FROM orders WHERE code=$1 AND channel='WEB' AND status='NEW' AND shipping_fee=0 AND total=subtotal AND customer_phone=$2 AND payment_status='UNPAID'`, oc, "84"+ph[1:]); n != 1 {
		t.Fatal("order row")
	}
	// AC6: chỉ giữ chỗ, qty_on_hand không đổi
	if e.one(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, a.id) != 30 ||
		e.one(`SELECT sum(qty_on_hand) FROM stock_batches WHERE product_id=$1`, a.id) != 30 ||
		e.one(`SELECT qty_reserved FROM product_stock WHERE product_id=$1`, a.id) != 14 ||
		e.one(`SELECT sum(base_qty) FROM stock_reservations WHERE product_id=$1 AND released_at IS NULL AND expires_at > now()+interval '23 hours'`, a.id) != 14 {
		t.Fatal("reservation/stock invariants")
	}
	if e.one(`SELECT count(*) FROM stock_movements WHERE product_id=$1`, a.id) != 0 {
		t.Fatal("no stock movement expected")
	}
	// outbox
	if e.one(`SELECT count(*) FROM outbox_events WHERE event_type='order.created' AND status='PENDING' AND payload->>'code'=$1`, oc) != 3 {
		t.Fatal("outbox rows")
	}
	if e.one(`SELECT count(*) FROM outbox_events WHERE payload::text LIKE '%'||$1||'%'`, ph[1:]) != 0 {
		t.Fatal("outbox payload must not carry phone")
	}
	// khách gộp theo SĐT (+84 và 0 là một)
	code, _ = e.order(orderBody("+84"+ph[1:], fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon)), "10.0.0.2")
	if code != 201 || e.one(`SELECT count(*) FROM customers WHERE phone=$1`, "84"+ph[1:]) != 1 {
		t.Fatalf("customer merge %d", code)
	}
	// thiếu hàng: meta.lines đủ mọi dòng của SP thiếu
	code, m = e.order(orderBody(nextPhone(), fmt.Sprintf(`[{"unit_id":%d,"qty":1},{"unit_id":%d,"qty":4}]`, a.lon, b.lon)), "10.0.0.3")
	if code != 409 || m["code"] != "OUT_OF_STOCK" {
		t.Fatalf("oos %d %v", code, m)
	}
	lines := m["meta"].(map[string]any)["lines"].([]any)
	if len(lines) != 1 || lines[0].(map[string]any)["unit_id"].(float64) != float64(b.lon) || lines[0].(map[string]any)["available_qty"].(float64) != 3 ||
		lines[0].(map[string]any)["line_index"].(float64) != 1 {
		t.Fatalf("lines %v", lines)
	}
	if e.one(`SELECT qty_reserved FROM product_stock WHERE product_id=$1`, b.id) != 0 {
		t.Fatal("failed order must not reserve")
	}
	// phí ship: input lạ bị từ chối (BR-25) và CHECK DB
	body := strings.Replace(orderBody(nextPhone(), fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon)), `"name"`, `"shipping_fee":30000,"name"`, 1)
	if code, _ = e.order(body, "10.0.0.4"); code != 422 {
		t.Fatalf("shipping_fee input want 422 got %d", code)
	}
	if _, err := e.app.Pool.Exec(context.Background(), `UPDATE orders SET shipping_fee=1, total=total+1 WHERE code=$1`, oc); err == nil {
		t.Fatal("CHECK shipping_fee=0 missing")
	}
	// validate
	for name, bd := range map[string]string{
		"phone":   orderBody("12345", `[{"unit_id":1,"qty":1}]`),
		"items":   orderBody(nextPhone(), `[]`),
		"qty":     orderBody(nextPhone(), fmt.Sprintf(`[{"unit_id":%d,"qty":100}]`, a.lon)),
		"unit":    orderBody(nextPhone(), `[{"unit_id":999999,"qty":1}]`),
		"voucher": strings.Replace(orderBody(nextPhone(), fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon)), `"name"`, `"voucher_code":"X","name"`, 1),
		"address": strings.Replace(orderBody(nextPhone(), fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon)), `"address":"12 Le Loi"`, `"address":""`, 1),
		"payment": strings.Replace(orderBody(nextPhone(), fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon)), `"COD"`, `"DEBT"`, 1),
	} {
		if code, _ = e.order(bd, "10.0.1.1"); code != 422 {
			t.Errorf("%s: want 422 got %d", name, code)
		}
	}
	// Idempotency: cùng key -> cùng đơn; thiếu key -> 422
	key := uuid.NewString()
	bd := orderBody(nextPhone(), fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon))
	var codes []string
	for i := 0; i < 2; i++ {
		rec := e.do("POST", "/store/orders", bd, map[string]string{"Idempotency-Key": key, "X-Forwarded-For": "10.0.2.2"})
		var mm map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &mm)
		if rec.Code != 201 {
			t.Fatalf("idem %d %s", rec.Code, rec.Body)
		}
		codes = append(codes, mm["code"].(string))
	}
	if codes[0] != codes[1] {
		t.Fatalf("idempotency %v", codes)
	}
	if rec := e.do("POST", "/store/orders", bd, nil); rec.Code != 422 {
		t.Fatalf("missing key %d", rec.Code)
	}
}

func TestOrderRateLimits(t *testing.T) {
	e := newEnv(t)
	a := e.seed("alpha", 500)
	items := fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon)
	ph := nextPhone()
	for i := 0; i < 5; i++ {
		if c, m := e.order(orderBody(ph, items), fmt.Sprintf("10.1.0.%d", i)); c != 201 {
			t.Fatalf("order %d: %d %v", i, c, m)
		}
	}
	if c, m := e.order(orderBody(ph, items), "10.1.0.99"); c != 429 {
		t.Fatalf("6th order same phone want 429 got %d %v", c, m)
	}
	for i := 0; i < 20; i++ {
		if c, m := e.order(orderBody(nextPhone(), items), "10.2.0.1"); c != 201 {
			t.Fatalf("ip order %d: %d %v", i, c, m)
		}
	}
	if c, _ := e.order(orderBody(nextPhone(), items), "10.2.0.1"); c != 429 {
		t.Fatalf("21st order same ip want 429 got %d", c)
	}
}

func TestTurnstile(t *testing.T) {
	ok := true
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("secret") != "sek" {
			t.Errorf("secret not forwarded")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": ok && r.Form.Get("response") == "good"})
	}))
	defer ts.Close()
	e := newEnv(t, func(c *store.Config) { c.TurnstileSecret, c.TurnstileURL = "sek", ts.URL })
	a := e.seed("alpha", 5)
	bd := func(tok string) string {
		return strings.Replace(orderBody(nextPhone(), fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon)), `"x"`, fmt.Sprintf("%q", tok), 1)
	}
	if c, m := e.order(bd("bad"), "10.3.0.1"); c != 422 || m["code"] != "CAPTCHA_FAILED" {
		t.Fatalf("bad token %d %v", c, m)
	}
	if c, _ := e.order(bd("good"), "10.3.0.1"); c != 201 {
		t.Fatalf("good token %d", c)
	}
	// production không secret -> từ chối
	e2 := newEnv(t, func(c *store.Config) { c.Production = true })
	a2 := e2.seed("alpha", 5)
	if c, _ := e2.order(orderBody(nextPhone(), fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a2.lon)), "10.3.0.2"); c != 503 {
		t.Fatalf("prod no secret want 503 got %d", c)
	}
}

func TestFlashOrderQuota(t *testing.T) {
	e := newEnv(t)
	a := e.seed("alpha", 100)
	e.exec(`INSERT INTO promotions (id, slug, name, type, starts_at, ends_at) VALUES (1,'f','F','FLASH_SALE', now()-interval '1 hour', now()+interval '1 hour')`)
	e.exec(`INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit) VALUES (1,$1,200000,2)`, a.thung)
	it := fmt.Sprintf(`[{"unit_id":%d,"qty":2}]`, a.thung)
	c, m := e.order(orderBody(nextPhone(), it), "10.4.0.1")
	if c != 201 || m["total"].(float64) != 400000 {
		t.Fatalf("flash order %d %v", c, m)
	}
	// hết quota -> giá web_price 270000
	c, m = e.order(orderBody(nextPhone(), it), "10.4.0.2")
	if c != 201 || m["total"].(float64) != 540000 {
		t.Fatalf("after quota %d %v", c, m)
	}
	if e.one(`SELECT sold_qty FROM promotion_items WHERE promotion_id=1`) != 2 {
		t.Fatal("sold_qty")
	}
	if e.one(`SELECT count(*) FROM order_items WHERE promotion_id=1`) != 1 {
		t.Fatal("promotion_id snapshot")
	}
}

func TestConcurrentOrdersNoOversell(t *testing.T) {
	e := newEnv(t)
	a := e.seed("alpha", 10)
	var wg sync.WaitGroup
	res := make([]int, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res[i], _ = e.order(orderBody(nextPhone2(i), fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon)), fmt.Sprintf("10.9.%d.1", i))
		}(i)
	}
	wg.Wait()
	ok, oos := 0, 0
	for _, c := range res {
		switch c {
		case 201:
			ok++
		case 409:
			oos++
		default:
			t.Errorf("unexpected status %d", c)
		}
	}
	if ok != 10 || oos != 10 {
		t.Fatalf("ok=%d oos=%d", ok, oos)
	}
	if e.one(`SELECT qty_reserved FROM product_stock WHERE product_id=$1`, a.id) != 10 || e.one(`SELECT count(*) FROM stock_reservations WHERE product_id=$1`, a.id) != 10 ||
		e.one(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, a.id) != 10 {
		t.Fatal("reservation totals")
	}
}

func nextPhone2(i int) string { return fmt.Sprintf("09876%05d", i) }

func TestLookup(t *testing.T) {
	e := newEnv(t)
	a := e.seed("alpha", 10)
	ph := nextPhone()
	_, m := e.order(orderBody(ph, fmt.Sprintf(`[{"unit_id":%d,"qty":2}]`, a.lon)), "10.5.0.1")
	oc := m["code"].(string)
	last4 := ph[len(ph)-4:]
	c, lm, _ := e.getJSON(fmt.Sprintf("/store/orders/lookup?code=%s&phone_last4=%s", oc, last4))
	if c != 200 || lm["status"] != "NEW" || lm["total"].(float64) != 50000 || len(lm["items"].([]any)) != 1 {
		t.Fatalf("lookup %d %v", c, lm)
	}
	raw, _ := json.Marshal(lm)
	for _, bad := range []string{"Le Loi", "address", "phone", "Lan"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("lookup leaks %q", bad)
		}
	}
	if c, _, _ := e.getJSON(fmt.Sprintf("/store/orders/lookup?code=%s&phone_last4=12", oc)); c != 422 {
		t.Fatalf("bad last4 %d", c)
	}
	// sai nhiều lần -> 429, kể cả khi đúng
	for i := 0; i < 5; i++ {
		if c, _, _ := e.getJSON(fmt.Sprintf("/store/orders/lookup?code=%s&phone_last4=000%d", oc, i)); c != 404 {
			t.Fatalf("wrong last4 want 404 got %d", c)
		}
	}
	if c, _, _ := e.getJSON(fmt.Sprintf("/store/orders/lookup?code=%s&phone_last4=%s", oc, last4)); c != 429 {
		t.Fatalf("want 429 after repeated failures got %d", c)
	}
}

func TestEvents(t *testing.T) {
	e := newEnv(t, func(c *store.Config) { c.AllowedOrigins = []string{"https://shop.test"}; c.EventsLimitPerIP = 5 })
	post := func(ct, body, origin, ip string) int {
		h := map[string]string{"Content-Type": ct, "X-Forwarded-For": ip}
		if origin != "" {
			h["Origin"] = origin
		}
		return e.do("POST", "/store/events", body, h).Code
	}
	good := `{"events":[{"name":"view_item","ts":"` + time.Now().Format(time.RFC3339) + `","session_id":"s1","slug":"alpha","utm":{"utm_source":"fb","phone":"0912345678"}},
	 {"name":"hacker","session_id":"s1"},{"name":"purchase","session_id":"s2","order_code":"SM2612060001","value":320000}]}`
	// cờ tắt (mặc định) -> 204 và bỏ qua
	if c := post("application/json", good, "https://shop.test", "1.1.1.1"); c != 204 {
		t.Fatalf("flag off %d", c)
	}
	e.svc.Flush()
	if e.one(`SELECT count(*) FROM store_events`) != 0 {
		t.Fatal("flag off must drop events")
	}
	e.exec(`INSERT INTO settings (key,value) VALUES ('feature_flags','{"store_events":true}') ON CONFLICT (key) DO UPDATE SET value=excluded.value`)
	e.svc.ResetFlagCache()
	if c := post("text/plain;charset=UTF-8", good, "https://shop.test", "1.1.1.1"); c != 204 {
		t.Fatalf("text/plain %d", c)
	}
	e.svc.Flush()
	if n := e.one(`SELECT count(*) FROM store_events`); n != 2 {
		t.Fatalf("want 2 stored (unknown name dropped) got %d", n)
	}
	if e.one(`SELECT count(*) FROM store_events WHERE utm::text LIKE '%0912345678%' OR utm ? 'phone'`) != 0 {
		t.Fatal("non-whitelisted utm key stored")
	}
	if e.one(`SELECT count(*) FROM store_events WHERE name='purchase' AND order_code='SM2612060001' AND value=320000`) != 1 {
		t.Fatal("purchase row")
	}
	// Origin lạ -> 403
	if c := post("application/json", good, "https://evil.test", "1.1.1.2"); c != 403 {
		t.Fatalf("origin %d", c)
	}
	// > 8 KB -> 413
	if c := post("application/json", `{"events":[],"pad":"`+strings.Repeat("a", 9000)+`"}`, "https://shop.test", "1.1.1.3"); c != 413 {
		t.Fatalf("big body %d", c)
	}
	// JSON hỏng -> vẫn 204
	if c := post("text/plain", `{oops`, "https://shop.test", "1.1.1.4"); c != 204 {
		t.Fatalf("bad json %d", c)
	}
	// > 20 sự kiện: chỉ lấy 20
	var evs []string
	for i := 0; i < 25; i++ {
		evs = append(evs, `{"name":"add_to_cart","session_id":"bulk"}`)
	}
	_ = post("application/json", `{"events":[`+strings.Join(evs, ",")+`]}`, "", "1.1.1.5")
	e.svc.Flush()
	if n := e.one(`SELECT count(*) FROM store_events WHERE session_id='bulk'`); n != 20 {
		t.Fatalf("batch cap want 20 got %d", n)
	}
	// rate limit 5/phút/IP (cấu hình thấp trong test)
	for i := 0; i < 5; i++ {
		if c := post("application/json", `{"events":[]}`, "", "2.2.2.2"); c != 204 {
			t.Fatalf("req %d: %d", i, c)
		}
	}
	if c := post("application/json", `{"events":[]}`, "", "2.2.2.2"); c != 429 {
		t.Fatalf("rate limit %d", c)
	}
	// CORS preflight
	rec := e.do("OPTIONS", "/store/events", "", map[string]string{"Origin": "https://shop.test", "Access-Control-Request-Method": "POST"})
	if rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") != "https://shop.test" {
		t.Fatalf("preflight %d %v", rec.Code, rec.Header())
	}
	// không có cột PII
	rows, err := e.app.Pool.Query(context.Background(), `SELECT column_name FROM information_schema.columns WHERE table_name='store_events'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var c string
		_ = rows.Scan(&c)
		for _, bad := range []string{"ip", "user_agent", "phone", "name_", "customer", "address"} {
			if c == bad {
				t.Errorf("PII column %s", c)
			}
		}
	}
}

func TestPurgeEvents(t *testing.T) {
	e := newEnv(t)
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	e.exec(`INSERT INTO store_events (name, session_id, occurred_at) VALUES ('view_item','a',$1),('view_item','b',$2),('view_item','c',$3)`,
		now.AddDate(0, 0, -91), now.AddDate(0, 0, -89), now)
	n, err := store.PurgeEvents(context.Background(), e.app.Pool, now)
	if err != nil || n != 1 {
		t.Fatalf("purge n=%d err=%v", n, err)
	}
	if e.one(`SELECT count(*) FROM store_events`) != 2 {
		t.Fatal("remaining")
	}
}

func TestMigrationsIdempotent(t *testing.T) {
	e := newEnv(t)
	for _, f := range []string{"0183_no_shipping_fee.sql", "0185_store_events.sql"} {
		b, err := migrations.FS.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		up := strings.Split(string(b), "-- +goose Down")[0]
		up = strings.NewReplacer("-- +goose Up", "", "-- +goose StatementBegin", "", "-- +goose StatementEnd", "").Replace(up)
		for i := 0; i < 2; i++ {
			if _, err := e.app.Pool.Exec(context.Background(), up); err != nil {
				t.Fatalf("%s run %d: %v", f, i, err)
			}
		}
	}
}

func TestFullAppMount(t *testing.T) {
	app := testutil.NewApp(t)
	for _, p := range []string{"/v1/store/catalog", "/v1/store/availability?slugs=a", "/v1/store/products/none", "/v1/store/orders/lookup?code=A&phone_last4=1234"} {
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if rec.Code == 0 || rec.Code == 405 {
			t.Fatalf("%s mounted? %d", p, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	app.Router.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/store/catalog", nil))
	if rec.Code != 200 {
		t.Fatalf("catalog via full app %d %s", rec.Code, rec.Body)
	}
}

func TestStoreFunnelReport(t *testing.T) {
	app := testutil.NewApp(t)
	ctx := context.Background()
	tok := map[string]string{}
	for _, role := range []string{"OWNER", "STAFF"} {
		var id int64
		if err := app.Pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role) VALUES ($1::citext,$1::text,'x',$2::user_role) RETURNING id`,
			strings.ToLower(role), role).Scan(&id); err != nil {
			t.Fatal(err)
		}
		tk, _, err := app.Tokens.Issue(id, auth.Role(role), "s-"+role)
		if err != nil {
			t.Fatal(err)
		}
		tok[role] = tk
	}
	now := time.Now()
	ins := func(name, sess, utm string) {
		if _, err := app.Pool.Exec(ctx, `INSERT INTO store_events (name, session_id, utm, occurred_at) VALUES ($1,$2,$3::jsonb,$4)`, name, sess, utm, now); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range [][3]string{{"view_item", "a", `{"utm_source":"fb"}`}, {"view_item", "a", `{"utm_source":"fb"}`}, {"view_item", "b", `{}`},
		{"add_to_cart", "a", `{"utm_source":"fb"}`}, {"purchase", "a", `{"utm_source":"fb"}`}} {
		ins(e[0], e[1], e[2])
	}
	day := now.In(time.FixedZone("vn", 7*3600)).Format("2006-01-02")
	get := func(role, q string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/v1/reports/store-funnel?"+q, nil)
		req.Header.Set("Authorization", "Bearer "+tok[role])
		app.Router.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}
	if c, _ := get("STAFF", "from="+day+"&to="+day); c != 403 {
		t.Fatalf("staff want 403 got %d", c)
	}
	c, m := get("OWNER", "from="+day+"&to="+day+"&group_by=source")
	if c != 200 {
		t.Fatalf("owner %d %v", c, m)
	}
	rows := m["rows"].([]any)
	by := map[string]map[string]any{}
	for _, r := range rows {
		by[r.(map[string]any)["key"].(string)] = r.(map[string]any)
	}
	if len(by) != 2 || by["fb"]["view_item"].(float64) != 1 || by["fb"]["purchase"].(float64) != 1 || by["(direct)"]["view_item"].(float64) != 1 {
		t.Fatalf("rows %v", rows)
	}
	if tot := m["totals"].(map[string]any); tot["view_item"].(float64) != 2 {
		t.Fatalf("totals %v", tot)
	}
	if c, m := get("OWNER", "from="+day+"&to="+day); c != 200 || len(m["rows"].([]any)) != 1 {
		t.Fatalf("by day %d %v", c, m)
	}
	if c, _ := get("OWNER", "from=x&to="+day); c != 422 {
		t.Fatalf("bad from %d", c)
	}
}

// Tin Zalo/WebPush của đơn CK bị hoãn zalo_paid_wait_seconds (mặc định 30s); COD và kênh SSE (chuông POS) gửi ngay.
func TestOrderCreatedOutboxDelay(t *testing.T) {
	e := newEnv(t)
	a := e.seed("alpha", 30)
	e.exec(`INSERT INTO settings (key,value) VALUES ('bank.bin','"970436"'),('bank.account_no','"0123456789"'),('bank.account_name','"SY MAI"')`)
	items := fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon)
	delayOf := func(oc, ch string) int64 {
		return e.one(`SELECT round(extract(epoch FROM next_attempt_at - created_at))::bigint FROM outbox_events WHERE event_type='order.created' AND channel=$2 AND payload->>'code'=$1`, oc, ch)
	}
	// COD: gửi ngay
	_, m := e.order(orderBody(nextPhone(), items), "10.0.1.1")
	cod := m["code"].(string)
	for _, ch := range []string{"zalo_bot", "webpush", "sse"} {
		if d := delayOf(cod, ch); d > 1 {
			t.Fatalf("COD %s hoãn %ds", ch, d)
		}
	}
	// CK: Zalo + WebPush hoãn 30s mặc định, SSE ngay
	body := strings.Replace(orderBody(nextPhone(), items), `"COD"`, `"BANK_TRANSFER"`, 1)
	code, m := e.order(body, "10.0.1.2")
	if code != 201 {
		t.Fatalf("create %d %v", code, m)
	}
	ck := m["code"].(string)
	if d := delayOf(ck, "zalo_bot"); d < 29 || d > 31 {
		t.Fatalf("zalo_bot hoãn %ds, muốn ~30", d)
	}
	if d := delayOf(ck, "webpush"); d < 29 || d > 31 {
		t.Fatalf("webpush hoãn %ds", d)
	}
	if d := delayOf(ck, "sse"); d > 1 {
		t.Fatalf("sse hoãn %ds", d)
	}
	// đổi cài đặt = 0: gửi ngay
	e.exec(`INSERT INTO settings (key,value) VALUES ('zalo_paid_wait_seconds','0')`)
	_, m = e.order(strings.Replace(orderBody(nextPhone(), items), `"COD"`, `"BANK_TRANSFER"`, 1), "10.0.1.3")
	if d := delayOf(m["code"].(string), "zalo_bot"); d > 1 {
		t.Fatalf("wait=0 vẫn hoãn %ds", d)
	}
}
