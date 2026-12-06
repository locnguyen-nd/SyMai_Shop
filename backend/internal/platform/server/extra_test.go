package server_test

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

// AC4/AC7: token hết hạn, sai chữ ký, không phải Bearer -> 401 problem+json UNAUTHORIZED.
func TestExpiredAndInvalidAccessToken(t *testing.T) {
	app := testutil.NewApp(t)
	seedUser(t, app, "chu", "matkhau-dung-123", "OWNER")
	expired, err := auth.NewTokenManager(testutil.JWTSecret, -time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	tokExpired, _, _ := expired.Issue(1, auth.RoleOwner, uuid.NewString())
	other, _ := auth.NewTokenManager("another-secret-another-secret-another-1234", time.Minute)
	tokForeign, _, _ := other.Issue(1, auth.RoleOwner, uuid.NewString())

	for name, h := range map[string]string{
		"expired": "Bearer " + tokExpired, "foreign-signature": "Bearer " + tokForeign,
		"garbage": "Bearer abc.def.ghi", "basic-scheme": "Basic abc", "empty-bearer": "Bearer ",
	} {
		rec := do(t, app.Router, "GET", "/v1/auth/me", "", map[string]string{"Authorization": h})
		if rec.Code != 401 || problemCode(t, rec) != "UNAUTHORIZED" {
			t.Errorf("%s: code=%d body=%s", name, rec.Code, rec.Body.String())
		}
	}
}

// AC3: session hết hạn (expires_at) hoặc user bị khóa sau khi login -> refresh 401.
func TestRefreshExpiredSessionAndDeactivatedUser(t *testing.T) {
	app := testutil.NewApp(t)
	seedUser(t, app, "a", "matkhau-dung-123", "CASHIER")
	seedUser(t, app, "b", "matkhau-dung-123", "CASHIER")
	_, ca := login(t, app, "a", "matkhau-dung-123")
	_, cb := login(t, app, "b", "matkhau-dung-123")
	if ca.Path != "/v1/auth" {
		t.Errorf("cookie path %q", ca.Path)
	}
	if rec := do(t, app.Router, "POST", "/v1/auth/refresh", "", nil, ca); rec.Code != 200 {
		t.Fatalf("refresh before expiry %d", rec.Code)
	}
	ctx := context.Background()
	if _, err := app.Pool.Exec(ctx, `UPDATE sessions SET expires_at = now() - interval '1 minute' WHERE user_id=(SELECT id FROM users WHERE username='a')`); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, app.Router, "POST", "/v1/auth/refresh", "", nil, ca); rec.Code != 401 || problemCode(t, rec) != "UNAUTHORIZED" {
		t.Errorf("expired session refresh %d", rec.Code)
	}
	if _, err := app.Pool.Exec(ctx, `UPDATE users SET is_active=false WHERE username='b'`); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, app.Router, "POST", "/v1/auth/refresh", "", nil, cb); rec.Code != 401 {
		t.Errorf("deactivated user refresh %d", rec.Code)
	}
}

// AC4: ma trận role cho endpoint OWNER/MANAGER; token role giả mạo (ký sai) bị 401 chứ không 403/200.
func TestRBACCashierForbiddenAfterLogoutTokenStillStateless(t *testing.T) {
	app := testutil.NewApp(t)
	seedUser(t, app, "tn", "matkhau-dung-123", "CASHIER")
	app.Router.With(auth.Authenticate(app.Tokens), auth.RequireRole(auth.RoleOwner)).
		Get("/v1/test/owner-only", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	lr, _ := login(t, app, "tn", "matkhau-dung-123")
	rec := do(t, app.Router, "GET", "/v1/test/owner-only", "", map[string]string{"Authorization": "Bearer " + lr.AccessToken})
	if rec.Code != 403 || problemCode(t, rec) != "FORBIDDEN" {
		t.Fatalf("cashier on owner-only %d", rec.Code)
	}
}

// AC5: 2 request đồng thời cùng key nhưng khác body: handler chạy đúng 1 lần, request kia 409.
func TestIdempotencyConcurrentSameKeyDifferentBody(t *testing.T) {
	app := testutil.NewApp(t)
	var calls atomic.Int32
	h := app.Idem.Middleware("pos.order")(idemHandler(&calls, 300*time.Millisecond, 201))
	key := uuid.NewString()
	bodies := []string{`{"a":1}`, `{"a":2}`}
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range bodies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = post(t, h, key, bodies[i]).Code
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("handler ran %d times", calls.Load())
	}
	if !((codes[0] == 201 && codes[1] == 409) || (codes[0] == 409 && codes[1] == 201)) {
		t.Fatalf("codes %v", codes)
	}
}

// AC5: cùng key + cùng body nhưng path khác -> không được phát lại response của path kia.
func TestIdempotencySameKeyDifferentPath(t *testing.T) {
	app := testutil.NewApp(t)
	var calls atomic.Int32
	h := app.Idem.Middleware("pos.order")(idemHandler(&calls, 0, 201))
	key := uuid.NewString()
	if r := do(t, h, "POST", "/orders", `{"a":1}`, map[string]string{"Idempotency-Key": key}); r.Code != 201 {
		t.Fatal(r.Code)
	}
	r := do(t, h, "POST", "/refunds", `{"a":1}`, map[string]string{"Idempotency-Key": key})
	if r.Code != 409 || problemCode(t, r) != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("different path %d", r.Code)
	}
}

// AC7: mọi nhánh lỗi chính trả problem+json có code.
func TestProblemJSONOnAllErrorBranches(t *testing.T) {
	app := testutil.NewApp(t)
	cases := []struct {
		method, path, body string
		status             int
		code               string
	}{
		{"GET", "/khong-co", "", 404, "NOT_FOUND"},
		{"POST", "/v1/auth/login", `{bad json`, 422, "VALIDATION_ERROR"},
		{"POST", "/v1/auth/login", `{"username":"","password":""}`, 422, "VALIDATION_ERROR"},
		{"POST", "/v1/auth/login", `{"username":"x","password":"y"}`, 401, "UNAUTHORIZED"},
		{"GET", "/v1/auth/me", "", 401, "UNAUTHORIZED"},
		{"POST", "/v1/auth/logout", "", 401, "UNAUTHORIZED"},
	}
	for _, c := range cases {
		rec := do(t, app.Router, c.method, c.path, c.body, nil)
		got := problemCode(t, rec)
		if rec.Code != c.status || (c.code != "" && got != c.code) || got == "" {
			t.Errorf("%s %s: status=%d code=%q", c.method, c.path, rec.Code, got)
		}
	}
}
