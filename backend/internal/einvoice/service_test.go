package einvoice_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/einvoice"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

func TestMain(m *testing.M) {
	einvoice.ConfigCacheTTL = 0 // test đổi cấu hình bằng SQL rồi bán ngay
	os.Exit(m.Run())
}

type env struct {
	t    *testing.T
	app  *testutil.App
	tok  map[auth.Role]string
	uid  map[auth.Role]int64
	svc  *einvoice.Service
	mock *einvoice.Mock
	n    int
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
	e.mock = einvoice.NewMock()
	e.svc = einvoice.NewService(e.app.Pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	e.svc.Factory = func(einvoice.Config) einvoice.Provider { return e.mock }
	e.exec(`INSERT INTO shifts (user_id, opening_cash, expected_cash) VALUES ($1,0,0)`, e.uid[auth.RoleStaff])
	e.exec(`INSERT INTO shifts (user_id, opening_cash, expected_cash) VALUES ($1,0,0)`, e.uid[auth.RoleOwner])
	return e
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) q1(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func (e *env) qs(sql string, args ...any) string {
	e.t.Helper()
	var v *string
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	if v == nil {
		return ""
	}
	return *v
}

func (e *env) setting(key string, val any) {
	b, _ := json.Marshal(val)
	e.exec(`INSERT INTO settings (key, value) VALUES ($1,$2) ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`, key, b)
}

func (e *env) enable(mode string) {
	e.setting("feature_flags", map[string]bool{"einvoice": true})
	e.setting("einvoice_mode", mode)
	e.setting("einvoice_provider", "mock")
}

type product struct{ id, lon int64 }

func (e *env) seedProduct(sku string, stock int) product {
	e.t.Helper()
	var p product
	e.n++
	p.id = e.q1(`INSERT INTO products (sku, name, slug, base_unit_name) VALUES ($1::text,$2,$1::text,'Lon') RETURNING id`, sku, "SP "+sku)
	p.lon = e.q1(`INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Lon',1,true,25000) RETURNING id`, p.id)
	b := e.q1(`INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand) VALUES ($1,'L1',current_date+30,10000,$2,$2) RETURNING id`, p.id, stock)
	e.exec(`INSERT INTO stock_movements (batch_id, product_id, type, qty_delta, ref_type, ref_id) VALUES ($1,$2,'RECEIPT',$3,'receipt',1)`, b, p.id, stock)
	e.exec(`INSERT INTO product_stock (product_id, qty_on_hand) VALUES ($1,$2) ON CONFLICT (product_id, warehouse_id) DO UPDATE SET qty_on_hand = product_stock.qty_on_hand + $2`, p.id, stock)
	return p
}

func (e *env) call(role auth.Role, method, path, body string, hdr ...string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	req.Header.Set("Idempotency-Key", uuid.NewString())
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

// sell bán qty Lon, tiền mặt, giảm cấp đơn disc; extra là JSON thêm vào body (ví dụ "einvoice").
func (e *env) sell(p product, qty int, disc int64, extra string) int64 {
	e.t.Helper()
	total := int64(qty)*25000 - disc
	body := fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":%d}],"order_discount":%d,"payments":[{"method":"CASH","amount":%d,"cash_received":%d}]%s}`,
		p.lon, qty, disc, total, total, extra)
	code, m := e.call(auth.RoleOwner, http.MethodPost, "/pos/orders", body)
	if code != 201 {
		e.t.Fatalf("sell %d %v", code, m)
	}
	return int64(m["id"].(float64))
}

func (e *env) drain() {
	e.t.Helper()
	for i := 0; i < 6; i++ {
		e.exec(`UPDATE einvoices SET next_attempt_at = now() - interval '1 second' WHERE status IN ('PENDING','SUBMITTED')`)
		if _, err := e.svc.ProcessDue(context.Background(), 20); err != nil {
			e.t.Fatal(err)
		}
	}
}

func TestIssueAllModeEndToEnd(t *testing.T) {
	e := newEnv(t)
	e.enable("ALL")
	p := e.seedProduct("E1", 20)
	oid := e.sell(p, 2, 1000, "")
	if st := e.qs(`SELECT status::text FROM einvoices WHERE order_id=$1`, oid); st != "PENDING" {
		t.Fatalf("want PENDING enqueued with the order, got %q", st)
	}
	e.drain()
	if st := e.qs(`SELECT status::text FROM einvoices WHERE order_id=$1`, oid); st != "ISSUED" {
		t.Fatalf("want ISSUED got %q (%s)", st, e.qs(`SELECT last_error FROM einvoices WHERE order_id=$1`, oid))
	}
	if len(e.mock.Submitted) != 1 {
		t.Fatalf("submitted %d", len(e.mock.Submitted))
	}
	r := e.mock.Submitted[0]
	if r.Total != 49000 || r.PaymentMethod != "TM" || !r.Buyer.Empty() || r.Reference != e.qs(`SELECT code FROM orders WHERE id=$1`, oid) {
		t.Fatalf("req %+v", r)
	}
	if e.qs(`SELECT invoice_no FROM einvoices WHERE order_id=$1`, oid) == "" {
		t.Fatal("invoice_no empty")
	}
	// GET theo đơn
	code, m := e.call(auth.RoleStaff, http.MethodGet, fmt.Sprintf("/orders/%d/einvoice", oid), "")
	cur, _ := m["current"].(map[string]any)
	if code != 200 || cur["status"] != "ISSUED" {
		t.Fatalf("get %d %v", code, m)
	}
	// STAFF không xem danh sách; OWNER xem được
	if code, _ := e.call(auth.RoleStaff, http.MethodGet, "/einvoices", ""); code != 403 {
		t.Fatalf("staff list %d", code)
	}
	if code, m := e.call(auth.RoleOwner, http.MethodGet, "/einvoices?status=ISSUED", ""); code != 200 || len(m["items"].([]any)) != 1 {
		t.Fatalf("owner list %d %v", code, m)
	}
}

func TestModesAndFlag(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("M1", 50)
	// cờ tắt: không lập
	e.setting("einvoice_mode", "ALL")
	e.sell(p, 1, 0, "")
	if e.q1(`SELECT count(*) FROM einvoices`) != 0 {
		t.Fatal("flag off must not enqueue")
	}
	// mode OFF
	e.enable("OFF")
	e.sell(p, 1, 0, "")
	if e.q1(`SELECT count(*) FROM einvoices`) != 0 {
		t.Fatal("OFF must not enqueue")
	}
	// ON_REQUEST: không yêu cầu -> không lập; có yêu cầu + MST -> lập với người mua
	e.enable("ON_REQUEST")
	e.sell(p, 1, 0, "")
	if e.q1(`SELECT count(*) FROM einvoices`) != 0 {
		t.Fatal("ON_REQUEST without request must not enqueue")
	}
	oid := e.sell(p, 1, 0, `,"einvoice":{"wanted":true,"buyer_name":"Cty ABC","tax_code":"0312345678","address":"Nghệ An"}`)
	e.drain()
	if len(e.mock.Submitted) != 1 || e.mock.Submitted[0].Buyer.TaxCode != "0312345678" || e.mock.Submitted[0].Buyer.Name != "Cty ABC" {
		t.Fatalf("buyer not passed: %+v", e.mock.Submitted)
	}
	_ = oid
	// yêu cầu sau khi bán (API)
	o2 := e.sell(p, 1, 0, "")
	code, m := e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/orders/%d/einvoice", o2), `{"buyer":{"name":"Anh B","tax_code":"123"}}`)
	if code != 422 {
		t.Fatalf("bad tax code want 422 got %d %v", code, m)
	}
	code, m = e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/orders/%d/einvoice", o2), `{"buyer":{"name":"Anh B"}}`)
	if code != 202 {
		t.Fatalf("request %d %v", code, m)
	}
	if code, _ = e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/orders/%d/einvoice", o2), `{}`); code != 202 {
		t.Fatalf("repeat while pending should be accepted: %d", code)
	}
	e.drain()
	if code, m = e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/orders/%d/einvoice", o2), `{}`); code != 409 {
		t.Fatalf("already issued want 409 got %d %v", code, m)
	}
	e.setting("einvoice_mode", "OFF")
	if code, _ = e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/orders/%d/einvoice", o2), `{}`); code != 409 {
		t.Fatalf("OFF want 409 got %d", code)
	}
}

func TestFailuresAndRetry(t *testing.T) {
	e := newEnv(t)
	e.enable("ALL")
	p := e.seedProduct("F1", 20)
	oid := e.sell(p, 1, 0, "")
	// lỗi tạm thời: vẫn PENDING, tăng attempts
	e.mock.SubmitErr = fmt.Errorf("timeout")
	e.drain()
	if st := e.qs(`SELECT status::text FROM einvoices WHERE order_id=$1`, oid); st != "PENDING" {
		t.Fatalf("transient want PENDING got %s", st)
	}
	if e.q1(`SELECT attempts FROM einvoices WHERE order_id=$1`, oid) == 0 {
		t.Fatal("attempts not counted")
	}
	// lỗi vĩnh viễn: NEEDS_ACTION + báo OWNER (1 tin/ngày/kênh)
	e.mock.SubmitErr = &einvoice.ProviderError{Code: einvoice.CodeQuota, Message: "hết gói", Permanent: true}
	e.drain()
	if st := e.qs(`SELECT status::text FROM einvoices WHERE order_id=$1`, oid); st != "NEEDS_ACTION" {
		t.Fatalf("permanent want NEEDS_ACTION got %s", st)
	}
	o2 := e.sell(p, 1, 0, "")
	e.drain()
	_ = o2
	if n := e.q1(`SELECT count(*) FROM outbox_events WHERE event_type='einvoice.failed' AND channel='zalo_bot'`); n != 1 {
		t.Fatalf("owner notified %d times, want 1 per day", n)
	}
	// STAFF không retry; OWNER retry -> khi hết lỗi sẽ ISSUED
	id := e.q1(`SELECT id FROM einvoices WHERE order_id=$1`, oid)
	if code, _ := e.call(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/einvoices/%d/retry", id), ""); code != 403 {
		t.Fatalf("staff retry %d", code)
	}
	e.mock.SubmitErr = nil
	if code, m := e.call(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/einvoices/%d/retry", id), ""); code != 202 {
		t.Fatalf("retry %d %v", code, m)
	}
	e.drain()
	if st := e.qs(`SELECT status::text FROM einvoices WHERE id=$1`, id); st != "ISSUED" {
		t.Fatalf("after retry want ISSUED got %s", st)
	}
	if code, _ := e.call(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/einvoices/%d/retry", id), ""); code != 409 {
		t.Fatalf("retry issued want 409 got %d", code)
	}
}

func TestProviderFailureAndDuplicateRecovery(t *testing.T) {
	e := newEnv(t)
	e.enable("ALL")
	p := e.seedProduct("D1", 20)
	oid := e.sell(p, 1, 0, "")
	// nhà cung cấp đã nhận (mất phản hồi): gửi lần nữa -> ErrDuplicate -> Lookup -> ISSUED
	ref := e.qs(`SELECT code FROM orders WHERE id=$1`, oid)
	if _, err := e.mock.Submit(context.Background(), einvoice.SubmitReq{Reference: ref}); err != nil {
		t.Fatal(err)
	}
	e.drain()
	if st := e.qs(`SELECT status::text FROM einvoices WHERE order_id=$1`, oid); st != "ISSUED" {
		t.Fatalf("duplicate recovery want ISSUED got %s", st)
	}
	// nhà cung cấp từ chối khi kiểm tra
	o2 := e.sell(p, 1, 0, "")
	e.mock.FailWith = &einvoice.ProviderError{Code: "PROVIDER_FAILED", Message: "sai MST"}
	e.drain()
	if st := e.qs(`SELECT status::text FROM einvoices WHERE order_id=$1`, o2); st != "NEEDS_ACTION" {
		t.Fatalf("provider rejection want NEEDS_ACTION got %s", st)
	}
}

func TestPartialAndFullReturn(t *testing.T) {
	e := newEnv(t)
	e.enable("ALL")
	p := e.seedProduct("R1", 20)
	oid := e.sell(p, 4, 4000, "") // 100000 - 4000 = 96000
	e.drain()
	item := e.q1(`SELECT id FROM order_items WHERE order_id=$1`, oid)
	ret := func(qty int) {
		body := fmt.Sprintf(`{"items":[{"order_item_id":%d,"qty":%d}],"refund_method":"CASH"}`, item, qty)
		if code, m := e.call(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/orders/%d/returns", oid), body); code != 201 {
			t.Fatalf("return %d %v", code, m)
		}
	}
	ret(1) // trả 1/4
	refunded := e.q1(`SELECT returned_amount FROM orders WHERE id=$1`, oid)
	if k := e.qs(`SELECT kind::text FROM einvoices WHERE order_id=$1 AND kind <> 'ISSUE'`, oid); k != "REPLACE" {
		t.Fatalf("partial return want REPLACE got %q", k)
	}
	e.drain()
	last := e.mock.Submitted[len(e.mock.Submitted)-1]
	if last.Kind != einvoice.KindReplace || last.Total != 96000-refunded || last.OriginalRef != e.qs(`SELECT code FROM orders WHERE id=$1`, oid) || last.Lines[0].Qty != 3 {
		t.Fatalf("replace req %+v", last)
	}
	if last.Reference != last.OriginalRef+"-R1" {
		t.Fatalf("ref %s", last.Reference)
	}
	ret(3) // trả hết
	e.drain()
	last = e.mock.Submitted[len(e.mock.Submitted)-1]
	if last.Kind != einvoice.KindAdjust || last.AdjustType != "decrease" || last.Total != 96000 {
		t.Fatalf("full return adjust req %+v", last)
	}
	if n := e.q1(`SELECT count(*) FROM einvoices WHERE order_id=$1 AND status='ISSUED'`, oid); n != 3 {
		t.Fatalf("issued rows %d, want 3 (issue, replace, adjust)", n)
	}
	if code, m := e.call(auth.RoleStaff, http.MethodGet, fmt.Sprintf("/orders/%d/einvoice", oid), ""); code != 200 || len(m["history"].([]any)) != 3 {
		t.Fatalf("history %d %v", code, m)
	}
}

func TestReplaceBuyerAPI(t *testing.T) {
	e := newEnv(t)
	e.enable("ALL")
	p := e.seedProduct("B1", 20)
	oid := e.sell(p, 2, 0, "")
	e.drain()
	id := e.q1(`SELECT id FROM einvoices WHERE order_id=$1`, oid)
	path := fmt.Sprintf("/einvoices/%d/replace", id)
	if code, _ := e.call(auth.RoleOwner, http.MethodPost, path, `{"buyer":{"name":"X"}}`); code != 422 {
		t.Fatalf("reason required: %d", code)
	}
	code, m := e.call(auth.RoleOwner, http.MethodPost, path, `{"buyer":{"name":"Cty Z","tax_code":"0312345678"},"reason":"khách đổi thông tin"}`)
	if code != 202 {
		t.Fatalf("replace %d %v", code, m)
	}
	e.drain()
	last := e.mock.Submitted[len(e.mock.Submitted)-1]
	if last.Kind != einvoice.KindReplace || last.Buyer.TaxCode != "0312345678" || last.Total != 50000 {
		t.Fatalf("replace req %+v", last)
	}
}

func TestReconcile(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("C1", 20)
	oid := e.sell(p, 1, 0, "") // bán khi chưa bật
	e.enable("ALL")
	if n, _ := e.svc.Reconcile(context.Background()); n != 0 {
		t.Fatalf("no start_date -> no backfill, got %d", n)
	}
	e.setting("einvoice_start_date", time.Now().In(time.FixedZone("v", 7*3600)).Format("2006-01-02"))
	n, err := e.svc.Reconcile(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("reconcile %d %v", n, err)
	}
	if n, _ := e.svc.Reconcile(context.Background()); n != 0 {
		t.Fatalf("second run must not duplicate, got %d", n)
	}
	if e.q1(`SELECT count(*) FROM einvoices WHERE order_id=$1`, oid) != 1 {
		t.Fatal("expected 1 row")
	}
}

func TestSettingsAndTestConnection(t *testing.T) {
	e := newEnv(t)
	code, m := e.call(auth.RoleOwner, http.MethodPatch, "/settings", `{"einvoice_mode":"ALL","einvoice_client_secret":"s3cret","einvoice_series":"C27MAA","feature_flags":{"einvoice":true}}`)
	if code != 200 {
		t.Fatalf("patch %d %v", code, m)
	}
	if m["einvoice_client_secret"] != auth.MaskedSecret {
		t.Fatalf("secret must be masked: %v", m["einvoice_client_secret"])
	}
	if code, _ = e.call(auth.RoleOwner, http.MethodPatch, "/settings", `{"einvoice_mode":"SOMETIMES"}`); code != 422 {
		t.Fatalf("bad mode want 422 got %d", code)
	}
	code, pub := e.call(auth.RoleStaff, http.MethodGet, "/settings/public", "")
	if code != 200 {
		t.Fatalf("public %d", code)
	}
	for k := range pub {
		if strings.HasPrefix(k, "einvoice") && k != "einvoice_mode" {
			t.Fatalf("public settings leaked %s", k)
		}
	}
	// chế độ hiệu lực: cờ tắt hoặc chế độ OFF → OFF; chỉ lộ chế độ, không lộ khóa/mã.
	if pub["einvoice_mode"] != "OFF" && pub["einvoice_mode"] != "ALL" && pub["einvoice_mode"] != "ON_REQUEST" {
		t.Fatalf("public einvoice_mode: %v", pub["einvoice_mode"])
	}
	e.setting("einvoice_provider", "mock")
	if code, m = e.call(auth.RoleOwner, http.MethodPost, "/einvoices/test-connection", ""); code != 200 || m["ok"] != true {
		t.Fatalf("test-connection %d %v", code, m)
	}
	if code, _ = e.call(auth.RoleOwner, http.MethodGet, "/reports/einvoice", ""); code != 200 {
		t.Fatalf("report %d", code)
	}
}
