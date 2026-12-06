package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const secret = "0123456789abcdef0123456789abcdef"

func newTM(t *testing.T) *TokenManager {
	t.Helper()
	tm, err := NewTokenManager(secret, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

func TestTokenRoundTrip(t *testing.T) {
	tm := newTM(t)
	tok, exp, err := tm.Issue(42, RoleStaff, "sid-1")
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(exp); d < 14*time.Minute || d > 15*time.Minute+time.Second {
		t.Fatalf("exp in %v", d)
	}
	c, err := tm.Parse(tok)
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := c.UserID()
	if uid != 42 || c.Role != RoleStaff || c.SessionID != "sid-1" {
		t.Fatalf("claims=%+v", c)
	}
}

func TestTokenExpired(t *testing.T) {
	tm := newTM(t)
	tm.now = func() time.Time { return time.Now().Add(-time.Hour) }
	tok, _, _ := tm.Issue(1, RoleOwner, "s")
	tm.now = time.Now
	if _, err := tm.Parse(tok); err == nil {
		t.Fatal("want expired error")
	}
}

func TestTokenWrongSecretAndGarbage(t *testing.T) {
	tm := newTM(t)
	other, _ := NewTokenManager(strings.Repeat("z", 32), time.Minute)
	tok, _, _ := other.Issue(1, RoleOwner, "s")
	if _, err := tm.Parse(tok); err == nil {
		t.Fatal("want signature error")
	}
	if _, err := tm.Parse("not.a.jwt"); err == nil {
		t.Fatal("want error")
	}
	// alg=none
	if _, err := tm.Parse("eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJzdWIiOiIxIiwic2lkIjoicyIsImV4cCI6OTk5OTk5OTk5OX0."); err == nil {
		t.Fatal("alg none must be rejected")
	}
}

func TestShortSecretRejected(t *testing.T) {
	if _, err := NewTokenManager("short", time.Minute); err == nil {
		t.Fatal("want error")
	}
}

func serve(tm *TokenManager, header string, roles ...Role) *httptest.ResponseRecorder {
	h := Authenticate(tm)(RequireRole(roles...)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))
	req := httptest.NewRequest("GET", "/", nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRBAC(t *testing.T) {
	tm := newTM(t)
	staff, _, _ := tm.Issue(1, RoleStaff, "s")
	owner, _, _ := tm.Issue(2, RoleOwner, "s")

	cases := []struct {
		name, header string
		want         int
	}{
		{"no token", "", 401},
		{"garbage", "Bearer xyz", 401},
		{"wrong scheme", "Basic abc", 401},
		{"staff forbidden", "Bearer " + staff, 403},
		{"owner ok", "Bearer " + owner, 200},
		{"owner lowercase scheme", "bearer " + owner, 200},
	}
	for _, c := range cases {
		rec := serve(tm, c.header, RoleOwner)
		if rec.Code != c.want {
			t.Errorf("%s: got %d want %d", c.name, rec.Code, c.want)
		}
		if c.want >= 400 && !strings.Contains(rec.Body.String(), map[int]string{401: "UNAUTHORIZED", 403: "FORBIDDEN"}[c.want]) {
			t.Errorf("%s: body=%s", c.name, rec.Body.String())
		}
	}
}

// AC1: token mang role cũ (MANAGER/CASHIER/WAREHOUSE) bị từ chối ở tầng ứng dụng.
func TestLegacyRoleTokenRejected(t *testing.T) {
	tm := newTM(t)
	for _, r := range []Role{"MANAGER", "CASHIER", "WAREHOUSE", ""} {
		tok, _, err := tm.Issue(1, r, "s")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tm.Parse(tok); err == nil {
			t.Errorf("role %q must be rejected", r)
		}
		if rec := serve(tm, "Bearer "+tok, RoleOwner, RoleStaff); rec.Code != 401 {
			t.Errorf("role %q: got %d want 401", r, rec.Code)
		}
	}
}
