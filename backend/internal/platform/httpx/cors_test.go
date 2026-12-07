package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func corsHandler(origins []string) http.Handler {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return CORS(origins)(ok)
}

func TestCORSPreflightAllowedOrigin(t *testing.T) {
	h := corsHandler([]string{"https://pos.symaishop.com"})
	req := httptest.NewRequest(http.MethodOptions, "/v1/auth/login", nil)
	req.Header.Set("Origin", "https://pos.symaishop.com")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("code=%d", rec.Code)
	}
	for k, want := range map[string]string{
		"Access-Control-Allow-Origin":      "https://pos.symaishop.com",
		"Access-Control-Allow-Credentials": "true",
		"Access-Control-Allow-Methods":     "GET, POST, PUT, PATCH, DELETE, OPTIONS",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Fatalf("%s=%q want %q", k, got, want)
		}
	}
	if rec.Header().Get("Access-Control-Allow-Headers") == "" {
		t.Fatal("thiếu Allow-Headers")
	}
}

func TestCORSUnknownOriginNoHeaders(t *testing.T) {
	h := corsHandler([]string{"https://pos.symaishop.com"})
	req := httptest.NewRequest(http.MethodOptions, "/v1/auth/login", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	for k := range rec.Header() {
		if len(k) > 14 && k[:14] == "Access-Control" {
			t.Fatalf("không được có %s cho origin lạ", k)
		}
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d (phải chuyển cho handler kế tiếp)", rec.Code)
	}
}

func TestCORSSimpleRequestHasAllowOrigin(t *testing.T) {
	h := corsHandler([]string{"https://pos.symaishop.com"})
	req := httptest.NewRequest(http.MethodGet, "/v1/events/stream", nil)
	req.Header.Set("Origin", "https://pos.symaishop.com")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Access-Control-Allow-Origin") != "https://pos.symaishop.com" {
		t.Fatalf("code=%d acao=%q", rec.Code, rec.Header().Get("Access-Control-Allow-Origin"))
	}
	if rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatal("thiếu Allow-Credentials")
	}
}

func TestCORSSkipsStoreAndOtherPaths(t *testing.T) {
	h := corsHandler([]string{"https://pos.symaishop.com"})
	for _, p := range []string{"/v1/store/catalog", "/healthz"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req.Header.Set("Origin", "https://pos.symaishop.com")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("%s không được thêm CORS", p)
		}
	}
}

func TestCORSOriginsFromEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	got := CORSOrigins(env(map[string]string{"POS_ALLOWED_ORIGINS": "https://a.com/, https://b.com"}))
	if len(got) != 2 || got[0] != "https://a.com" || got[1] != "https://b.com" {
		t.Fatalf("got=%v", got)
	}
	got = CORSOrigins(env(map[string]string{"POS_BASE_URL": "https://pos.symaishop.com/admin"}))
	if len(got) != 1 || got[0] != "https://pos.symaishop.com" {
		t.Fatalf("got=%v", got)
	}
	if got = CORSOrigins(env(nil)); len(got) != 0 {
		t.Fatalf("got=%v", got)
	}
}
