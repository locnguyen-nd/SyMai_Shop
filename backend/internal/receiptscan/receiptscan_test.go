package receiptscan_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
	"github.com/symaishop/symaishop/internal/receiptscan"
	"github.com/symaishop/symaishop/internal/receiptscan/provider"
)

type fakeFetch struct{ fail bool }

func (f fakeFetch) Fetch(_ context.Context, key string) (provider.Image, error) {
	if f.fail {
		return provider.Image{}, errors.New("nope")
	}
	return provider.Image{Data: []byte(key), MIME: "image/jpeg"}, nil
}

type fakeEx struct {
	res   provider.ParsedReceipt
	err   error
	calls *int
}

func (f fakeEx) Extract(context.Context, []provider.Image) (provider.ParsedReceipt, provider.Usage, error) {
	*f.calls++
	return f.res, provider.Usage{In: 1000, Out: 200}, f.err
}
func (fakeEx) Name() string  { return "fake" }
func (fakeEx) Model() string { return "fake-1" }

type env struct {
	t     *testing.T
	app   *testutil.App
	svc   *receiptscan.Service
	r     chi.Router
	tok   map[auth.Role]string
	uid   int64
	res   provider.ParsedReceipt
	err   error
	calls int
	ffail bool
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, app: testutil.NewApp(t), tok: map[auth.Role]string{}}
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
		e.tok[r] = tok
		if r == auth.RoleStaff {
			e.uid = id
		}
	}
	e.svc = receiptscan.NewService(e.app.Pool, fakeFetch{})
	e.svc.Fetcher = fetchFn(func() bool { return e.ffail })
	e.svc.NewExtractor = func(c provider.Config) (provider.Extractor, error) {
		return fakeEx{res: e.res, err: e.err, calls: &e.calls}, nil
	}
	e.r = chi.NewRouter()
	e.r.Route("/v1", func(v1 chi.Router) { receiptscan.Mount(v1, e.svc, e.app.Tokens, e.app.Idem) })
	return e
}

type fetchFn func() bool

func (f fetchFn) Fetch(_ context.Context, key string) (provider.Image, error) {
	return fakeFetch{fail: f()}.Fetch(context.Background(), key)
}

func (e *env) enable() {
	e.exec(`INSERT INTO settings (key,value) VALUES ('feature_flags','{"ocr_receipt":true}') ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`)
	e.exec(`INSERT INTO settings (key,value) VALUES ('ocr_api_key','"k"') ON CONFLICT (key) DO NOTHING`)
}

func (e *env) call(role auth.Role, method, path, body string, hdr ...string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.r.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) n(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

type prod struct{ id, base, box int64 }

func (e *env) product(sku, name string) prod {
	p := prod{}
	p.id = e.n(`INSERT INTO products (sku,name,slug,base_unit_name,track_expiry) VALUES ($1::text,$2::text,$1::text,'Lon',true) RETURNING id`, sku, name)
	p.base = e.n(`INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Lon',1,true,100000) RETURNING id`, p.id)
	p.box = e.n(`INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Thùng',6,false,550000) RETURNING id`, p.id)
	return p
}

// lastReceipt tạo phiếu nhập COMPLETED để có v_last_receipt_item.
func (e *env) lastReceipt(p prod, supplier, unit, qty, cost int64) {
	rid := e.n(`INSERT INTO goods_receipts (code,supplier_id,status,created_by,completed_at) VALUES ('PNX'||($1::bigint)::text,$2,'COMPLETED',$3, now() - interval '30 days') RETURNING id`, p.id, supplier, e.uid)
	e.exec(`INSERT INTO goods_receipt_items (receipt_id,product_id,unit_id,qty,base_qty,unit_cost,batch_code,expiry_date) VALUES ($1,$2,$3,$4,$4,$5,'X', current_date + 300)`, rid, p.id, unit, qty, cost)
}

func (e *env) scan(body string) (int, map[string]any) {
	return e.call(auth.RoleStaff, "POST", "/inventory/receipt-scans", body, "Idempotency-Key", uuid())
}

func id(m map[string]any) int64 { return int64(m["id"].(float64)) }

func (e *env) get(sid int64) map[string]any {
	_, m := e.call(auth.RoleStaff, "GET", fmt.Sprintf("/inventory/receipt-scans/%d", sid), "")
	return m
}

func TestFlagOffAndValidation(t *testing.T) {
	e := newEnv(t)
	if c, m := e.scan(`{"image_keys":["a.jpg"]}`); c != 404 {
		t.Log(m)
		t.Fatalf("flag off %d", c)
	}
	e.enable()
	for _, b := range []string{`{"image_keys":[]}`, `{"image_keys":["a","b","c","d","e","f"]}`, `{"image_keys":["../x"]}`, `{"image_keys":["a","a"]}`, `{"image_keys":["a.jpg"],"supplier_id":9999}`} {
		if c, _ := e.scan(b); c != 422 {
			t.Fatalf("%s -> %d", b, c)
		}
	}
	// Idempotency-Key: cùng khóa → cùng kết quả, chỉ 1 scan
	same := uuid()
	c1, m1 := e.call(auth.RoleStaff, "POST", "/inventory/receipt-scans", `{"image_keys":["a.jpg"]}`, "Idempotency-Key", same)
	c2, m2 := e.call(auth.RoleStaff, "POST", "/inventory/receipt-scans", `{"image_keys":["a.jpg"]}`, "Idempotency-Key", same)
	if c1 != 202 || c2 != 202 || id(m1) != id(m2) || e.n(`SELECT count(*) FROM receipt_scans`) != 1 {
		t.Fatalf("idem %d %d %v %v", c1, c2, m1, m2)
	}
	if m1["status"] != "PENDING" {
		t.Fatalf("status %v", m1["status"])
	}
}

func TestHappyPath_MatchWarningsDraftOnly(t *testing.T) {
	e := newEnv(t)
	e.enable()
	sup := e.n(`INSERT INTO suppliers (code,name) VALUES ('S1','Công ty Sữa Việt') RETURNING id`)
	meiji := e.product("MJ0", "Sữa Meiji số 0 800g")
	bim := e.product("BB-M", "Bỉm Bobby size M")
	_ = e.product("ZZZ", "Khăn ướt Pigeon 100 tờ")
	e.exec(`INSERT INTO barcodes (code,unit_id) VALUES ('8935001', $1)`, bim.box)
	e.lastReceipt(meiji, sup, meiji.box, 10, 1_000_000) // lần trước 1.000.000/thùng
	e.res = provider.ParsedReceipt{Supplier: "CONG TY SUA VIET", Lines: []provider.Line{
		{Name: "Sua Meiji so 0 800g", Qty: 60, Unit: "Thùng", UnitCost: 1_300_000, BatchCode: "L9", ExpiryDate: "2028-01-01"}, // giá lệch 30%, SL gấp 6 lần
		{Name: "tã quần gì đó", Barcode: "8935001", Qty: 3, Unit: "", UnitCost: 250_000},                                      // khớp theo mã vạch → thùng
		{Name: "Hàng lạ không có trong kho", Qty: 2, UnitCost: 10_000},
	}}
	c, m := e.scan(`{"image_keys":["p1.jpg","p2.jpg"]}`)
	if c != 202 {
		t.Fatalf("%d %v", c, m)
	}
	sid := id(m)
	if n, err := e.svc.ProcessPending(context.Background()); n != 1 || err != nil {
		t.Fatalf("process %d %v", n, err)
	}
	got := e.get(sid)
	if got["status"] != "DONE" || got["receipt_id"] == nil || int64(got["supplier_id"].(float64)) != sup {
		t.Fatalf("scan %v", got)
	}
	lines := got["lines"].([]any)
	l1, l2, l3 := lines[0].(map[string]any), lines[1].(map[string]any), lines[2].(map[string]any)
	if l1["status"] != "MATCHED" || int64(l1["product_id"].(float64)) != meiji.id || int64(l1["unit_id"].(float64)) != meiji.box {
		t.Fatalf("l1 %v", l1)
	}
	w := fmt.Sprint(l1["warnings"])
	if !strings.Contains(w, "PRICE_VARIANCE") || !strings.Contains(w, "QTY_ABNORMAL") {
		t.Fatalf("warnings %v", l1["warnings"])
	}
	if l2["status"] != "MATCHED" || l2["match_score"].(float64) != 1 || int64(l2["unit_id"].(float64)) != bim.box {
		t.Fatalf("l2 %v", l2)
	}
	if l3["status"] != "UNMATCHED" || l3["product_id"] != nil {
		t.Fatalf("l3 %v", l3)
	}
	// phiếu nhập: DRAFT, chỉ 2 dòng MATCHED, scan_id gắn, tổng đúng
	rid := int64(got["receipt_id"].(float64))
	var st string
	var total int64
	_ = e.app.Pool.QueryRow(context.Background(), `SELECT status::text, total_amount FROM goods_receipts WHERE id=$1`, rid).Scan(&st, &total)
	if st != "DRAFT" || total != 60*1_300_000+3*250_000 || e.n(`SELECT count(*) FROM goods_receipt_items WHERE receipt_id=$1`, rid) != 2 ||
		e.n(`SELECT scan_id FROM goods_receipts WHERE id=$1`, rid) != sid {
		t.Fatalf("receipt %s %d", st, total)
	}
	// ghi nhận gọi AI: token, thời gian, thành công
	if e.n(`SELECT count(*) FROM ocr_calls WHERE scan_id=$1 AND ok AND tokens_in=1000 AND tokens_out=200`, sid) != 1 {
		t.Fatal("ocr_calls")
	}
	if e.n(`SELECT count(*) FROM audit_logs WHERE action='receipt_scan.create' AND entity_id=$1`, sid) != 1 {
		t.Fatal("audit")
	}

	// PATCH dòng 3: chọn SP (đơn vị gốc mặc định) → CONFIRMED, vào phiếu nháp
	khan := e.n(`SELECT id FROM products WHERE sku='ZZZ'`)
	c, g2 := e.call(auth.RoleStaff, "PATCH", fmt.Sprintf("/inventory/receipt-scans/%d/lines/3", sid), fmt.Sprintf(`{"product_id":%d,"qty":4,"expiry_date":"2027-06-01"}`, khan))
	if c != 200 {
		t.Fatalf("patch %d %v", c, g2)
	}
	if g2["lines"].([]any)[2].(map[string]any)["status"] != "CONFIRMED" || e.n(`SELECT count(*) FROM goods_receipt_items WHERE receipt_id=$1`, rid) != 3 {
		t.Fatalf("after patch %v", g2["lines"])
	}
	// bỏ dòng 1 → SKIPPED, phiếu còn 2 dòng, tổng cập nhật
	if c, _ = e.call(auth.RoleStaff, "PATCH", fmt.Sprintf("/inventory/receipt-scans/%d/lines/1", sid), `{"skip":true}`); c != 200 {
		t.Fatal(c)
	}
	if e.n(`SELECT count(*) FROM goods_receipt_items WHERE receipt_id=$1`, rid) != 2 || e.n(`SELECT total_amount FROM goods_receipts WHERE id=$1`, rid) != 3*250_000+4*10_000 {
		t.Fatal("skip sync")
	}
	// sai: unit không thuộc SP, line không tồn tại
	if c, _ = e.call(auth.RoleStaff, "PATCH", fmt.Sprintf("/inventory/receipt-scans/%d/lines/3", sid), fmt.Sprintf(`{"unit_id":%d}`, meiji.base)); c != 422 {
		t.Fatalf("bad unit %d", c)
	}
	if c, _ = e.call(auth.RoleStaff, "PATCH", fmt.Sprintf("/inventory/receipt-scans/%d/lines/99", sid), `{"skip":true}`); c != 404 {
		t.Fatalf("404 %d", c)
	}
	// phiếu đã COMPLETED: không sửa được nữa → 409; và OCR không bao giờ tạo COMPLETED
	if e.n(`SELECT count(*) FROM goods_receipts WHERE scan_id IS NOT NULL AND status<>'DRAFT'`) != 0 {
		t.Fatal("ocr receipt not draft")
	}
	e.exec(`UPDATE goods_receipts SET status='CANCELLED' WHERE id=$1`, rid)
	if c, m = e.call(auth.RoleStaff, "PATCH", fmt.Sprintf("/inventory/receipt-scans/%d/lines/2", sid), `{"qty":5}`); c != 409 || m["code"] != "RECEIPT_NOT_DRAFT" {
		t.Fatalf("not draft %d %v", c, m)
	}
}

func TestSuggestFromLastReceipt(t *testing.T) {
	e := newEnv(t)
	e.enable()
	sup := e.n(`INSERT INTO suppliers (code,name) VALUES ('S1','NCC A') RETURNING id`)
	p := e.product("MJ1", "Sữa Meiji số 1 800g")
	e.lastReceipt(p, sup, p.box, 5, 900_000)
	e.res = provider.ParsedReceipt{Lines: []provider.Line{{Name: "Sữa Meiji số 1 800g", Qty: 2, UnitCost: 0}}}
	_, m := e.scan(fmt.Sprintf(`{"image_keys":["a.jpg"],"supplier_id":%d}`, sup))
	_, _ = e.svc.ProcessPending(context.Background())
	l := e.get(id(m))["lines"].([]any)[0].(map[string]any)
	if int64(l["unit_id"].(float64)) != p.box || int64(l["unit_cost"].(float64)) != 900_000 || l["expiry_date"] == nil || !strings.Contains(fmt.Sprint(l["warnings"]), "EXPIRY_SUGGESTED") {
		t.Fatalf("suggest %v", l)
	}
}

func TestFailureModes(t *testing.T) {
	e := newEnv(t)
	e.enable()
	ctx := context.Background()
	// JSON hỏng → FAILED ngay, không retry
	e.err = fmt.Errorf("%w: x", provider.ErrInvalidJSON)
	_, m := e.scan(`{"image_keys":["a.jpg"]}`)
	_, _ = e.svc.ProcessPending(ctx)
	if g := e.get(id(m)); g["status"] != "FAILED" || g["receipt_id"] != nil {
		t.Fatalf("bad json %v", g)
	}
	// lỗi mạng → PENDING, tối đa 3 lần rồi FAILED
	e.err = errors.New("ocr http 500")
	_, m = e.scan(`{"image_keys":["b.jpg"]}`)
	sid := id(m)
	for i := 1; i <= 3; i++ {
		_, _ = e.svc.ProcessPending(ctx)
		want := "PENDING"
		if i == 3 {
			want = "FAILED"
		}
		if g := e.get(sid); g["status"] != want {
			t.Fatalf("attempt %d status=%v", i, g["status"])
		}
	}
	if e.n(`SELECT count(*) FROM ocr_calls WHERE scan_id=$1 AND NOT ok`, sid) != 3 {
		t.Fatal("failed calls not logged")
	}
	// không tải được ảnh → retry rồi FAILED, không gọi AI
	e.err, e.ffail = nil, true
	calls := e.calls
	_, m = e.scan(`{"image_keys":["c.jpg"]}`)
	for i := 0; i < 3; i++ {
		_, _ = e.svc.ProcessPending(ctx)
	}
	if g := e.get(id(m)); g["status"] != "FAILED" || e.calls != calls {
		t.Fatalf("fetch fail %v calls %d/%d", g["status"], e.calls, calls)
	}
	// khóa API chưa cấu hình → FAILED rõ ràng, không lộ khóa
	e2 := newEnv(t)
	e2.exec(`INSERT INTO settings (key,value) VALUES ('feature_flags','{"ocr_receipt":true}')`)
	e2.svc.NewExtractor = provider.New
	_, m = e2.scan(`{"image_keys":["a.jpg"]}`)
	_, _ = e2.svc.ProcessPending(ctx)
	if g := e2.get(id(m)); g["status"] != "FAILED" || !strings.Contains(fmt.Sprint(g["error"]), "ocr_api_key") {
		t.Fatalf("no key %v", g)
	}
	// không có dòng nào đọc được
	e.ffail, e.res = false, provider.ParsedReceipt{}
	_, m = e.scan(`{"image_keys":["d.jpg"]}`)
	_, _ = e.svc.ProcessPending(ctx)
	if g := e.get(id(m)); g["status"] != "DONE" || len(g["lines"].([]any)) != 0 {
		t.Fatalf("empty %v", g)
	}
}

func TestDailyLimitAndQuotaAlert(t *testing.T) {
	e := newEnv(t)
	e.enable()
	e.exec(`INSERT INTO settings (key,value) VALUES ('ocr_daily_limit','10')`)
	for i := 0; i < 3; i++ { // 9 ảnh
		if c, m := e.scan(`{"image_keys":["a1","a2","a3"]}`); c != 202 {
			t.Fatalf("%d %v", c, m)
		}
	}
	// 3 lần × 3 ảnh = 9 ≥ 80% (8) → đúng 1 cảnh báo Zalo
	if n := e.n(`SELECT count(*) FROM outbox_events WHERE event_type='ocr.quota' AND channel='zalo_bot'`); n != 1 {
		t.Fatalf("quota alerts=%d", n)
	}
	c, m := e.scan(`{"image_keys":["z1","z2"]}`) // 9+2 > 10
	if c != 429 || m["code"] != "OCR_DAILY_LIMIT" {
		t.Fatalf("limit %d %v", c, m)
	}
	if c, _ = e.scan(`{"image_keys":["z1"]}`); c != 202 { // đúng 10
		t.Fatalf("exact %d", c)
	}
}

func TestRBAC(t *testing.T) {
	e := newEnv(t)
	e.enable()
	req := httptest.NewRequest("GET", "/v1/inventory/receipt-scans/1", nil)
	rec := httptest.NewRecorder()
	e.r.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("anon %d", rec.Code)
	}
	if c, _ := e.call(auth.RoleOwner, "GET", "/inventory/receipt-scans/999", ""); c != 404 {
		t.Fatalf("404 %d", c)
	}
}

func uuid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func TestPresignUpload(t *testing.T) {
	t.Setenv("R2_ENDPOINT", "https://acc.r2.cloudflarestorage.com")
	t.Setenv("R2_BUCKET", "bkt")
	t.Setenv("R2_ACCESS_KEY_ID", "ak")
	t.Setenv("R2_SECRET_ACCESS_KEY", "sk")
	e := newEnv(t)
	if c, _ := e.call(auth.RoleStaff, "POST", "/inventory/receipt-scans/presign", `{"content_type":"image/jpeg"}`); c != 404 {
		t.Fatalf("flag off want 404 got %d", c)
	}
	e.enable()
	c, m := e.call(auth.RoleStaff, "POST", "/inventory/receipt-scans/presign", `{"count":2,"content_type":"image/jpeg"}`)
	ups, _ := m["uploads"].([]any)
	if c != 200 || len(ups) != 2 {
		t.Fatalf("presign %d %v", c, m)
	}
	u := ups[0].(map[string]any)
	if !strings.HasPrefix(fmt.Sprint(u["key"]), "receipt-scans/") || !strings.HasSuffix(fmt.Sprint(u["key"]), ".jpg") || !strings.Contains(fmt.Sprint(u["put_url"]), "X-Amz-Signature=") {
		t.Fatalf("upload %v", u)
	}
	// key sinh ra dùng được cho POST scan
	if c, _ := e.scan(fmt.Sprintf(`{"image_keys":[%q]}`, u["key"])); c != 202 {
		t.Fatalf("scan with presigned key %d", c)
	}
	for _, b := range []string{`{"count":6,"content_type":"image/jpeg"}`, `{"content_type":"image/gif"}`, `{"count":-1,"content_type":"image/png"}`} {
		if c, _ := e.call(auth.RoleStaff, "POST", "/inventory/receipt-scans/presign", b); c != 422 {
			t.Fatalf("%s want 422 got %d", b, c)
		}
	}
	if c, _ := e.call("", "POST", "/inventory/receipt-scans/presign", `{"content_type":"image/png"}`); c != 401 {
		t.Fatalf("anon want 401 got %d", c)
	}
}
