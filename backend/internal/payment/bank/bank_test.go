package bank_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/symaishop/symaishop/internal/payment/bank"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

const apiKey = "test-sepay-key"

func TestExtractOrderCode(t *testing.T) {
	cases := map[string]string{
		"SM2612060013":                        "SM2612060013",
		"MBVCB.123.sm 2612060013 chuyen tien": "SM2612060013",
		"SM-26120-60013 CK":                   "SM2612060013",
		"khong co ma":                         "",
		"SM12345":                             "",
	}
	for in, want := range cases {
		if got := bank.ExtractOrderCode(in); got != want {
			t.Errorf("%q => %q want %q", in, got, want)
		}
	}
}

func TestSecretsVerify(t *testing.T) {
	body := []byte(`{"id":1}`)
	h := http.Header{}
	if (bank.Secrets{}).Verify(h, body) {
		t.Fatal("unconfigured must fail closed")
	}
	s := bank.Secrets{APIKey: "k", HMACSecret: "s"}
	m := hmac.New(sha256.New, []byte("s"))
	m.Write(body)
	h.Set("Authorization", "Apikey k")
	h.Set("X-Signature", "sha256="+hex.EncodeToString(m.Sum(nil)))
	if !s.Verify(h, body) {
		t.Fatal("valid creds rejected")
	}
	h.Set("X-Signature", "sha256=00")
	if s.Verify(h, body) {
		t.Fatal("bad hmac accepted")
	}
}

type env struct {
	t    *testing.T
	app  *testutil.App
	tok  string
	user int64
}

func newEnv(t *testing.T) *env {
	t.Helper()
	t.Setenv("SEPAY_API_KEY", apiKey)
	e := &env{t: t, app: testutil.NewApp(t)}
	if err := e.app.Pool.QueryRow(context.Background(),
		`INSERT INTO users (username, full_name, password_hash, role) VALUES ('staff','c','x','STAFF') RETURNING id`).Scan(&e.user); err != nil {
		t.Fatal(err)
	}
	tok, _, err := e.app.Tokens.Issue(e.user, auth.RoleStaff, "s1")
	if err != nil {
		t.Fatal(err)
	}
	e.tok = tok
	return e
}

func (e *env) order(code string, total int64) {
	e.t.Helper()
	_, err := e.app.Pool.Exec(context.Background(), `
		INSERT INTO orders (code, channel, status, payment_status, fulfillment, subtotal, total)
		VALUES ($1,'POS','NEW','UNPAID','IN_STORE',$2,$2)`, code, total)
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) hook(auth string, body string) (int, string) {
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/bank/sepay", strings.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func (e *env) send(id int, content string, amount int64) (int, string) {
	return e.hook("Apikey "+apiKey, fmt.Sprintf(
		`{"id":%d,"gateway":"MBBank","transactionDate":"2026-12-06 14:02:37","accountNumber":"0123456789","content":%q,"transferType":"in","transferAmount":%d,"referenceCode":"FT1"}`,
		id, content, amount))
}

func (e *env) orderState(code string) (paid int64, status string, note string) {
	e.t.Helper()
	var n *string
	if err := e.app.Pool.QueryRow(context.Background(),
		`SELECT paid_amount, payment_status::text, note FROM orders WHERE code=$1`, code).Scan(&paid, &status, &n); err != nil {
		e.t.Fatal(err)
	}
	if n != nil {
		note = *n
	}
	return
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.app.Pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestWebhookAuth(t *testing.T) {
	e := newEnv(t)
	body := `{"id":1,"transactionDate":"2026-12-06 14:02:37","content":"x","transferType":"in","transferAmount":1000}`
	for _, a := range []string{"", "Apikey wrong", "Bearer " + apiKey} {
		if c, _ := e.hook(a, body); c != 401 {
			t.Errorf("auth %q => %d want 401", a, c)
		}
	}
	if n := e.count(`SELECT count(*) FROM bank_transactions`); n != 0 {
		t.Fatalf("unauthorized request stored %d rows", n)
	}
	if c, b := e.hook("Apikey "+apiKey, body); c != 200 || !strings.Contains(b, `"success":true`) {
		t.Fatalf("valid => %d %s", c, b)
	}
}

func TestWebhookMatchStatuses(t *testing.T) {
	e := newEnv(t)
	e.order("SM2612060001", 100000)
	e.order("SM2612060002", 100000)
	e.order("SM2612060003", 100000)

	// đủ tiền
	if c, _ := e.send(1, "MB sm2612060001 chuyen tien", 100000); c != 200 {
		t.Fatal(c)
	}
	if paid, st, _ := e.orderState("SM2612060001"); paid != 100000 || st != "PAID" {
		t.Fatalf("full: %d %s", paid, st)
	}
	// thiếu rồi bù
	e.send(2, "SM2612060002", 40000)
	if paid, st, _ := e.orderState("SM2612060002"); paid != 40000 || st != "PARTIAL" {
		t.Fatalf("partial: %d %s", paid, st)
	}
	e.send(3, "SM2612060002", 60000)
	if paid, st, _ := e.orderState("SM2612060002"); paid != 100000 || st != "PAID" {
		t.Fatalf("partial->paid: %d %s", paid, st)
	}
	// thừa
	e.send(4, "SM2612060003", 130000)
	paid, st, note := e.orderState("SM2612060003")
	if paid != 130000 || st != "PAID" || !strings.Contains(note, "thừa 30000") {
		t.Fatalf("over: %d %s %q", paid, st, note)
	}
	if n := e.count(`SELECT count(*) FROM payments WHERE method='BANK_TRANSFER'`); n != 4 {
		t.Fatalf("payments=%d want 4", n)
	}
	if n := e.count(`SELECT count(*) FROM outbox_events WHERE event_type='payment.received' AND channel='sse'`); n != 4 {
		t.Fatalf("outbox sse=%d want 4", n)
	}
	if n := e.count(`SELECT count(*) FROM bank_transactions WHERE matched_order_id IS NOT NULL AND payment_id IS NOT NULL`); n != 4 {
		t.Fatalf("linked=%d", n)
	}
}

func TestWebhookDuplicate(t *testing.T) {
	e := newEnv(t)
	e.order("SM2612060010", 50000)
	for i := 0; i < 3; i++ {
		if c, _ := e.send(77, "SM2612060010", 50000); c != 200 {
			t.Fatal(c)
		}
	}
	if n := e.count(`SELECT count(*) FROM payments`); n != 1 {
		t.Fatalf("payments=%d", n)
	}
	if paid, _, _ := e.orderState("SM2612060010"); paid != 50000 {
		t.Fatalf("paid=%d", paid)
	}
}

func TestWebhookConcurrentSameTxn(t *testing.T) {
	e := newEnv(t)
	e.order("SM2612060020", 80000)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if c, b := e.send(9001, "SM2612060020", 80000); c != 200 {
				t.Errorf("code %d %s", c, b)
			}
		}()
	}
	wg.Wait()
	if n := e.count(`SELECT count(*) FROM payments`); n != 1 {
		t.Fatalf("payments=%d want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM bank_transactions`); n != 1 {
		t.Fatalf("bank_transactions=%d want 1", n)
	}
	if paid, st, _ := e.orderState("SM2612060020"); paid != 80000 || st != "PAID" {
		t.Fatalf("paid=%d %s", paid, st)
	}
	if n := e.count(`SELECT count(*) FROM outbox_events WHERE channel='sse'`); n != 1 {
		t.Fatalf("outbox=%d", n)
	}
}

func (e *env) api(method, path, body string) (int, map[string]any) {
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok)
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func TestUnmatchedAndManualAssign(t *testing.T) {
	e := newEnv(t)
	e.order("SM2612060030", 70000)
	// sai nội dung, mã đơn không tồn tại, và giao dịch "out"
	e.send(11, "chuyen tien mua sua", 70000)
	e.send(12, "SM2699999999", 5000)
	e.hook("Apikey "+apiKey, `{"id":13,"transactionDate":"2026-12-06 10:00:00","content":"rut","transferType":"out","transferAmount":1000}`)

	c, m := e.api("GET", "/bank-transactions/unmatched", "")
	items, _ := m["items"].([]any)
	if c != 200 || len(items) != 2 {
		t.Fatalf("unmatched => %d %v", c, m)
	}
	var id int64
	for _, it := range items {
		x := it.(map[string]any)
		if x["provider_txn_id"] == "11" {
			id = int64(x["id"].(float64))
		}
	}
	if id == 0 {
		t.Fatal("txn 11 not listed")
	}
	if c, _ := e.api("POST", fmt.Sprintf("/bank-transactions/%d/assign", id), `{"order_code":"SM2699999998"}`); c != 422 {
		t.Fatalf("assign missing order => %d", c)
	}
	if c, _ := e.api("POST", fmt.Sprintf("/bank-transactions/%d/assign", id), `{"order_code":"SM2612060030"}`); c != 200 {
		t.Fatalf("assign => %d", c)
	}
	if paid, st, _ := e.orderState("SM2612060030"); paid != 70000 || st != "PAID" {
		t.Fatalf("after assign %d %s", paid, st)
	}
	if c, _ := e.api("POST", fmt.Sprintf("/bank-transactions/%d/assign", id), `{"order_code":"SM2612060030"}`); c != 409 {
		t.Fatalf("re-assign => %d want 409", c)
	}
	var by *int64
	_ = e.app.Pool.QueryRow(context.Background(), `SELECT created_by FROM payments`).Scan(&by)
	if by == nil || *by != e.user {
		t.Fatalf("created_by=%v", by)
	}
	if n := e.count(`SELECT count(*) FROM payments`); n != 1 {
		t.Fatalf("payments=%d", n)
	}
	// unauthenticated
	req := httptest.NewRequest("GET", "/v1/bank-transactions/unmatched", nil)
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("no token => %d", rec.Code)
	}
}

func TestCancelledOrderStaysUnmatched(t *testing.T) {
	e := newEnv(t)
	e.order("SM2612060040", 10000)
	_, _ = e.app.Pool.Exec(context.Background(), `UPDATE orders SET status='CANCELLED' WHERE code='SM2612060040'`)
	e.send(21, "SM2612060040", 10000)
	if n := e.count(`SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments=%d", n)
	}
	if n := e.count(`SELECT count(*) FROM bank_transactions WHERE matched_order_id IS NULL`); n != 1 {
		t.Fatalf("unmatched=%d", n)
	}
}

func TestVietQREndpoint(t *testing.T) {
	e := newEnv(t)
	body := `{"amount":50000,"ref":"SM2612060013"}`
	if c, m := e.api("POST", "/pos/vietqr", body); c != 503 || m["code"] != "BANK_NOT_CONFIGURED" {
		t.Fatalf("unconfigured => %d %v", c, m)
	}
	for k, v := range map[string]string{"bank.bin": `"970436"`, "bank.account_no": `"0123456789"`, "bank.account_name": `"SY MAI SHOP"`} {
		if _, err := e.app.Pool.Exec(context.Background(), `INSERT INTO settings (key,value) VALUES ($1,$2::jsonb)`, k, v); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.app.Pool.Exec(context.Background(), `INSERT INTO order_refs (code, user_id, amount, expires_at) VALUES ('SM2612060013', $1, 50000, now() + interval '30 minutes')`, e.user); err != nil {
		t.Fatal(err)
	}
	c, m := e.api("POST", "/pos/vietqr", body)
	if c != 200 || m["content"] != "SM2612060013" || m["amount"].(float64) != 50000 ||
		m["payload"] != "00020101021238540010A00000072701240006970436011001234567890208QRIBFTTA53037045405500005802VN62160812SM261206001363046526" {
		t.Fatalf("got %d %v", c, m)
	}
	for _, b := range []string{`{"amount":0,"ref":"SM2612060013"}`, `{"amount":-1,"ref":"SM2612060013"}`, `{"amount":5,"ref":""}`} {
		if c, _ := e.api("POST", "/pos/vietqr", b); c != 422 {
			t.Errorf("%s => %d want 422", b, c)
		}
	}
}

// Lô 2 (spec 0.6.1): ref bỏ trống -> server cấp mã mới; gọi lại cùng ref đổi số tiền; ref lạ/của người khác/hết hạn -> 409.
func TestVietQRRefIssueAndReprice(t *testing.T) {
	e := newEnv(t)
	for k, v := range map[string]string{"bank.bin": `"970436"`, "bank.account_no": `"0123456789"`, "bank.account_name": `"SY MAI SHOP"`} {
		if _, err := e.app.Pool.Exec(context.Background(), `INSERT INTO settings (key,value) VALUES ($1,$2::jsonb)`, k, v); err != nil {
			t.Fatal(err)
		}
	}
	c, m := e.api("POST", "/pos/vietqr", `{"amount":120000}`)
	ref, _ := m["ref"].(string)
	if c != 200 || len(ref) != 12 || !strings.HasPrefix(ref, "SM") || m["content"] != ref || m["expires_at"] == nil {
		t.Fatalf("issue: %d %v", c, m)
	}
	c2, m2 := e.api("POST", "/pos/vietqr", `{"amount":150000,"ref":"`+ref+`"}`)
	if c2 != 200 || m2["ref"] != ref || m2["amount"] != float64(150000) || m2["payload"] == m["payload"] {
		t.Fatalf("reprice: %d %v", c2, m2)
	}
	if n := e.count(`SELECT amount FROM order_refs WHERE code='` + ref + `'`); n != 150000 {
		t.Fatalf("amount stored %d", n)
	}
	// ref lạ
	if c, _ := e.api("POST", "/pos/vietqr", `{"amount":150000,"ref":"SM9999999999"}`); c != 409 {
		t.Fatalf("unknown ref: %d", c)
	}
	// ref của người khác
	var other int64
	if err := e.app.Pool.QueryRow(context.Background(), `INSERT INTO users (username, full_name, password_hash, role) VALUES ('khac','k','x','STAFF') RETURNING id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.Pool.Exec(context.Background(), `UPDATE order_refs SET user_id=$1 WHERE code=$2`, other, ref); err != nil {
		t.Fatal(err)
	}
	if c, _ := e.api("POST", "/pos/vietqr", `{"amount":150000,"ref":"`+ref+`"}`); c != 409 {
		t.Fatalf("foreign ref: %d", c)
	}
	// hết hạn
	if _, err := e.app.Pool.Exec(context.Background(), `UPDATE order_refs SET user_id=$1, expires_at=now()-interval '1 minute' WHERE code=$2`, e.user, ref); err != nil {
		t.Fatal(err)
	}
	if c, _ := e.api("POST", "/pos/vietqr", `{"amount":150000,"ref":"`+ref+`"}`); c != 409 {
		t.Fatalf("expired ref: %d", c)
	}
	// số tiền tối thiểu 1000
	if c, _ := e.api("POST", "/pos/vietqr", `{"amount":999}`); c != 422 {
		t.Fatalf("min amount: %d", c)
	}
}

// Lô 2: POS đã ghi CK trước khi tiền về -> webhook gắn vào dòng thanh toán đó, không cộng hai lần.
func TestWebhookLinksExistingPosBankPayment(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	var oid int64
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO orders (code, channel, status, payment_status, fulfillment, subtotal, total, paid_amount)
		VALUES ('SM2612060050','POS','COMPLETED','PAID','IN_STORE',90000,90000,90000) RETURNING id`).Scan(&oid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.Pool.Exec(ctx, `INSERT INTO payments (order_id, method, amount) VALUES ($1,'BANK_TRANSFER',90000)`, oid); err != nil {
		t.Fatal(err)
	}
	e.send(31, "SM2612060050", 90000)
	if n := e.count(`SELECT count(*) FROM payments WHERE order_id=` + fmt.Sprint(oid)); n != 1 {
		t.Fatalf("payments=%d want 1 (linked, not duplicated)", n)
	}
	if n := e.count(`SELECT paid_amount FROM orders WHERE id=` + fmt.Sprint(oid)); n != 90000 {
		t.Fatalf("paid_amount=%d", n)
	}
	if n := e.count(`SELECT count(*) FROM payments WHERE order_id=` + fmt.Sprint(oid) + ` AND bank_txn_id IS NOT NULL`); n != 1 {
		t.Fatalf("payment not linked to bank txn")
	}
	if n := e.count(`SELECT count(*) FROM bank_transactions WHERE matched_order_id=` + fmt.Sprint(oid)); n != 1 {
		t.Fatalf("bank txn not marked matched")
	}
}

// POS chờ CK: giao dịch về TRƯỚC khi đơn tồn tại -> /pos/vietqr/{ref}/status báo đã nhận; khi đơn được tạo (có payment BANK_TRANSFER) tự ghép.
func TestVietQRStatusBeforeOrderExists(t *testing.T) {
	e := newEnv(t)
	for k, v := range map[string]string{"bank.bin": `"970436"`, "bank.account_no": `"0123456789"`, "bank.account_name": `"SY MAI SHOP"`} {
		if _, err := e.app.Pool.Exec(context.Background(), `INSERT INTO settings (key,value) VALUES ($1,$2::jsonb)`, k, v); err != nil {
			t.Fatal(err)
		}
	}
	_, m := e.api("POST", "/pos/vietqr", `{"amount":8000}`)
	ref := m["ref"].(string)
	c, st := e.api("GET", "/pos/vietqr/"+ref+"/status", "")
	if c != 200 || st["paid"] != false || st["received"].(float64) != 0 || st["amount"].(float64) != 8000 {
		t.Fatalf("trước khi CK: %d %v", c, st)
	}
	// ref lạ -> 404
	if c, _ := e.api("GET", "/pos/vietqr/SM2699999999/status", ""); c != 404 {
		t.Fatalf("ref lạ => %d", c)
	}
	// SePay báo tiền về khi chưa có đơn (nội dung "SEVQR SMxxxx")
	if c, body := e.send(901, "SEVQR "+ref, 8000); c != 200 {
		t.Fatalf("webhook %d %s", c, body)
	}
	if e.count(`SELECT count(*) FROM bank_transactions WHERE matched_order_id IS NULL`) != 1 {
		t.Fatal("giao dịch phải ở hàng đợi chưa gán")
	}
	c, st = e.api("GET", "/pos/vietqr/"+ref+"/status", "")
	if c != 200 || st["paid"] != true || st["received"].(float64) != 8000 {
		t.Fatalf("sau CK: %d %v", c, st)
	}
	// chuyển thiếu: chưa paid
	_, m2 := e.api("POST", "/pos/vietqr", `{"amount":20000}`)
	ref2 := m2["ref"].(string)
	_, _ = e.send(902, "SEVQR "+ref2, 5000)
	if _, st2 := e.api("GET", "/pos/vietqr/"+ref2+"/status", ""); st2["paid"] != false || st2["received"].(float64) != 5000 {
		t.Fatalf("chuyển thiếu: %v", st2)
	}
}
