package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

func do(t *testing.T, h http.Handler, method, path, body string, hdr map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func problemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != httpx.ContentTypeProblem {
		t.Fatalf("content-type=%q body=%s", ct, rec.Body.String())
	}
	var p httpx.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.Status != rec.Code || p.Type == "" || p.Title == "" {
		t.Fatalf("bad problem %+v", p)
	}
	return p.Code
}

func seedUser(t *testing.T, app *testutil.App, username, password, role string) {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Pool.Exec(context.Background(),
		`INSERT INTO users (username, full_name, password_hash, role) VALUES ($1,$2,$3,$4::user_role)`, username, username, hash, role); err != nil {
		t.Fatal(err)
	}
}

type loginResp struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	User        struct {
		Username string `json:"username"`
		Role     string `json:"role"`
	} `json:"user"`
}

func login(t *testing.T, app *testutil.App, user, pw string) (loginResp, *http.Cookie) {
	t.Helper()
	rec := do(t, app.Router, "POST", "/v1/auth/login", `{"username":"`+user+`","password":"`+pw+`"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
	var lr loginResp
	if err := json.Unmarshal(rec.Body.Bytes(), &lr); err != nil {
		t.Fatal(err)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.RefreshCookieName {
			return lr, c
		}
	}
	t.Fatal("no refresh cookie")
	return lr, nil
}

func TestHealth(t *testing.T) {
	app := testutil.NewApp(t)
	if rec := do(t, app.Router, "GET", "/healthz", "", nil); rec.Code != 200 {
		t.Fatalf("healthz %d", rec.Code)
	}
	if rec := do(t, app.Router, "GET", "/readyz", "", nil); rec.Code != 200 {
		t.Fatalf("readyz %d", rec.Code)
	}
	if rec := do(t, app.Router, "GET", "/nope", "", nil); rec.Code != 404 || problemCode(t, rec) != "NOT_FOUND" {
		t.Fatalf("404 %d", rec.Code)
	}
	if rec := do(t, app.Router, "DELETE", "/healthz", "", nil); rec.Code != 405 {
		t.Fatalf("405 got %d", rec.Code)
	}
}

func TestReadyzFailsWhenDBDown(t *testing.T) {
	app := testutil.NewApp(t)
	app.Pool.Close()
	rec := do(t, app.Router, "GET", "/readyz", "", nil)
	if rec.Code != 503 {
		t.Fatalf("readyz with closed pool: %d", rec.Code)
	}
	problemCode(t, rec)
	if rec := do(t, app.Router, "GET", "/healthz", "", nil); rec.Code != 200 {
		t.Fatalf("healthz must stay 200: %d", rec.Code)
	}
}

func TestLoginRefreshLogout(t *testing.T) {
	app := testutil.NewApp(t)
	seedUser(t, app, "chu", "matkhau-dung-123", "OWNER")

	// sai mật khẩu / user không tồn tại / thiếu field
	for _, body := range []string{`{"username":"chu","password":"sai"}`, `{"username":"khong-co","password":"x"}`} {
		rec := do(t, app.Router, "POST", "/v1/auth/login", body, nil)
		if rec.Code != 401 || problemCode(t, rec) != "UNAUTHORIZED" {
			t.Fatalf("bad login: %d %s", rec.Code, rec.Body.String())
		}
	}
	if rec := do(t, app.Router, "POST", "/v1/auth/login", `{"username":""}`, nil); rec.Code != 422 || problemCode(t, rec) != "VALIDATION_ERROR" {
		t.Fatalf("validation: %d", rec.Code)
	}

	// đăng nhập đúng (username CITEXT: không phân biệt hoa thường)
	lr, cookie := login(t, app, "CHU", "matkhau-dung-123")
	if lr.ExpiresIn != 900 || lr.User.Role != "OWNER" || lr.AccessToken == "" {
		t.Fatalf("login resp %+v", lr)
	}
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie flags %+v", cookie)
	}
	claims, err := app.Tokens.Parse(lr.AccessToken)
	if err != nil || claims.Role != auth.RoleOwner {
		t.Fatalf("claims %+v err=%v", claims, err)
	}
	if d := time.Until(claims.ExpiresAt.Time); d > 15*time.Minute || d < 14*time.Minute {
		t.Fatalf("access ttl %v", d)
	}
	// hash bcrypt cost 12 trong DB, không lưu refresh token thô
	var pwHash, refreshHash string
	_ = app.Pool.QueryRow(context.Background(), `SELECT password_hash FROM users WHERE username='chu'`).Scan(&pwHash)
	_ = app.Pool.QueryRow(context.Background(), `SELECT refresh_hash FROM sessions LIMIT 1`).Scan(&refreshHash)
	if !strings.HasPrefix(pwHash, "$2a$12$") {
		t.Fatalf("password hash prefix %q", pwHash[:7])
	}
	if strings.Contains(cookie.Value, refreshHash) || len(refreshHash) != 64 {
		t.Fatal("refresh token must be stored hashed")
	}

	// refresh
	rec := do(t, app.Router, "POST", "/v1/auth/refresh", "", nil, cookie)
	if rec.Code != 200 {
		t.Fatalf("refresh %d %s", rec.Code, rec.Body.String())
	}
	var rr loginResp
	_ = json.Unmarshal(rec.Body.Bytes(), &rr)
	if rr.AccessToken == "" {
		t.Fatal("no access token on refresh")
	}
	// cookie giả / thiếu cookie
	bad := &http.Cookie{Name: auth.RefreshCookieName, Value: strings.Split(cookie.Value, ".")[0] + ".tampered"}
	if rec := do(t, app.Router, "POST", "/v1/auth/refresh", "", nil, bad); rec.Code != 401 {
		t.Fatalf("tampered refresh %d", rec.Code)
	}
	if rec := do(t, app.Router, "POST", "/v1/auth/refresh", "", nil); rec.Code != 401 || problemCode(t, rec) != "UNAUTHORIZED" {
		t.Fatalf("no cookie %d", rec.Code)
	}

	// /me yêu cầu bearer
	if rec := do(t, app.Router, "GET", "/v1/auth/me", "", nil); rec.Code != 401 {
		t.Fatalf("me no token %d", rec.Code)
	}
	auth1 := map[string]string{"Authorization": "Bearer " + lr.AccessToken}
	if rec := do(t, app.Router, "GET", "/v1/auth/me", "", auth1); rec.Code != 200 {
		t.Fatalf("me %d", rec.Code)
	}

	// logout -> revoked_at, refresh bị từ chối
	if rec := do(t, app.Router, "POST", "/v1/auth/logout", "", auth1); rec.Code != 204 {
		t.Fatalf("logout %d", rec.Code)
	}
	var revoked bool
	_ = app.Pool.QueryRow(context.Background(), `SELECT revoked_at IS NOT NULL FROM sessions LIMIT 1`).Scan(&revoked)
	if !revoked {
		t.Fatal("session not revoked")
	}
	if rec := do(t, app.Router, "POST", "/v1/auth/refresh", "", nil, cookie); rec.Code != 401 {
		t.Fatalf("refresh after logout %d", rec.Code)
	}
}

func TestInactiveUserCannotLogin(t *testing.T) {
	app := testutil.NewApp(t)
	seedUser(t, app, "nghi", "matkhau-dung-123", "CASHIER")
	_, _ = app.Pool.Exec(context.Background(), `UPDATE users SET is_active=false WHERE username='nghi'`)
	rec := do(t, app.Router, "POST", "/v1/auth/login", `{"username":"nghi","password":"matkhau-dung-123"}`, nil)
	if rec.Code != 401 {
		t.Fatalf("inactive login %d", rec.Code)
	}
}

func TestRBACOnRealRouter(t *testing.T) {
	app := testutil.NewApp(t)
	seedUser(t, app, "thungan", "matkhau-dung-123", "CASHIER")
	seedUser(t, app, "quanly", "matkhau-dung-123", "MANAGER")
	app.Router.With(auth.Authenticate(app.Tokens), auth.RequireRole(auth.RoleOwner, auth.RoleManager)).
		Get("/v1/test/admin-only", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	cashier, _ := login(t, app, "thungan", "matkhau-dung-123")
	manager, _ := login(t, app, "quanly", "matkhau-dung-123")

	if rec := do(t, app.Router, "GET", "/v1/test/admin-only", "", nil); rec.Code != 401 || problemCode(t, rec) != "UNAUTHORIZED" {
		t.Fatalf("no token: %d", rec.Code)
	}
	rec := do(t, app.Router, "GET", "/v1/test/admin-only", "", map[string]string{"Authorization": "Bearer " + cashier.AccessToken})
	if rec.Code != 403 || problemCode(t, rec) != "FORBIDDEN" {
		t.Fatalf("cashier: %d", rec.Code)
	}
	if rec := do(t, app.Router, "GET", "/v1/test/admin-only", "", map[string]string{"Authorization": "Bearer " + manager.AccessToken}); rec.Code != 204 {
		t.Fatalf("manager: %d", rec.Code)
	}
}

func TestSeedOwner(t *testing.T) {
	app := testutil.NewApp(t)
	ctx := context.Background()
	if _, err := auth.SeedOwner(ctx, app.Pool, "chu", "Chủ", "short"); err == nil {
		t.Fatal("short password must be rejected")
	}
	created, err := auth.SeedOwner(ctx, app.Pool, "chu", "Chủ shop", "mat-khau-seed-123")
	if err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	created, err = auth.SeedOwner(ctx, app.Pool, "chu", "Chủ shop", "mat-khau-khac-456")
	if err != nil || created {
		t.Fatalf("second seed created=%v err=%v", created, err)
	}
	lr, _ := login(t, app, "chu", "mat-khau-seed-123")
	if lr.User.Role != "OWNER" {
		t.Fatalf("role %s", lr.User.Role)
	}
}

// --- idempotency -----------------------------------------------------------

func idemHandler(calls *atomic.Int32, delay time.Duration, status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		time.Sleep(delay)
		if status >= 400 {
			httpx.WriteProblem(w, httpx.Conflict("CONFLICT", "x", ""))
			return
		}
		httpx.WriteJSON(w, status, map[string]any{"call": n})
	})
}

func post(t *testing.T, h http.Handler, key, body string) *httptest.ResponseRecorder {
	hdr := map[string]string{}
	if key != "" {
		hdr[idempotency.Header] = key
	}
	return do(t, h, "POST", "/orders", body, hdr)
}

func TestIdempotencyReplayConflictMissing(t *testing.T) {
	app := testutil.NewApp(t)
	var calls atomic.Int32
	h := app.Idem.Middleware("pos.order")(idemHandler(&calls, 0, 201))
	key := uuid.NewString()

	r1 := post(t, h, key, `{"a":1}`)
	if r1.Code != 201 || r1.Header().Get("Idempotent-Replayed") != "" {
		t.Fatalf("first %d", r1.Code)
	}
	r2 := post(t, h, key, `{"a":1}`)
	if r2.Code != 201 || r2.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay %d replayed=%q", r2.Code, r2.Header().Get("Idempotent-Replayed"))
	}
	var b1, b2 map[string]any
	_ = json.Unmarshal(r1.Body.Bytes(), &b1)
	_ = json.Unmarshal(r2.Body.Bytes(), &b2)
	if b1["call"] != b2["call"] {
		t.Fatalf("replayed body differs: %v vs %v", b1, b2)
	}
	if calls.Load() != 1 {
		t.Fatalf("handler ran %d times", calls.Load())
	}

	r3 := post(t, h, key, `{"a":2}`)
	if r3.Code != 409 || problemCode(t, r3) != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("different body %d %s", r3.Code, r3.Body.String())
	}

	r4 := post(t, h, "", `{"a":1}`)
	if r4.Code != 422 || problemCode(t, r4) != "VALIDATION_ERROR" {
		t.Fatalf("missing key %d", r4.Code)
	}
	if r5 := post(t, h, "not-a-uuid", `{}`); r5.Code != 422 {
		t.Fatalf("bad uuid %d", r5.Code)
	}

	// scope khác -> key độc lập
	h2 := app.Idem.Middleware("payment")(idemHandler(&calls, 0, 201))
	if r := post(t, h2, key, `{"a":2}`); r.Code != 201 || r.Header().Get("Idempotent-Replayed") != "" {
		t.Fatalf("other scope %d", r.Code)
	}
}

func TestIdempotencyConcurrentSameKeyRunsOnce(t *testing.T) {
	app := testutil.NewApp(t)
	var calls atomic.Int32
	h := app.Idem.Middleware("pos.order")(idemHandler(&calls, 300*time.Millisecond, 201))
	key := uuid.NewString()

	const n = 8
	var wg sync.WaitGroup
	recs := make([]*httptest.ResponseRecorder, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("POST", "/orders", bytes.NewReader([]byte(`{"x":1}`)))
			req.Header.Set(idempotency.Header, key)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			recs[i] = rec
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", calls.Load())
	}
	replayed := 0
	for i, rec := range recs {
		if rec.Code != 201 {
			t.Fatalf("req %d status %d body=%s", i, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Idempotent-Replayed") == "true" {
			replayed++
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["call"] != float64(1) {
			t.Fatalf("req %d body %s", i, rec.Body.String())
		}
	}
	if replayed != n-1 {
		t.Fatalf("replayed=%d want %d", replayed, n-1)
	}
}

func TestIdempotencyNon2xxNotCached(t *testing.T) {
	app := testutil.NewApp(t)
	var calls atomic.Int32
	failing := true
	h := app.Idem.Middleware("pos.order")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if failing {
			httpx.WriteProblem(w, httpx.Conflict("CONFLICT", "tạm thời", ""))
			return
		}
		httpx.WriteJSON(w, 201, map[string]any{"ok": true})
	}))
	key := uuid.NewString()
	if r := post(t, h, key, `{}`); r.Code != 409 {
		t.Fatalf("first %d", r.Code)
	}
	failing = false
	r := post(t, h, key, `{}`)
	if r.Code != 201 || r.Header().Get("Idempotent-Replayed") != "" || calls.Load() != 2 {
		t.Fatalf("retry after failure: code=%d calls=%d", r.Code, calls.Load())
	}
}

func TestIdempotencyPanicReleasesClaim(t *testing.T) {
	app := testutil.NewApp(t)
	panicNow := true
	h := httpx.Recoverer(slogDiscard())(app.Idem.Middleware("pos.order")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if panicNow {
			panic("boom")
		}
		httpx.WriteJSON(w, 201, map[string]any{"ok": true})
	})))
	key := uuid.NewString()
	if r := post(t, h, key, `{}`); r.Code != 500 {
		t.Fatalf("panic status %d", r.Code)
	}
	panicNow = false
	if r := post(t, h, key, `{}`); r.Code != 201 {
		t.Fatalf("retry after panic %d", r.Code)
	}
}

func TestIdempotencyExpiredKeyIsReusable(t *testing.T) {
	app := testutil.NewApp(t)
	var calls atomic.Int32
	h := app.Idem.Middleware("pos.order")(idemHandler(&calls, 0, 201))
	key := uuid.NewString()
	post(t, h, key, `{"a":1}`)
	_, err := app.Pool.Exec(context.Background(), `UPDATE idempotency_keys SET created_at = now() - interval '25 hours'`)
	if err != nil {
		t.Fatal(err)
	}
	r := post(t, h, key, `{"a":2}`) // khác body nhưng key đã hết hạn
	if r.Code != 201 || calls.Load() != 2 {
		t.Fatalf("after expiry code=%d calls=%d", r.Code, calls.Load())
	}
	n, err := app.Idem.Purge(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("purge n=%d err=%v", n, err)
	}
}
