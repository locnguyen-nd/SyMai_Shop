package printing_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
	"github.com/symaishop/symaishop/internal/printing"
)

type env struct {
	t     *testing.T
	app   *testutil.App
	owner string
	staff string
	order int64
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, app: testutil.NewApp(t)}
	ctx := context.Background()
	mk := func(r auth.Role) string {
		var id int64
		if err := e.app.Pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role) VALUES ($1::citext,$1::text,'x',$2::user_role) RETURNING id`,
			strings.ToLower(string(r)), string(r)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		tok, _, err := e.app.Tokens.Issue(id, r, "s-"+string(r))
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	e.owner, e.staff = mk(auth.RoleOwner), mk(auth.RoleStaff)
	for k, v := range map[string]string{"shop_name": "Sỹ Mai Shop", "shop_address": "12 Nguyễn Huệ", "shop_phone": "0901234567",
		"shop_zalo_url": "https://zalo.me/0901234567", "shop_messenger_url": "https://m.me/symaishop"} {
		if _, err := e.app.Pool.Exec(ctx, `INSERT INTO settings(key,value) VALUES ($1, to_jsonb($2::text)) ON CONFLICT (key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			t.Fatal(err)
		}
	}
	var pid, uid int64
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO products(sku,name,slug,base_unit_name) VALUES ('P1','Sữa bột Dielac','sua-bot','Lon') RETURNING id`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO product_units(product_id,name,factor,is_base,price) VALUES ($1,'Lon',1,true,285000) RETURNING id`, pid).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO orders(code,channel,status,fulfillment,customer_name,customer_phone,shipping_address,subtotal,total,paid_amount)
		VALUES ('SM2612070001','WEB','CONFIRMED','DELIVERY','Trần Thị Bích','0912345678','45 Lê Lợi, Q1',570000,570000,0) RETURNING id`).Scan(&e.order); err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.Pool.Exec(ctx, `INSERT INTO order_items(order_id,product_id,unit_id,product_name,unit_name,factor,qty,unit_price,line_total)
		VALUES ($1,$2,$3,'Sữa bột Dielac','Lon',1,2,285000,570000)`, e.order, pid, uid); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) call(method, path, token, key, body string) (int, []byte, http.Header) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes(), rec.Header()
}

func (e *env) jsonCall(method, path, token, key, body string) (int, map[string]any) {
	e.t.Helper()
	code, b, _ := e.call(method, path, token, key, body)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return code, m
}

// agentWithPrinter tạo agent + máy in NETWORK_AGENT, trả (agentID, token, printerID).
func (e *env) agentWithPrinter(name, host string, def bool) (int, string, int) {
	e.t.Helper()
	code, m := e.jsonCall("POST", "/print/agents", e.owner, "", fmt.Sprintf(`{"name":%q}`, name))
	if code != 201 {
		e.t.Fatalf("create agent %d %v", code, m)
	}
	aid, tok := int(m["id"].(float64)), m["token"].(string)
	code, m = e.jsonCall("POST", "/print/printers", e.owner, "",
		fmt.Sprintf(`{"name":%q,"kind":"NETWORK_AGENT","paper_mm":80,"host":%q,"agent_id":%d,"is_default":%v}`, "Máy "+name, host, aid, def))
	if code != 201 {
		e.t.Fatalf("create printer %d %v", code, m)
	}
	return aid, tok, int(m["id"].(float64))
}

func (e *env) newJob(printer int, key string) (int, map[string]any) {
	body := fmt.Sprintf(`{"doc_type":"RECEIPT","ref_id":%d,"printer_id":%d}`, e.order, printer)
	return e.jsonCall("POST", "/print/jobs", e.staff, key, body)
}

func TestMigrationIdempotent(t *testing.T) {
	e := newEnv(t)
	b, err := readMigration()
	if err != nil {
		t.Fatal(err)
	}
	up := strings.SplitN(strings.SplitN(b, "-- +goose Down", 2)[0], "-- +goose Up", 2)[1]
	up = strings.NewReplacer("-- +goose StatementBegin", "", "-- +goose StatementEnd", "").Replace(up)
	if _, err := e.app.Pool.Exec(context.Background(), up); err != nil {
		t.Fatalf("chạy lại migration 0200 phải an toàn: %v", err)
	}
	var n int
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_type WHERE typname IN ('printer_kind','print_doc_type','print_job_status')`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("types=%d err=%v", n, err)
	}
	if _, err := e.app.Pool.Exec(context.Background(), `INSERT INTO printers(name,kind) VALUES ('rawbt','BLUETOOTH_RAWBT')`); err != nil {
		t.Fatalf("BLUETOOTH_RAWBT: %v", err)
	}
}

func TestReceiptEndpoint(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct{ q, ctype, prefix string }{
		{"paper=80&format=escpos", "application/octet-stream", "\x1b@\x1dv0\x00\x48\x00"},
		{"paper=58&format=escpos", "application/octet-stream", "\x1b@\x1dv0\x00\x30\x00"},
		{"format=png", "image/png", "\x89PNG"},
		{"paper=58&format=pdf", "application/pdf", "%PDF-"},
		{"format=html", "text/html", "<!doctype html>"},
		{"", "application/octet-stream", "\x1b@"},
	} {
		code, b, h := e.call("GET", fmt.Sprintf("/orders/%d/receipt?%s", e.order, c.q), e.staff, "", "")
		if code != 200 || !strings.HasPrefix(h.Get("Content-Type"), c.ctype) || !bytes.HasPrefix(b, []byte(c.prefix)) {
			t.Errorf("%q: code=%d ctype=%s head=%q", c.q, code, h.Get("Content-Type"), b[:min(12, len(b))])
		}
	}
	if code, _, _ := e.call("GET", fmt.Sprintf("/orders/%d/receipt?paper=70", e.order), e.staff, "", ""); code != 422 {
		t.Errorf("paper=70 -> %d", code)
	}
	if code, _, _ := e.call("GET", "/orders/999999/receipt", e.staff, "", ""); code != 404 {
		t.Errorf("missing order -> %d", code)
	}
	if code, _, _ := e.call("GET", fmt.Sprintf("/orders/%d/receipt", e.order), "", "", ""); code != 401 {
		t.Errorf("no token -> %d", code)
	}
}

func TestPrinterCRUDAndAgentToken(t *testing.T) {
	e := newEnv(t)
	aid, tok, p1 := e.agentWithPrinter("quay", "192.168.1.50", true)
	// token chỉ lưu hash
	var hash string
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT token_hash FROM print_agents WHERE id=$1`, aid).Scan(&hash); err != nil || hash == tok || strings.Contains(hash, "pa_") {
		t.Fatalf("token_hash=%q err=%v", hash, err)
	}
	_, _, p2 := e.agentWithPrinter("kho", "192.168.1.51", true) // mặc định mới bỏ mặc định cũ
	code, b, _ := e.call("GET", "/print/printers", e.staff, "", "")
	var ps []map[string]any
	_ = json.Unmarshal(b, &ps)
	if code != 200 || len(ps) != 2 {
		t.Fatalf("list %d %s", code, b)
	}
	defaults := 0
	for _, p := range ps {
		if p["is_default"] == true {
			defaults++
			if int(p["id"].(float64)) != p2 {
				t.Error("default phải là máy mới")
			}
		}
		if p["agent_online"] != false {
			t.Errorf("agent chưa gọi claim phải offline: %v", p["agent_online"])
		}
	}
	if defaults != 1 {
		t.Fatalf("defaults=%d", defaults)
	}
	// validate
	for name, body := range map[string]string{
		"thiếu host":   `{"name":"x","kind":"NETWORK_AGENT","agent_id":1}`,
		"host sai":     `{"name":"x","kind":"NETWORK_AGENT","agent_id":1,"host":"abc"}`,
		"kind sai":     `{"name":"x","kind":"USB"}`,
		"paper sai":    `{"name":"x","kind":"BROWSER","paper_mm":70}`,
		"agent lạ":     `{"name":"x","kind":"NETWORK_AGENT","host":"10.0.0.1","agent_id":9999}`,
		"auto_print x": `{"name":"x","kind":"BROWSER","auto_print":["FOO"]}`,
	} {
		if code, _ := e.jsonCall("POST", "/print/printers", e.owner, "", body); code != 422 {
			t.Errorf("%s -> %d", name, code)
		}
	}
	// STAFF không được sửa
	if code, _ := e.jsonCall("PATCH", fmt.Sprintf("/print/printers/%d", p1), e.staff, "", `{"name":"y"}`); code != 403 {
		t.Errorf("staff patch -> %d", code)
	}
	code, m := e.jsonCall("PATCH", fmt.Sprintf("/print/printers/%d", p1), e.owner, "", `{"name":"Quầy mới","auto_print":["PACKING_SLIP"],"paper_mm":58}`)
	if code != 200 || m["name"] != "Quầy mới" || m["paper_mm"].(float64) != 58 || m["host"] != "192.168.1.50" {
		t.Fatalf("patch %d %v", code, m)
	}
	// máy in Bluetooth: không dùng hàng đợi
	code, m = e.jsonCall("POST", "/print/printers", e.owner, "", `{"name":"BT","kind":"BLUETOOTH_RAWBT","paper_mm":58}`)
	if code != 201 {
		t.Fatal(code, m)
	}
	bt := int(m["id"].(float64))
	if code, _ := e.newJob(bt, uuid.NewString()); code != 422 {
		t.Errorf("job cho BT -> %d", code)
	}
	if code, _, _ := e.call("DELETE", fmt.Sprintf("/print/printers/%d", bt), e.owner, "", ""); code != 204 {
		t.Errorf("delete -> %d", code)
	}
	if code, _, _ := e.call("DELETE", fmt.Sprintf("/print/printers/%d", bt), e.owner, "", ""); code != 404 {
		t.Errorf("delete lần 2 -> %d", code)
	}
	// test page
	code, m = e.jsonCall("POST", fmt.Sprintf("/print/printers/%d/test", p1), e.owner, "", "")
	if code != 202 || m["status"] != "QUEUED" || m["doc_type"] != "RECEIPT" {
		t.Fatalf("test page %d %v", code, m)
	}
	// agent token không gọi được API người dùng và ngược lại
	if code, _ := e.jsonCall("GET", "/print/printers", tok, "", ""); code != 401 {
		t.Errorf("agent token vào /print/printers -> %d", code)
	}
	if code, _ := e.jsonCall("POST", "/agent/print/claim", e.owner, "", ""); code != 401 {
		t.Errorf("JWT vào /agent/print/claim -> %d", code)
	}
}

func TestJobIdempotencyDefaultPrinterAndReplay(t *testing.T) {
	e := newEnv(t)
	_, tok, p := e.agentWithPrinter("quay", "192.168.1.50", true)
	key := uuid.NewString()
	body := fmt.Sprintf(`{"doc_type":"RECEIPT","ref_id":%d,"copies":2}`, e.order) // không printer_id
	var wg sync.WaitGroup
	ids := make([]float64, 5)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, m := e.jsonCall("POST", "/print/jobs", e.staff, key, body)
			if code != 202 {
				t.Errorf("code %d %v", code, m)
				return
			}
			if int(m["printer_id"].(float64)) != p {
				t.Errorf("không dùng máy mặc định: %v", m)
			}
			ids[i] = m["id"].(float64)
		}()
	}
	wg.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("bấm đúp tạo nhiều job: %v", ids)
		}
	}
	var n, size int
	_ = e.app.Pool.QueryRow(context.Background(), `SELECT count(*), max(length(payload)) FROM print_jobs`).Scan(&n, &size)
	if n != 1 {
		t.Fatalf("jobs=%d", n)
	}
	// 2 bản = payload lặp lại
	_, b, _ := e.call("GET", fmt.Sprintf("/orders/%d/receipt?paper=80", e.order), e.staff, "", "")
	if size != 2*len(b) {
		t.Errorf("payload %d != 2*%d", size, len(b))
	}
	// header
	if code, _ := e.jsonCall("POST", "/print/jobs", e.staff, "", body); code != 422 {
		t.Errorf("thiếu key -> %d", code)
	}
	if code, _ := e.jsonCall("POST", "/print/jobs", e.staff, "abc", body); code != 422 {
		t.Errorf("key sai -> %d", code)
	}
	if code, _ := e.jsonCall("POST", "/print/jobs", e.staff, uuid.NewString(), fmt.Sprintf(`{"doc_type":"RECEIPT","ref_id":%d,"copies":9}`, e.order)); code != 422 {
		t.Errorf("copies=9 -> %d", code)
	}
	if code, _ := e.jsonCall("POST", "/print/jobs", e.staff, uuid.NewString(), `{"doc_type":"RECEIPT","ref_id":777777}`); code != 404 {
		t.Errorf("đơn không tồn tại -> %d", code)
	}
	if code, _ := e.jsonCall("POST", "/print/jobs", e.staff, uuid.NewString(), fmt.Sprintf(`{"doc_type":"SHELF_LABEL","ref_id":%d}`, e.order)); code != 422 {
		t.Errorf("SHELF_LABEL chưa hỗ trợ -> %d", code)
	}
	// payload khớp lần render qua endpoint receipt và claim giao đúng payload
	code, raw, _ := e.call("POST", "/agent/print/claim", tok, "", "")
	if code != 200 {
		t.Fatalf("claim %d", code)
	}
	var c map[string]any
	_ = json.Unmarshal(raw, &c)
	pl, _ := base64.StdEncoding.DecodeString(c["payload_b64"].(string))
	if len(pl) != size || c["host"] != "192.168.1.50" || c["port"].(float64) != 9100 {
		t.Errorf("claim payload %d host=%v", len(pl), c["host"])
	}
}

func TestClaimConcurrentOneJobPerAgent(t *testing.T) {
	e := newEnv(t)
	const n = 20
	toks := make([]string, n)
	for i := 0; i < n; i++ {
		_, tok, p := e.agentWithPrinter(fmt.Sprintf("a%d", i), fmt.Sprintf("10.0.0.%d", i+1), i == 0)
		toks[i] = tok
		if code, m := e.newJob(p, uuid.NewString()); code != 202 {
			t.Fatal(code, m)
		}
	}
	// thêm 20 job nữa vào máy in của agent 0: nhiều goroutine cùng agent 0 phải nhận job khác nhau
	_, m := e.jsonCall("GET", "/print/printers", e.owner, "", "")
	_ = m
	var p0 int
	_ = e.app.Pool.QueryRow(context.Background(), `SELECT id FROM printers WHERE is_default`).Scan(&p0)
	for i := 0; i < n-1; i++ {
		if code, m := e.newJob(p0, uuid.NewString()); code != 202 {
			t.Fatal(code, m)
		}
	}
	var mu sync.Mutex
	got := map[float64]int{}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for g := 0; g < n; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			code, raw, _ := e.call("POST", "/agent/print/claim", toks[0], "", "")
			if code != 200 {
				t.Errorf("claim %d", code)
				return
			}
			var c map[string]any
			_ = json.Unmarshal(raw, &c)
			mu.Lock()
			got[c["job_id"].(float64)]++
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()
	if len(got) != n {
		t.Fatalf("20 claim đồng thời phải ra 20 job khác nhau, got %d: %v", len(got), got)
	}
	// 19 agent còn lại: mỗi agent đúng 1 job, agent 0 hết job
	for i := 1; i < n; i++ {
		if code, _, _ := e.call("POST", "/agent/print/claim", toks[i], "", ""); code != 200 {
			t.Errorf("agent %d claim %d", i, code)
		}
	}
	e.app.Pool.Exec(context.Background(), `UPDATE print_jobs SET status='PRINTED'`) //nolint:errcheck
	svc := printing.NewService(e.app.Pool)
	svc.ClaimWait = 100 * time.Millisecond
	svc.PollInterval = 20 * time.Millisecond
	if c, err := svc.Claim(context.Background(), 1); err != nil || c != nil {
		t.Errorf("hết job phải trả nil: %v %v", c, err)
	}
	var st string
	_ = e.app.Pool.QueryRow(context.Background(), `SELECT string_agg(DISTINCT status::text, ',') FROM print_jobs`).Scan(&st)
	if st != "PRINTED" {
		t.Errorf("status=%s", st)
	}
}

func TestClaimLongPollAndHeartbeat(t *testing.T) {
	e := newEnv(t)
	aid, tok, p := e.agentWithPrinter("quay", "192.168.1.50", true)
	svc := printing.NewService(e.app.Pool)
	svc.ClaimWait = 300 * time.Millisecond
	svc.PollInterval = 50 * time.Millisecond
	t0 := time.Now()
	c, err := svc.Claim(context.Background(), aid)
	if err != nil || c != nil || time.Since(t0) < 250*time.Millisecond {
		t.Fatalf("long-poll: %v %v %v", c, err, time.Since(t0))
	}
	var ls *time.Time
	_ = e.app.Pool.QueryRow(context.Background(), `SELECT last_seen_at FROM print_agents WHERE id=$1`, aid).Scan(&ls)
	if ls == nil {
		t.Fatal("last_seen_at chưa cập nhật")
	}
	_, ps := e.jsonCall("GET", "/print/printers", e.owner, "", "")
	_ = ps
	code, b, _ := e.call("GET", "/print/printers", e.owner, "", "")
	var list []map[string]any
	_ = json.Unmarshal(b, &list)
	if code != 200 || list[0]["agent_online"] != true {
		t.Errorf("agent vừa claim phải online: %v", list)
	}
	// job tới giữa chừng được nhận ngay
	svc.ClaimWait = 20 * time.Second
	go func() {
		time.Sleep(200 * time.Millisecond)
		e.newJob(p, uuid.NewString())
	}()
	c, err = svc.Claim(context.Background(), aid)
	if err != nil || c == nil {
		t.Fatalf("claim giữa chừng: %v %v", c, err)
	}
	// offline > 2 phút
	if _, err := e.app.Pool.Exec(context.Background(), `UPDATE print_agents SET last_seen_at = now() - interval '3 minutes'`); err != nil {
		t.Fatal(err)
	}
	_, b, _ = e.call("GET", "/print/printers", e.owner, "", "")
	_ = json.Unmarshal(b, &list)
	if list[0]["agent_online"] != false {
		t.Errorf("agent im > 2 phút phải offline: %v", list[0]["agent_online"])
	}
	// agent khác không báo kết quả job của agent này
	_, tok2, _ := e.agentWithPrinter("kho", "192.168.1.51", false)
	if code, _, _ := e.call("POST", fmt.Sprintf("/agent/print/%d/result", c.JobID), tok2, "", `{"ok":true}`); code != 404 {
		t.Errorf("agent lạ báo kết quả -> %d", code)
	}
	if code, _, _ := e.call("POST", fmt.Sprintf("/agent/print/%d/result", c.JobID), tok, "", `{"ok":true}`); code != 204 {
		t.Errorf("result ok -> %d", code)
	}
	if code, _, _ := e.call("POST", fmt.Sprintf("/agent/print/%d/result", c.JobID), tok, "", `{"ok":false,"error":"x"}`); code != 204 {
		t.Errorf("result lặp -> %d", code)
	}
	j, err := svc.GetJob(context.Background(), c.JobID)
	if err != nil || j.Status != "PRINTED" {
		t.Fatalf("job %v %v", j, err)
	}
	if code, _, _ := e.call("POST", "/agent/print/claim", "pa_sai", "", ""); code != 401 {
		t.Errorf("token sai -> %d", code)
	}
}

func TestRetryBackoffAndFailed(t *testing.T) {
	e := newEnv(t)
	aid, tok, p := e.agentWithPrinter("quay", "192.168.1.50", true)
	_, m := e.newJob(p, uuid.NewString())
	id := int64(m["id"].(float64))
	svc := printing.NewService(e.app.Pool)
	svc.ClaimWait = 0
	ctx := context.Background()
	wantDelay := []int{5, 15, 60}
	for i, d := range wantDelay {
		c, err := svc.Claim(ctx, aid)
		if err != nil || c == nil || c.JobID != id {
			t.Fatalf("lần %d: claim %v %v", i+1, c, err)
		}
		// agent không trả lời: CLAIMED quá 60s -> Reap
		if _, err := e.app.Pool.Exec(ctx, `UPDATE print_jobs SET claimed_at = now() - interval '61 seconds' WHERE id=$1`, id); err != nil {
			t.Fatal(err)
		}
		if n, err := svc.Reap(ctx); err != nil || n != 1 {
			t.Fatalf("reap %d %v", n, err)
		}
		var st string
		var delay float64
		if err := e.app.Pool.QueryRow(ctx, `SELECT status::text, extract(epoch FROM available_at - now()) FROM print_jobs WHERE id=$1`, id).Scan(&st, &delay); err != nil {
			t.Fatal(err)
		}
		if st != "QUEUED" || delay < float64(d)-2 || delay > float64(d)+1 {
			t.Fatalf("lần %d: status=%s delay=%.1f want ~%d", i+1, st, delay, d)
		}
		// chưa tới giờ thì chưa được claim
		if c, _ := svc.Claim(ctx, aid); c != nil {
			t.Fatalf("lần %d: claim trước hạn backoff", i+1)
		}
		_, _ = e.app.Pool.Exec(ctx, `UPDATE print_jobs SET available_at = now() WHERE id=$1`, id)
	}
	// lần thứ 4 cũng timeout -> FAILED
	if c, _ := svc.Claim(ctx, aid); c == nil {
		t.Fatal("claim lần 4")
	}
	_, _ = e.app.Pool.Exec(ctx, `UPDATE print_jobs SET claimed_at = now() - interval '61 seconds' WHERE id=$1`, id)
	if _, err := svc.Reap(ctx); err != nil {
		t.Fatal(err)
	}
	j, _ := svc.GetJob(ctx, id)
	if j.Status != "FAILED" || j.Attempts != 4 || j.Error == nil {
		t.Fatalf("job %+v", j)
	}
	// retry thủ công, dùng lại payload cũ
	var before []byte
	_ = e.app.Pool.QueryRow(ctx, `SELECT payload FROM print_jobs WHERE id=$1`, id).Scan(&before)
	code, m := e.jsonCall("POST", fmt.Sprintf("/print/jobs/%d/retry", id), e.staff, "", "")
	if code != 202 || m["status"] != "QUEUED" || m["attempts"].(float64) != 0 {
		t.Fatalf("retry %d %v", code, m)
	}
	if code, _ := e.jsonCall("POST", fmt.Sprintf("/print/jobs/%d/retry", id), e.staff, "", ""); code != 409 {
		t.Errorf("retry job đang QUEUED -> %d", code)
	}
	if code, _ := e.jsonCall("POST", "/print/jobs/99999/retry", e.staff, "", ""); code != 404 {
		t.Errorf("retry job lạ -> %d", code)
	}
	// agent báo lỗi (máy in tắt): về QUEUED với backoff, lỗi được ghi
	if code, _, _ := e.call("POST", "/agent/print/claim", tok, "", ""); code != 200 {
		t.Fatalf("claim sau retry %d", code)
	}
	if code, _, _ := e.call("POST", fmt.Sprintf("/agent/print/%d/result", id), tok, "", `{"ok":false,"error":"connection refused"}`); code != 204 {
		t.Fatalf("result lỗi %d", code)
	}
	code, m = e.jsonCall("GET", fmt.Sprintf("/print/jobs/%d", id), e.staff, "", "")
	if code != 200 || m["status"] != "QUEUED" || m["error"] != "connection refused" {
		t.Fatalf("sau lỗi %d %v", code, m)
	}
	var after []byte
	_ = e.app.Pool.QueryRow(ctx, `SELECT payload FROM print_jobs WHERE id=$1`, id).Scan(&after)
	if !bytes.Equal(before, after) {
		t.Error("payload phải giữ nguyên để in lại giống hệt")
	}
	if code, _ := e.jsonCall("GET", "/print/jobs/99999", e.staff, "", ""); code != 404 {
		t.Errorf("get job lạ -> %d", code)
	}
}

func TestAutoPrintPackingOnConfirmed(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, _, p1 := e.agentWithPrinter("kho", "192.168.1.60", true)
	_, _, p2 := e.agentWithPrinter("quay", "192.168.1.61", false)
	if code, m := e.jsonCall("PATCH", fmt.Sprintf("/print/printers/%d", p1), e.owner, "", `{"auto_print":["PACKING_SLIP"],"paper_mm":58}`); code != 200 {
		t.Fatal(code, m)
	}
	// TODO(B-10): state machine gọi hook này khi đơn web NEW -> CONFIRMED; ở đây giả lập trong 1 transaction.
	run := func() int {
		tx, err := e.app.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		n, err := printing.AutoPrintPacking(ctx, tx, e.order)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := run(); n != 1 {
		t.Fatalf("tạo %d job, want 1 (chỉ máy kho có auto_print)", n)
	}
	if n := run(); n != 0 {
		t.Fatalf("gọi lại tạo thêm %d job", n)
	}
	var pid int
	var doc string
	var size int
	if err := e.app.Pool.QueryRow(ctx, `SELECT printer_id, doc_type::text, length(payload) FROM print_jobs`).Scan(&pid, &doc, &size); err != nil {
		t.Fatal(err)
	}
	if pid != p1 || doc != "PACKING_SLIP" || size < 1000 || pid == p2 {
		t.Errorf("job: printer=%d doc=%s size=%d", pid, doc, size)
	}
}
