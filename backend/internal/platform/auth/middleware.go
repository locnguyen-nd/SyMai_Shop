package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Principal là người dùng đã xác thực, đặt vào context.
type Principal struct {
	UserID    int64
	Role      Role
	SessionID string
}

type ctxKey struct{}

// FromContext lấy Principal.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// WithPrincipal gắn Principal vào ctx (dùng cho test).
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// Authenticate yêu cầu Bearer JWT hợp lệ, thiếu/sai -> 401.
func Authenticate(tm *TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			const prefix = "bearer "
			if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
				httpx.WriteProblem(w, httpx.Unauthorized("missing bearer token"))
				return
			}
			claims, err := tm.Parse(strings.TrimSpace(h[len(prefix):]))
			if err != nil {
				httpx.WriteProblem(w, httpx.Unauthorized("invalid or expired token"))
				return
			}
			uid, _ := claims.UserID()
			p := Principal{UserID: uid, Role: claims.Role, SessionID: claims.SessionID}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}

// RequireRole chỉ cho các role liệt kê đi qua; chưa xác thực -> 401, sai role -> 403.
func RequireRole(roles ...Role) func(http.Handler) http.Handler {
	allowed := make(map[Role]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := FromContext(r.Context())
			if !ok {
				httpx.WriteProblem(w, httpx.Unauthorized("authentication required"))
				return
			}
			if _, ok := allowed[p.Role]; !ok {
				httpx.WriteProblem(w, httpx.Forbidden("role "+string(p.Role)+" is not allowed"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
