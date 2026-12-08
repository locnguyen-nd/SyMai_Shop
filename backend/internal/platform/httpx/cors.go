package httpx

import (
	"net/http"
	"net/url"
	"strings"
)

// CORSOrigins gộp danh sách origin được phép gọi /v1 từ trình duyệt:
// POS_ALLOWED_ORIGINS (phân tách phẩy); nếu trống thì lấy origin của POS_BASE_URL.
func CORSOrigins(getenv func(string) string) []string {
	var out []string
	for _, o := range strings.Split(getenv("POS_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			out = append(out, o)
		}
	}
	if len(out) > 0 {
		return out
	}
	if u, err := url.Parse(strings.TrimSpace(getenv("POS_BASE_URL"))); err == nil && u.Scheme != "" && u.Host != "" {
		out = append(out, u.Scheme+"://"+u.Host)
	}
	return out
}

// CORS cho phép các origin trong danh sách gọi /v1 có credentials (cookie refresh_token).
// Không dùng "*" vì có credentials. Origin lạ: không thêm header Access-Control-*.
// /v1/store/* có cơ chế CORS riêng (storefront, STORE_ALLOWED_ORIGINS) nên được bỏ qua.
// Phải gắn bằng Use ở router gốc để preflight không rơi vào MethodNotAllowed.
func CORS(origins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(origins))
	for _, o := range origins {
		allowed[strings.ToLower(o)] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path
			if (path != "/v1" && !strings.HasPrefix(path, "/v1/")) || strings.HasPrefix(path, "/v1/store/") {
				next.ServeHTTP(w, r)
				return
			}
			origin := r.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Add("Vary", "Origin")
			if _, ok := allowed[strings.ToLower(origin)]; !ok {
				next.ServeHTTP(w, r)
				return
			}
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Expose-Headers", "Content-Disposition, Retry-After")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Add("Vary", "Access-Control-Request-Method")
				h.Add("Vary", "Access-Control-Request-Headers")
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, If-Match, X-Device-Token")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
