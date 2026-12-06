package auth_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
	"github.com/symaishop/symaishop/migrations"
)

const pw = "matkhau-dung-123"

type tenv struct {
	t    *testing.T
	app  *testutil.App
	ownT string // access token OWNER
	stfT string // access token STAFF
	ownI int64
	stfI int64
}

func (e *tenv) call(tok, method, path, body string, hdr ...string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *tenv) seed(username, role string) int64 {
	e.t.Helper()
	h, err := auth.HashPassword(pw)
	if err != nil {
		e.t.Fatal(err)
	}
	var id int64
	if err := e.app.Pool.QueryRow(context.Background(),
		`INSERT INTO users (username, full_name, password_hash, role) VALUES ($1::citext,$1::text,$2,$3::user_role) RETURNING id`,
		username, h, role).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *tenv) login(username string) string {
	e.t.Helper()
	code, m := e.call("", "POST", "/auth/login", `{"username":"`+username+`","password":"`+pw+`"}`)
	if code != 200 {
		e.t.Fatalf("login %s: %d %v", username, code, m)
	}
	return m["access_token"].(string)
}

func newTEnv(t *testing.T) *tenv {
	t.Helper()
	e := &tenv{t: t, app: testutil.NewApp(t)}
	e.ownI = e.seed("chu", "OWNER")
	e.stfI = e.seed("lan", "STAFF")
	e.ownT = e.login("chu")
	e.stfT = e.login("lan")
	return e
}

func (e *tenv) registerDevice() string {
	e.t.Helper()
	code, m := e.call(e.ownT, "POST", "/auth/devices", `{"name":"Máy quầy"}`)
	if code != 201 || m["device_token"] == "" {
		e.t.Fatalf("register device: %d %v", code, m)
	}
	return m["device_token"].(string)
}

func (e *tenv) setPIN(id int64, pin string) {
	e.t.Helper()
	if code, m := e.call(e.ownT, "PUT", "/users/"+itoa(id)+"/pin", `{"pin":"`+pin+`"}`); code != 204 {
		e.t.Fatalf("set pin: %d %v", code, m)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func code(m map[string]any) string { s, _ := m["code"].(string); return s }

// AC1: migrate từ schema cũ (đến 0130) -> map role; chạy lại không đổi; enum chỉ còn OWNER, STAFF.
func TestAC1_MigrationMapsRoles(t *testing.T) {
	ctx := context.Background()
	pool, url := testutil.NewDB(t, false)
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 130); err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"OWNER", "MANAGER", "CASHIER", "WAREHOUSE"} {
		if _, err := pool.Exec(ctx, `INSERT INTO users (username, full_name, password_hash, role) VALUES ($1::citext,$1::text,'x',$2::user_role)`, strings.ToLower(r), r); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"owner": "OWNER", "manager": "OWNER", "cashier": "STAFF", "warehouse": "STAFF"}
	for u, r := range want {
		var got string
		if err := pool.QueryRow(ctx, `SELECT role::text FROM users WHERE username=$1`, u).Scan(&got); err != nil || got != r {
			t.Errorf("%s: got %q want %q (%v)", u, got, r, err)
		}
	}
	assertEnum(t, pool)
	// chạy lại: goose không còn gì; và thân SQL của 0140/0141 chạy lại trực tiếp không lỗi/không đổi dữ liệu.
	if res, err := p.Up(ctx); err != nil || len(res) != 0 {
		t.Fatalf("second up: %d %v", len(res), err)
	}
	for _, f := range []string{"0140_roles_owner_staff.sql", "0141_user_devices_settings.sql"} {
		b, err := migrations.FS.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		up := strings.SplitN(string(b), "-- +goose Down", 2)[0]
		if _, err := pool.Exec(ctx, up); err != nil {
			t.Fatalf("rerun %s: %v", f, err)
		}
	}
	assertEnum(t, pool)
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM settings WHERE key IN ('staff_max_discount_pct','return_window_days','pin_max_attempts','pin_lock_minutes')`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("settings seeded n=%d err=%v", n, err)
	}
}

func assertEnum(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	var labels string
	if err := pool.QueryRow(context.Background(),
		`SELECT string_agg(enumlabel, ',' ORDER BY enumsortorder) FROM pg_enum e JOIN pg_type t ON t.oid=e.enumtypid WHERE t.typname='user_role'`).Scan(&labels); err != nil || labels != "OWNER,STAFF" {
		t.Fatalf("enum labels=%q err=%v", labels, err)
	}
}

// AC2 + AC3: thiết bị tin cậy, đăng nhập PIN, khóa 5 lần.
func TestAC2_AC3_PinLoginAndLock(t *testing.T) {
	e := newTEnv(t)
	ctx := context.Background()

	// STAFF không đăng ký được thiết bị; chưa có token thì staff-list/pin 403.
	if c, _ := e.call(e.stfT, "POST", "/auth/devices", `{"name":"x"}`); c != 403 {
		t.Fatalf("staff register device: %d", c)
	}
	if c, _ := e.call("", "GET", "/auth/pin/staff-list", ""); c != 403 {
		t.Fatalf("staff-list without token: %d", c)
	}
	e.setPIN(e.stfI, "1234")
	var hash string
	if err := e.app.Pool.QueryRow(ctx, `SELECT pin_hash FROM users WHERE id=$1`, e.stfI).Scan(&hash); err != nil || !strings.HasPrefix(hash, "$2") || strings.Contains(hash, "1234") {
		t.Fatalf("pin must be bcrypt hash: %q %v", hash, err)
	}
	pinBody := func(tok, pin string) string {
		return `{"user_id":` + itoa(e.stfI) + `,"pin":"` + pin + `","device_token":"` + tok + `"}`
	}
	if c, m := e.call("", "POST", "/auth/pin", pinBody("", "1234")); c != 403 {
		t.Fatalf("no device token: %d %v", c, m)
	}
	if c, _ := e.call("", "POST", "/auth/pin", pinBody("bogus", "1234")); c != 403 {
		t.Fatalf("bogus device token: %d", c)
	}

	dev := e.registerDevice()
	if c, m := e.call("", "GET", "/auth/pin/staff-list", "", "X-Device-Token", dev); c != 200 {
		t.Fatalf("staff-list: %d %v", c, m)
	}
	req := httptest.NewRequest("GET", "/v1/auth/pin/staff-list", nil)
	req.Header.Set("X-Device-Token", dev)
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var list []map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list) != 1 || list[0]["full_name"] != "lan" {
		t.Fatalf("staff list: %s", rec.Body.String())
	}

	// đúng PIN -> token role STAFF
	c, m := e.call("", "POST", "/auth/pin", pinBody(dev, "1234"))
	if c != 200 || m["access_token"] == nil || m["user"].(map[string]any)["role"] != "STAFF" {
		t.Fatalf("pin login: %d %v", c, m)
	}
	// PIN của OWNER không đăng nhập qua /auth/pin
	e.setPIN(e.ownI, "654321")
	if c, _ := e.call("", "POST", "/auth/pin", `{"user_id":`+itoa(e.ownI)+`,"pin":"654321","device_token":"`+dev+`"}`); c != 401 {
		t.Fatalf("owner pin login: %d", c)
	}
	// định dạng PIN
	if c, _ := e.call("", "POST", "/auth/pin", pinBody(dev, "12")); c != 422 {
		t.Fatalf("short pin: %d", c)
	}

	// ngưỡng đọc từ settings: hạ còn 3 lần
	if c, m := e.call(e.ownT, "PUT", "/settings/pin_max_attempts", `{"value":3}`); c != 200 {
		t.Fatalf("set pin_max_attempts: %d %v", c, m)
	}
	for i := 1; i <= 2; i++ {
		if c, _ := e.call("", "POST", "/auth/pin", pinBody(dev, "0000")); c != 401 {
			t.Fatalf("wrong #%d: %d", i, c)
		}
	}
	c, m = e.call("", "POST", "/auth/pin", pinBody(dev, "0000"))
	if c != 423 || code(m) != "LOCKED" {
		t.Fatalf("3rd wrong must lock: %d %v", c, m)
	}
	// đang khóa: PIN đúng vẫn 423
	if c, _ := e.call("", "POST", "/auth/pin", pinBody(dev, "1234")); c != 423 {
		t.Fatalf("correct pin while locked: %d", c)
	}
	var mins float64
	if err := e.app.Pool.QueryRow(ctx, `SELECT extract(epoch FROM pin_locked_until-now())/60 FROM users WHERE id=$1`, e.stfI).Scan(&mins); err != nil || mins < 14 || mins > 15.1 {
		t.Fatalf("lock minutes=%v err=%v", mins, err)
	}
	// hết khóa -> vào được
	if _, err := e.app.Pool.Exec(ctx, `UPDATE users SET pin_locked_until=now()-interval '1 second' WHERE id=$1`, e.stfI); err != nil {
		t.Fatal(err)
	}
	if c, m := e.call("", "POST", "/auth/pin", pinBody(dev, "1234")); c != 200 {
		t.Fatalf("after lock expiry: %d %v", c, m)
	}
	// thu hồi thiết bị -> 403
	_, lm := e.call(e.ownT, "GET", "/auth/devices", "")
	_ = lm
	if c, _ := e.call(e.ownT, "DELETE", "/auth/devices/1", ""); c != 204 {
		t.Fatalf("revoke: %d", c)
	}
	if c, _ := e.call("", "POST", "/auth/pin", pinBody(dev, "1234")); c != 403 {
		t.Fatalf("revoked device: %d", c)
	}
	if c, _ := e.call(e.ownT, "DELETE", "/auth/devices/999", ""); c != 404 {
		t.Fatalf("revoke unknown: %d", c)
	}
}

// AC4: verify-pin chỉ cấp approval_token cho PIN của OWNER.
func TestAC4_VerifyPin(t *testing.T) {
	e := newTEnv(t)
	ctx := context.Background()
	e.setPIN(e.stfI, "1111")
	e.setPIN(e.ownI, "909090")

	c, m := e.call(e.stfT, "POST", "/auth/verify-pin", `{"pin":"909090","action":"DISCOUNT_OVER_LIMIT"}`)
	tok, _ := m["approval_token"].(string)
	if c != 200 || tok == "" {
		t.Fatalf("owner pin: %d %v", c, m)
	}
	var approver int64
	var action string
	if err := e.app.Pool.QueryRow(ctx, `SELECT approver_id, action FROM approval_tokens WHERE used_at IS NULL AND expires_at > now() + interval '1 minute'`).Scan(&approver, &action); err != nil || approver != e.ownI || action != "DISCOUNT_OVER_LIMIT" {
		t.Fatalf("approval row: %d %s %v", approver, action, err)
	}
	var n int
	_ = e.app.Pool.QueryRow(ctx, `SELECT count(*) FROM approval_tokens WHERE token_hash=$1`, tok).Scan(&n)
	if n != 0 {
		t.Fatal("raw token must not be stored")
	}
	// PIN của chính STAFF không cấp được
	if c, m := e.call(e.stfT, "POST", "/auth/verify-pin", `{"pin":"1111","action":"DEBT_OVER_LIMIT"}`); c != 403 || m["approval_token"] != nil {
		t.Fatalf("staff pin: %d %v", c, m)
	}
	if c, _ := e.call(e.stfT, "POST", "/auth/verify-pin", `{"pin":"909090","action":"NOPE"}`); c != 422 {
		t.Fatalf("bad action: %d", c)
	}
	if c, _ := e.call("", "POST", "/auth/verify-pin", `{"pin":"909090","action":"DEBT_OVER_LIMIT"}`); c != 401 {
		t.Fatalf("anon: %d", c)
	}
	// đoán sai 4 lần nữa (đã sai 1) -> lần thứ 5 khóa người gọi, OWNER không bị khóa
	for i := 0; i < 3; i++ {
		e.call(e.stfT, "POST", "/auth/verify-pin", `{"pin":"000000","action":"DEBT_OVER_LIMIT"}`)
	}
	if c, _ := e.call(e.stfT, "POST", "/auth/verify-pin", `{"pin":"000000","action":"DEBT_OVER_LIMIT"}`); c != 423 {
		t.Fatalf("5th wrong must lock caller: %d", c)
	}
	if c, _ := e.call(e.stfT, "POST", "/auth/verify-pin", `{"pin":"909090","action":"DEBT_OVER_LIMIT"}`); c != 423 {
		t.Fatalf("locked caller: %d", c)
	}
	if c, _ := e.call(e.ownT, "POST", "/auth/verify-pin", `{"pin":"909090","action":"DEBT_OVER_LIMIT"}`); c != 200 {
		t.Fatalf("owner not locked: %d", c)
	}
}

// AC5: STAFF bị 403 ở từng nhóm của ma trận quyền; OWNER sửa settings có audit.
func TestAC5_StaffForbiddenMatrix(t *testing.T) {
	e := newTEnv(t)
	forbidden := []struct{ method, path, body string }{
		{"GET", "/settings", ""},
		{"PUT", "/settings/staff_max_discount_pct", `{"value":50}`},
		{"POST", "/products", `{}`},
		{"PUT", "/products/1", `{}`},
		{"POST", "/brands", `{"name":"x"}`},
		{"POST", "/categories", `{"name":"x"}`},
		{"POST", "/inventory/adjustments/1/complete", ``},
		{"GET", "/auth/devices", ``},
		{"POST", "/auth/devices", `{"name":"x"}`},
		{"PUT", "/users/" + itoa(e.ownI) + "/pin", `{"pin":"1234"}`},
	}
	for _, c := range forbidden {
		if code, m := e.call(e.stfT, c.method, c.path, c.body); code != 403 {
			t.Errorf("STAFF %s %s: %d %v", c.method, c.path, code, m)
		}
	}
	// OWNER sửa settings: hợp lệ + audit; ngoài khoảng/khóa lạ bị từ chối
	if c, m := e.call(e.ownT, "PUT", "/settings/staff_max_discount_pct", `{"value":10}`); c != 200 || m["staff_max_discount_pct"] != float64(10) {
		t.Fatalf("owner put: %d %v", c, m)
	}
	if c, _ := e.call(e.ownT, "PUT", "/settings/staff_max_discount_pct", `{"value":101}`); c != 422 {
		t.Fatalf("out of range: %d", c)
	}
	if c, _ := e.call(e.ownT, "PUT", "/settings/unknown_key", `{"value":1}`); c != 404 {
		t.Fatalf("unknown key: %d", c)
	}
	var n int
	if err := e.app.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_logs WHERE action='settings.update' AND user_id=$1 AND before->>'staff_max_discount_pct'='5' AND after->>'staff_max_discount_pct'='10'`, e.ownI).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows=%d err=%v", n, err)
	}
	// STAFF tự đổi PIN cần mật khẩu đúng; đổi PIN người khác bị chặn
	if c, _ := e.call(e.stfT, "PUT", "/users/"+itoa(e.stfI)+"/pin", `{"pin":"2222"}`); c != 422 {
		t.Fatalf("self pin without password: %d", c)
	}
	if c, _ := e.call(e.stfT, "PUT", "/users/"+itoa(e.stfI)+"/pin", `{"pin":"2222","password":"`+pw+`"}`); c != 204 {
		t.Fatalf("self pin with password: %d", c)
	}
}

// AC7: /me/home theo role + số đếm; /me/preferences lưu/đọc.
func TestAC7_HomeAndPreferences(t *testing.T) {
	e := newTEnv(t)
	ctx := context.Background()
	if _, err := e.app.Pool.Exec(ctx,
		`INSERT INTO orders (code, channel, status, fulfillment, subtotal, total) VALUES ('W1','WEB','NEW','PICKUP',100,100),('W2','WEB','NEW','PICKUP',100,100),('P1','POS','NEW','IN_STORE',100,100)`); err != nil {
		t.Fatal(err)
	}
	tiles := func(tok string) map[string]float64 {
		c, m := e.call(tok, "GET", "/me/home", "")
		if c != 200 {
			t.Fatalf("home: %d %v", c, m)
		}
		out := map[string]float64{}
		for _, x := range m["tiles"].([]any) {
			tl := x.(map[string]any)
			out[tl["key"].(string)] = tl["badge"].(float64)
		}
		return out
	}
	st, ow := tiles(e.stfT), tiles(e.ownT)
	for _, k := range []string{"POS", "RECEIVE", "STOCKTAKE", "WEB_ORDERS", "NEAR_EXPIRY"} {
		if _, ok := st[k]; !ok {
			t.Errorf("staff missing tile %s", k)
		}
	}
	if st["WEB_ORDERS"] != 2 {
		t.Errorf("web badge=%v", st["WEB_ORDERS"])
	}
	for _, k := range []string{"REPORTS", "CASHBOOK", "SETTINGS"} {
		if _, ok := st[k]; ok {
			t.Errorf("staff must not see %s", k)
		}
		if _, ok := ow[k]; !ok {
			t.Errorf("owner missing %s", k)
		}
	}

	c, m := e.call(e.stfT, "GET", "/me/preferences", "")
	if c != 200 || m["default_screen"] != "HOME" {
		t.Fatalf("prefs default: %d %v", c, m)
	}
	if c, m := e.call(e.stfT, "PATCH", "/me/preferences", `{"default_screen":"POS"}`); c != 200 || m["default_screen"] != "POS" {
		t.Fatalf("patch: %d %v", c, m)
	}
	if _, m := e.call(e.stfT, "GET", "/me/home", ""); m["default_screen"] != "POS" {
		t.Fatalf("home default_screen: %v", m)
	}
	if c, _ := e.call(e.stfT, "PATCH", "/me/preferences", `{"default_screen":"DASHBOARD"}`); c != 422 {
		t.Fatalf("staff dashboard: %d", c)
	}
	if c, _ := e.call(e.stfT, "PATCH", "/me/preferences", `{"default_screen":"NOPE"}`); c != 422 {
		t.Fatalf("invalid screen: %d", c)
	}
	if c, _ := e.call(e.ownT, "PATCH", "/me/preferences", `{"default_screen":"DASHBOARD"}`); c != 200 {
		t.Fatalf("owner dashboard: %d", c)
	}
	if c, _ := e.call("", "GET", "/me/home", ""); c != http.StatusUnauthorized {
		t.Fatalf("anon home: %d", c)
	}
}
