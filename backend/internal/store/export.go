package store

import (
	"context"
	"net/http"
	"time"
)

// Phần xuất ra cho module khác (campaign) dùng lại cơ chế Turnstile, CORS, rate limit và lấy IP của storefront.

// VerifyTurnstile xác thực token Turnstile (rỗng secret + không production = bỏ qua).
func (s *Service) VerifyTurnstile(ctx context.Context, token, ip string) error {
	return s.verifyTurnstile(ctx, token, ip)
}

// CORS là middleware CORS của /store/*.
func (s *Service) CORS(next http.Handler) http.Handler { return s.cors(next) }

// ClientIP lấy IP client (đã qua RealIP).
func ClientIP(r *http.Request) string { return clientIP(r) }

// Limiter là rate limiter cửa sổ trượt trong bộ nhớ.
type Limiter struct{ l *limiter }

// NewLimiter tạo Limiter rỗng.
func NewLimiter() *Limiter { return &Limiter{l: newLimiter()} }

// Hit ghi 1 lượt cho key; false nếu đã đủ max lượt trong cửa sổ win.
func (x *Limiter) Hit(key string, max int, win time.Duration, now time.Time) bool {
	return x.l.hit(key, max, win, now)
}
