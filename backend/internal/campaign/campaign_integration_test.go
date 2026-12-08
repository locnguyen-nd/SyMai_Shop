package campaign_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/symaishop/symaishop/internal/campaign"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

type env struct {
	t   *testing.T
	app *testutil.App
	tok map[auth.Role]string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, app: testutil.NewApp(t), tok: map[auth.Role]string{}}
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
		e.tok[r] = tok
	}
	return e
}

// call gọi router thật; role rỗng = công khai. Trả status, body object, body thô.
func (e *env) call(role auth.Role, method, path, body string) (int, map[string]any, string) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if role != "" {
		req.Header.Set("Authorization", "Bearer "+e.tok[role])
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m, rec.Body.String()
}

func (e *env) n(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func fid(m map[string]any, k string) int64 { return int64(m[k].(float64)) }

func (e *env) svc() *campaign.Service {
	return campaign.NewService(e.app.Pool, slog.New(slog.NewTextHandler(io.Discard, nil)), campaign.Config{}, nil)
}

// numberCampaign tạo + (tuỳ chọn) kích hoạt chương trình NUMBER với 2 giải (nhất 1 người, nhì 2 người).
func (e *env) numberCampaign(min, max int, activate bool) int64 {
	e.t.Helper()
	body := fmt.Sprintf(`{"kind":"NUMBER","name":"Quay số tháng 1","rules_text":"Thể lệ đầy đủ","starts_at":%q,"ends_at":%q,"number_min":%d,"number_max":%d,"pickup_days":30}`,
		time.Now().Add(-time.Hour).Format(time.RFC3339), time.Now().Add(48*time.Hour).Format(time.RFC3339), min, max)
	c, m, raw := e.call(auth.RoleOwner, "POST", "/admin/campaigns", body)
	if c != 201 {
		e.t.Fatalf("create %d %s", c, raw)
	}
	id := fid(m, "id")
	c, _, raw = e.call(auth.RoleOwner, "PUT", fmt.Sprintf("/admin/campaigns/%d/prizes", id),
		`{"prizes":[{"kind":"PHYSICAL","name":"Giải nhất","rank":1,"winners":1},{"kind":"VOUCHER","name":"Giải nhì","rank":2,"winners":2,"voucher_kind":"AMOUNT","voucher_value":50000}]}`)
	if c != 200 {
		e.t.Fatalf("prizes %d %s", c, raw)
	}
	if activate {
		if c, _, raw = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/activate", id), ""); c != 200 {
			e.t.Fatalf("activate %d %s", c, raw)
		}
	}
	return id
}

func phoneN(i int) string { return fmt.Sprintf("09%08d", 10000000+i) }

func TestActivate_Errors_And_RBAC(t *testing.T) {
	e := newEnv(t)
	body := fmt.Sprintf(`{"kind":"NUMBER","name":"Chưa đủ","starts_at":%q,"ends_at":%q}`,
		time.Now().Add(-time.Hour).Format(time.RFC3339), time.Now().Add(time.Hour).Format(time.RFC3339))
	c, m, raw := e.call(auth.RoleOwner, "POST", "/admin/campaigns", body)
	if c != 201 || m["status"] != "DRAFT" || m["slug"] != "chua-du" {
		t.Fatalf("create %d %s", c, raw)
	}
	id := fid(m, "id")
	// thiếu thể lệ, dải số, giải -> 422 CAMPAIGN_INVALID kèm danh sách lỗi
	c, m, raw = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/activate", id), "")
	if c != 422 || m["code"] != "CAMPAIGN_INVALID" {
		t.Fatalf("activate incomplete %d %s", c, raw)
	}
	errs, _ := m["errors"].([]any)
	if len(errs) < 3 {
		t.Fatalf("expected >=3 errors: %s", raw)
	}
	// STAFF không tạo/sửa/kích hoạt được, nhưng xem được
	if c, _, _ = e.call(auth.RoleStaff, "POST", "/admin/campaigns", body); c != 403 {
		t.Fatalf("staff create %d", c)
	}
	if c, _, _ = e.call(auth.RoleStaff, "POST", fmt.Sprintf("/admin/campaigns/%d/activate", id), ""); c != 403 {
		t.Fatalf("staff activate %d", c)
	}
	if c, _, _ = e.call(auth.RoleStaff, "GET", "/admin/campaigns?kind=NUMBER", ""); c != 200 {
		t.Fatalf("staff list %d", c)
	}
	if c, _, _ = e.call("", "GET", "/admin/campaigns", ""); c != 401 {
		t.Fatalf("anon list %d", c)
	}
	// pause DRAFT -> 409
	if c, _, _ = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/pause", id), ""); c != 409 {
		t.Fatalf("pause draft %d", c)
	}
	// bổ sung đủ điều kiện rồi kích hoạt được
	e.call(auth.RoleOwner, "PATCH", fmt.Sprintf("/admin/campaigns/%d", id), `{"rules_text":"Thể lệ","number_min":1,"number_max":100}`)
	e.call(auth.RoleOwner, "PUT", fmt.Sprintf("/admin/campaigns/%d/prizes", id), `{"prizes":[{"kind":"PHYSICAL","name":"Nhất","rank":1,"winners":1}]}`)
	if c, m, raw = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/activate", id), ""); c != 200 || m["status"] != "ACTIVE" {
		t.Fatalf("activate %d %s", c, raw)
	}
	// ACTIVE: sửa dải số bị chặn, sửa tên được; PUT prizes bị chặn
	if c, _, _ = e.call(auth.RoleOwner, "PATCH", fmt.Sprintf("/admin/campaigns/%d", id), `{"number_max":500}`); c != 409 {
		t.Fatalf("patch active range %d", c)
	}
	if c, _, _ = e.call(auth.RoleOwner, "PATCH", fmt.Sprintf("/admin/campaigns/%d", id), `{"name":"Tên mới"}`); c != 200 {
		t.Fatalf("patch active name %d", c)
	}
	if c, _, _ = e.call(auth.RoleOwner, "PUT", fmt.Sprintf("/admin/campaigns/%d/prizes", id), `{"prizes":[]}`); c != 409 {
		t.Fatalf("put prizes active %d", c)
	}
	// pause -> end
	if c, _, _ = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/pause", id), ""); c != 200 {
		t.Fatalf("pause %d", c)
	}
	if c, _, _ = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/end", id), ""); c != 200 {
		t.Fatalf("end %d", c)
	}
	if c, _, _ = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/activate", id), ""); c != 409 {
		t.Fatalf("activate ended %d", c)
	}
	if n := e.n(`SELECT count(*) FROM audit_logs WHERE entity_type='campaign' AND entity_id=$1`, id); n < 5 {
		t.Fatalf("audit rows=%d", n)
	}
}

func TestTakeNumber_Flow_Validation_Idempotent(t *testing.T) {
	e := newEnv(t)
	id := e.numberCampaign(1, 9999, true)
	path := fmt.Sprintf("/store/campaigns/%d/take-number", id)

	// không đồng ý -> 422; SĐT sai -> 422
	if c, _, raw := e.call("", "POST", path, `{"full_name":"An","phone":"0901234567","consent":false}`); c != 422 {
		t.Fatalf("no consent %d %s", c, raw)
	}
	c, m, raw := e.call("", "POST", path, `{"full_name":"Nguyễn Văn An","phone":"0901234567","consent":true}`)
	if c != 200 || m["already"] != false || len(m["number_text"].(string)) != 4 {
		t.Fatalf("take %d %s", c, raw)
	}
	first := m["number"]
	// cùng SĐT (viết khác) -> số cũ
	c, m, raw = e.call("", "POST", path, `{"full_name":"Khác","phone":"+84 901 234 567","consent":true}`)
	if c != 200 || m["already"] != true || m["number"] != first {
		t.Fatalf("again %d %s", c, raw)
	}
	if n := e.n(`SELECT count(*) FROM campaign_numbers WHERE campaign_id=$1`, id); n != 1 {
		t.Fatalf("rows=%d", n)
	}
	// my-prize: có số, chưa có giải; SĐT lạ -> phản hồi chung (number null)
	c, m, raw = e.call("", "GET", fmt.Sprintf("/store/campaigns/%d/my-prize?phone=0901234567", id), "")
	if c != 200 || m["number"] != first || m["prize"] != nil {
		t.Fatalf("my-prize %d %s", c, raw)
	}
	c, m, _ = e.call("", "GET", fmt.Sprintf("/store/campaigns/%d/my-prize?phone=0911111111", id), "")
	if c != 200 || m["number"] != nil {
		t.Fatalf("my-prize unknown %d %v", c, m)
	}
	// active: lộ giải nhưng không lộ weight/stock/ngân sách
	c, m, raw = e.call("", "GET", "/store/campaigns/active", "")
	items, _ := m["items"].([]any)
	if c != 200 || len(items) != 1 {
		t.Fatalf("active %d %s", c, raw)
	}
	for _, k := range []string{"weight", "stock", "total_budget", "spent_budget", "used"} {
		if strings.Contains(raw, `"`+k+`"`) {
			t.Fatalf("active leaks %s: %s", k, raw)
		}
	}
	// chưa kích hoạt / đã tạm dừng -> 409 CAMPAIGN_NOT_ACTIVE cho SĐT mới
	e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/pause", id), "")
	c, m, _ = e.call("", "POST", path, `{"full_name":"Bình","phone":"0902222222","consent":true}`)
	if c != 409 || m["code"] != "CAMPAIGN_NOT_ACTIVE" {
		t.Fatalf("paused %d %v", c, m)
	}
	// ... nhưng SĐT cũ vẫn xem lại được số
	if c, m, _ = e.call("", "POST", path, `{"full_name":"An","phone":"0901234567","consent":true}`); c != 200 || m["already"] != true {
		t.Fatalf("old phone while paused %d %v", c, m)
	}
	// rate limit 5/IP/10 phút: đã dùng 5 lượt take-number ở trên (kể cả lỗi) -> lượt thứ 6 bị 429 (mọi request httptest cùng IP)
	if c, m, _ = e.call("", "POST", path, `{"full_name":"An","phone":"0901234567","consent":true}`); c != 429 {
		t.Fatalf("expected 429 got %d %v", c, m)
	}
}

func TestTakeNumber_Concurrent20_UniqueNumbers_OnePerPhone(t *testing.T) {
	e := newEnv(t)
	id := e.numberCampaign(1, 100, true)
	svc := e.svc()
	const goroutines = 20
	type res struct {
		phone string
		num   int
		err   error
	}
	out := make(chan res, goroutines*2)
	var wg sync.WaitGroup
	// 20 SĐT khác nhau, mỗi SĐT gọi 2 lần song song (40 request)
	for i := 0; i < goroutines; i++ {
		for rep := 0; rep < 2; rep++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				p := "84" + phoneN(i)[1:]
				r, err := svc.TakeNumber(context.Background(), id, fmt.Sprintf("Khách %d", i), p, "")
				if err != nil {
					out <- res{p, 0, err}
					return
				}
				out <- res{p, r.Number, nil}
			}(i)
		}
	}
	wg.Wait()
	close(out)
	byPhone := map[string]int{}
	used := map[int]string{}
	for r := range out {
		if r.err != nil {
			t.Fatalf("take failed: %v", r.err)
		}
		if prev, ok := byPhone[r.phone]; ok && prev != r.num {
			t.Fatalf("phone %s got 2 numbers %d and %d", r.phone, prev, r.num)
		}
		byPhone[r.phone] = r.num
		if r.num < 1 || r.num > 100 {
			t.Fatalf("number out of range: %d", r.num)
		}
		if owner, ok := used[r.num]; ok && owner != r.phone {
			t.Fatalf("number %d given to %s and %s", r.num, owner, r.phone)
		}
		used[r.num] = r.phone
	}
	if len(byPhone) != goroutines {
		t.Fatalf("phones=%d", len(byPhone))
	}
	if n := e.n(`SELECT count(*) FROM campaign_numbers WHERE campaign_id=$1`, id); n != goroutines {
		t.Fatalf("db rows=%d want %d", n, goroutines)
	}
	if n := e.n(`SELECT count(DISTINCT number) FROM campaign_numbers WHERE campaign_id=$1`, id); n != goroutines {
		t.Fatalf("distinct numbers=%d", n)
	}
}

func TestTakeNumber_Exhausted(t *testing.T) {
	e := newEnv(t)
	id := e.numberCampaign(1, 3, true) // chỉ 3 số
	svc := e.svc()
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, exhausted, other := 0, 0, 0
	nums := map[int]bool{}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r, err := svc.TakeNumber(context.Background(), id, "Khách", "84"+phoneN(i)[1:], "")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
				nums[r.Number] = true
			case strings.Contains(err.Error(), "NUMBERS_EXHAUSTED"):
				exhausted++
			default:
				other++
				t.Errorf("unexpected: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if ok != 3 || exhausted != 5 || other != 0 || len(nums) != 3 {
		t.Fatalf("ok=%d exhausted=%d other=%d nums=%v", ok, exhausted, other, nums)
	}
	// qua HTTP: SĐT mới -> 409 NUMBERS_EXHAUSTED; SĐT đã có số vẫn được số cũ
	path := fmt.Sprintf("/store/campaigns/%d/take-number", id)
	c, m, _ := e.call("", "POST", path, `{"full_name":"Mới","phone":"0933333333","consent":true}`)
	if c != 409 || m["code"] != "NUMBERS_EXHAUSTED" {
		t.Fatalf("exhausted http %d %v", c, m)
	}
}

func TestAnnounce_Winners_Fulfill_Void_Expire(t *testing.T) {
	e := newEnv(t)
	id := e.numberCampaign(1, 50, true)
	svc := e.svc()
	for i := 0; i < 10; i++ {
		if _, err := svc.TakeNumber(context.Background(), id, fmt.Sprintf("Nguyễn Văn %d", i), "84"+phoneN(i)[1:], ""); err != nil {
			t.Fatal(err)
		}
	}
	prizes := map[int]int64{} // rank -> id
	rows, _ := e.app.Pool.Query(context.Background(), `SELECT rank, id FROM campaign_prizes WHERE campaign_id=$1`, id)
	for rows.Next() {
		var r int
		var pid int64
		_ = rows.Scan(&r, &pid)
		prizes[r] = pid
	}
	rows.Close()
	ann := fmt.Sprintf("/admin/campaigns/%d/announce", id)

	// chọn tay: số chưa cấp -> 422 NUMBER_NOT_ISSUED; sai số lượng -> 422
	if c, m, _ := e.call(auth.RoleOwner, "POST", ann, fmt.Sprintf(`{"prize_id":%d,"numbers":[9999]}`, prizes[1])); c != 422 || m["code"] != "NUMBER_NOT_ISSUED" {
		t.Fatalf("not issued %d %v", c, m)
	}
	var issued int
	e.app.Pool.QueryRow(context.Background(), `SELECT number FROM campaign_numbers WHERE campaign_id=$1 ORDER BY id LIMIT 1`, id).Scan(&issued)
	if c, _, _ := e.call(auth.RoleOwner, "POST", ann, fmt.Sprintf(`{"prize_id":%d,"numbers":[%d]}`, prizes[2], issued)); c != 422 {
		t.Fatalf("wrong winner count %d", c)
	}
	// STAFF không công bố được
	if c, _, _ := e.call(auth.RoleStaff, "POST", ann, fmt.Sprintf(`{"prize_id":%d,"numbers":[%d]}`, prizes[1], issued)); c != 403 {
		t.Fatalf("staff announce %d", c)
	}
	// giải nhất: chọn tay
	c, m, raw := e.call(auth.RoleOwner, "POST", ann, fmt.Sprintf(`{"prize_id":%d,"numbers":[%d]}`, prizes[1], issued))
	if c != 200 || m["campaign_announced"] != false {
		t.Fatalf("announce manual %d %s", c, raw)
	}
	if strings.Contains(raw, "91000") {
		t.Fatalf("announce response leaks raw phone: %s", raw)
	}
	// công bố lại cùng giải -> 409 ALREADY_ANNOUNCED
	if c, m, _ = e.call(auth.RoleOwner, "POST", ann, fmt.Sprintf(`{"prize_id":%d,"random":1}`, prizes[1])); c != 409 || m["code"] != "ALREADY_ANNOUNCED" {
		t.Fatalf("re-announce %d %v", c, m)
	}
	// số đã trúng giải khác không thể chọn tay cho giải nhì
	if c, m, _ = e.call(auth.RoleOwner, "POST", ann, fmt.Sprintf(`{"prize_id":%d,"numbers":[%d,%d]}`, prizes[2], issued, issued+100)); c != 409 && c != 422 {
		t.Fatalf("reuse winner %d %v", c, m)
	}
	// giải nhì: random 2 -> không trùng người đã trúng; campaign_announced = true
	c, m, raw = e.call(auth.RoleOwner, "POST", ann, fmt.Sprintf(`{"prize_id":%d,"random":2}`, prizes[2]))
	if c != 200 || m["campaign_announced"] != true {
		t.Fatalf("announce random %d %s", c, raw)
	}
	if n := e.n(`SELECT count(DISTINCT number) FROM campaign_numbers WHERE campaign_id=$1 AND prize_id IS NOT NULL`, id); n != 3 {
		t.Fatalf("winners=%d", n)
	}
	if n := e.n(`SELECT count(*) FROM campaigns WHERE id=$1 AND announced_at IS NOT NULL`, id); n != 1 {
		t.Fatal("announced_at not set")
	}
	if n := e.n(`SELECT used FROM campaign_prizes WHERE id=$1`, prizes[2]); n != 2 {
		t.Fatalf("used=%d", n)
	}
	if n := e.n(`SELECT count(*) FROM audit_logs WHERE action='campaign.announce' AND entity_id=$1`, id); n != 2 {
		t.Fatalf("announce audit=%d", n)
	}

	// winners công khai: che SĐT và tên
	c, m, raw = e.call("", "GET", fmt.Sprintf("/store/campaigns/%d/winners", id), "")
	ws, _ := m["winners"].([]any)
	if c != 200 || m["announced"] != true || len(ws) != 3 {
		t.Fatalf("winners %d %s", c, raw)
	}
	if strings.Contains(raw, "91000") || strings.Contains(raw, "Văn 1") {
		t.Fatalf("winners leaks PII: %s", raw)
	}
	w0 := ws[0].(map[string]any)
	if !strings.Contains(w0["phone_masked"].(string), "****") || w0["rank"].(float64) != 1 {
		t.Fatalf("winner0 %v", w0)
	}
	// my-prize của người trúng
	var wp string
	e.app.Pool.QueryRow(context.Background(), `SELECT phone FROM campaign_numbers WHERE campaign_id=$1 AND number=$2`, id, issued).Scan(&wp)
	c, m, raw = e.call("", "GET", fmt.Sprintf("/store/campaigns/%d/my-prize?phone=0%s", id, wp[2:]), "")
	if c != 200 || m["state"] != "PENDING_PICKUP" || m["prize"] == nil {
		t.Fatalf("my-prize winner %d %s", c, raw)
	}

	// lookup + trao giải (STAFF được)
	c, m, raw = e.call(auth.RoleStaff, "POST", "/admin/prizes/lookup", fmt.Sprintf(`{"number":%d,"phone":"0%s"}`, issued, wp[2:]))
	items, _ := m["items"].([]any)
	if c != 200 || len(items) != 1 {
		t.Fatalf("lookup %d %s", c, raw)
	}
	it := items[0].(map[string]any)
	if it["state"] != "PENDING_PICKUP" || it["kind"] != "number" {
		t.Fatalf("lookup item %v", it)
	}
	nid := int64(it["id"].(float64))
	// lookup thiếu SĐT -> 422; sai SĐT -> 404
	if c, _, _ = e.call(auth.RoleStaff, "POST", "/admin/prizes/lookup", fmt.Sprintf(`{"number":%d}`, issued)); c != 422 {
		t.Fatalf("lookup no phone %d", c)
	}
	if c, _, _ = e.call(auth.RoleStaff, "POST", "/admin/prizes/lookup", fmt.Sprintf(`{"number":%d,"phone":"0988888888"}`, issued)); c != 404 {
		t.Fatalf("lookup wrong phone %d", c)
	}
	ful := fmt.Sprintf("/admin/prizes/number/%d/fulfill", nid)
	if c, m, raw = e.call(auth.RoleStaff, "POST", ful, ""); c != 200 || m["state"] != "FULFILLED" {
		t.Fatalf("fulfill %d %s", c, raw)
	}
	if c, _, _ = e.call(auth.RoleStaff, "POST", ful, ""); c != 409 {
		t.Fatalf("double fulfill %d", c)
	}
	if n := e.n(`SELECT count(*) FROM campaign_numbers WHERE id=$1 AND fulfilled_by IS NOT NULL AND fulfilled_at IS NOT NULL`, nid); n != 1 {
		t.Fatal("fulfilled_by not recorded")
	}
	if n := e.n(`SELECT count(*) FROM audit_logs WHERE action='campaign.prize.fulfill' AND entity_id=$1`, nid); n != 1 {
		t.Fatal("fulfill audit missing")
	}
	if c, _, _ = e.call(auth.RoleStaff, "POST", fmt.Sprintf("/admin/prizes/number/%d/void", nid), ""); c != 409 {
		t.Fatalf("void fulfilled %d", c)
	}

	// hết hạn nhận: tua đồng hồ 31 ngày -> job chuyển PENDING_PICKUP -> EXPIRED, trao giải bị chặn
	svc.Now = func() time.Time { return time.Now().Add(31 * 24 * time.Hour) }
	n, err := svc.ExpirePickups(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("expire n=%d err=%v", n, err)
	}
	if k := e.n(`SELECT count(*) FROM campaign_numbers WHERE campaign_id=$1 AND state='EXPIRED'`, id); k != 2 {
		t.Fatalf("expired=%d", k)
	}
	var otherID int64
	e.app.Pool.QueryRow(context.Background(), `SELECT id FROM campaign_numbers WHERE campaign_id=$1 AND state='EXPIRED' LIMIT 1`, id).Scan(&otherID)
	if c, m, _ = e.call(auth.RoleStaff, "POST", fmt.Sprintf("/admin/prizes/number/%d/fulfill", otherID), ""); c != 409 || m["code"] != "PRIZE_EXPIRED" {
		t.Fatalf("fulfill expired %d %v", c, m)
	}
	// void giải hết hạn được; kind lạ -> 404
	if c, m, _ = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/prizes/number/%d/void", otherID), `{"reason":"gian lận"}`); c != 200 || m["state"] != "VOID" {
		t.Fatalf("void %d %v", c, m)
	}
	if c, _, _ = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/prizes/xyz/%d/void", otherID), ""); c != 404 {
		t.Fatalf("bad kind %d", c)
	}
	// winners công khai không còn người bị void
	_, m, _ = e.call("", "GET", fmt.Sprintf("/store/campaigns/%d/winners", id), "")
	if ws, _ = m["winners"].([]any); len(ws) != 2 {
		t.Fatalf("winners after void=%d", len(ws))
	}
}

func TestAdmin_NumbersList_Search_CSV(t *testing.T) {
	e := newEnv(t)
	id := e.numberCampaign(1, 99, true)
	svc := e.svc()
	for i := 0; i < 5; i++ {
		name := fmt.Sprintf("Khách %d", i)
		if i == 0 {
			name = "=HYPERLINK(\"x\")"
		}
		if _, err := svc.TakeNumber(context.Background(), id, name, "84"+phoneN(i)[1:], ""); err != nil {
			t.Fatal(err)
		}
	}
	c, m, raw := e.call(auth.RoleStaff, "GET", fmt.Sprintf("/admin/campaigns/%d/numbers?limit=2", id), "")
	items, _ := m["items"].([]any)
	if c != 200 || len(items) != 2 || m["next_cursor"] == nil {
		t.Fatalf("page1 %d %s", c, raw)
	}
	cur := m["next_cursor"].(string)
	c, m, _ = e.call(auth.RoleStaff, "GET", fmt.Sprintf("/admin/campaigns/%d/numbers?limit=10&cursor=%s", id, cur), "")
	if items, _ = m["items"].([]any); c != 200 || len(items) != 3 || m["next_cursor"] != nil {
		t.Fatalf("page2 %d %v", c, m)
	}
	c, m, _ = e.call(auth.RoleStaff, "GET", fmt.Sprintf("/admin/campaigns/%d/numbers?search=0%s", id, phoneN(2)[1:]), "")
	if items, _ = m["items"].([]any); c != 200 || len(items) != 1 {
		t.Fatalf("search phone %d %v", c, m)
	}
	// CSV: chỉ OWNER, có BOM, công thức bị vô hiệu
	if c, _, _ = e.call(auth.RoleStaff, "GET", fmt.Sprintf("/admin/campaigns/%d/numbers.csv", id), ""); c != 403 {
		t.Fatalf("staff csv %d", c)
	}
	c, _, raw = e.call(auth.RoleOwner, "GET", fmt.Sprintf("/admin/campaigns/%d/numbers.csv", id), "")
	if c != 200 || !strings.HasPrefix(raw, "\xef\xbb\xbfnumber,full_name") || strings.Count(raw, "\n") != 6 || !strings.Contains(raw, "'=HYPERLINK") {
		t.Fatalf("csv %d %q", c, raw)
	}
	// stats
	c, m, raw = e.call(auth.RoleOwner, "GET", fmt.Sprintf("/admin/campaigns/%d/stats", id), "")
	if c != 200 || m["numbers_issued"].(float64) != 5 || m["numbers_remaining"].(float64) != 94 {
		t.Fatalf("stats %d %s", c, raw)
	}
}

func TestPrizes_Replace_InUse(t *testing.T) {
	e := newEnv(t)
	id := e.numberCampaign(1, 20, false)
	_, m, _ := e.call(auth.RoleOwner, "GET", fmt.Sprintf("/admin/campaigns/%d", id), "")
	ps := m["prizes"].([]any)
	if len(ps) != 2 {
		t.Fatalf("prizes=%d", len(ps))
	}
	p1 := fid(ps[0].(map[string]any), "id")
	// giữ giải 1 (đổi tên), bỏ giải 2, thêm giải mới
	body := fmt.Sprintf(`{"prizes":[{"id":%d,"kind":"PHYSICAL","name":"Nhất (đổi)","rank":1,"winners":1},{"kind":"POINTS","name":"Điểm","rank":3,"winners":5,"points":100}]}`, p1)
	c, m, raw := e.call(auth.RoleOwner, "PUT", fmt.Sprintf("/admin/campaigns/%d/prizes", id), body)
	if ps, _ = m["prizes"].([]any); c != 200 || len(ps) != 2 || fid(ps[0].(map[string]any), "id") != p1 {
		t.Fatalf("replace %d %s", c, raw)
	}
	// xác thực lỗi: trùng hạng
	if c, _, _ = e.call(auth.RoleOwner, "PUT", fmt.Sprintf("/admin/campaigns/%d/prizes", id), `{"prizes":[{"kind":"PHYSICAL","name":"A","rank":1,"winners":1},{"kind":"PHYSICAL","name":"B","rank":1,"winners":1}]}`); c != 422 {
		t.Fatalf("dup rank %d", c)
	}
	// giải đã có người trúng thì không xóa được
	e.exec(`UPDATE campaigns SET status='PAUSED' WHERE id=$1`, id)
	e.exec(`INSERT INTO campaign_numbers (campaign_id, number, full_name, phone, consent_at, prize_id, state) VALUES ($1,5,'A','84900000001',now(),$2,'PENDING_PICKUP')`, id, p1)
	c, m, _ = e.call(auth.RoleOwner, "PUT", fmt.Sprintf("/admin/campaigns/%d/prizes", id), `{"prizes":[]}`)
	if c != 409 || m["code"] != "PRIZE_IN_USE" {
		t.Fatalf("remove used prize %d %v", c, m)
	}
}
