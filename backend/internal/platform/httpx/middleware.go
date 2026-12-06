package httpx

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

// Recoverer bắt panic và trả 500 problem+json.
func Recoverer(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					if rec == http.ErrAbortHandler { //nolint:errorlint // sentinel so sánh trực tiếp theo net/http
						panic(rec)
					}
					log.ErrorContext(r.Context(), "panic", "panic", rec, "stack", string(debug.Stack()))
					WriteProblem(w, Internal())
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// AccessLog ghi mỗi request 1 dòng (không ghi body/header nên không lộ PII/secret).
func AccessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			log.InfoContext(r.Context(), "http",
				"method", r.Method, "path", r.URL.Path, "status", ww.Status(),
				"bytes", ww.BytesWritten(), "ms", time.Since(start).Milliseconds(),
				"request_id", middleware.GetReqID(r.Context()))
		})
	}
}

// NotFoundHandler trả 404 problem+json.
func NotFoundHandler(w http.ResponseWriter, _ *http.Request) {
	WriteProblem(w, NotFound("route not found"))
}

// MethodNotAllowedHandler trả 405 problem+json.
func MethodNotAllowedHandler(w http.ResponseWriter, _ *http.Request) {
	WriteProblem(w, New(http.StatusMethodNotAllowed, CodeMethodNotAllowed, "Phương thức không được hỗ trợ", ""))
}
