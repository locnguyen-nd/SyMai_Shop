// Package httpx: lỗi application/problem+json (RFC 9457), helper JSON và middleware chung.
package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
)

// Mã lỗi máy đọc được (openapi Problem.code).
const (
	CodeValidation          = "VALIDATION_ERROR"
	CodeUnauthorized        = "UNAUTHORIZED"
	CodeForbidden           = "FORBIDDEN"
	CodeNotFound            = "NOT_FOUND"
	CodeIdempotencyConflict = "IDEMPOTENCY_CONFLICT"
	CodeRateLimited         = "RATE_LIMITED"
	CodeConflict            = "CONFLICT"
	// CodeInternal và CodeMethodNotAllowed chưa có trong openapi v0.2 (xem Spec issue trong TASK-B-01).
	CodeInternal         = "INTERNAL_ERROR"
	CodeMethodNotAllowed = "METHOD_NOT_ALLOWED"
)

// ContentTypeProblem là media type của lỗi.
const ContentTypeProblem = "application/problem+json"

// FieldError mô tả lỗi theo trường.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Problem là body lỗi theo openapi.
type Problem struct {
	Type   string         `json:"type"`
	Title  string         `json:"title"`
	Status int            `json:"status"`
	Code   string         `json:"code"`
	Detail string         `json:"detail,omitempty"`
	Errors []FieldError   `json:"errors,omitempty"`
	Meta   map[string]any `json:"meta,omitempty"`
}

// Error là Problem dùng như error Go.
type Error struct{ Problem }

func (e *Error) Error() string { return e.Code + ": " + e.Title }

// New tạo Error với status/code/title.
func New(status int, code, title, detail string) *Error {
	return &Error{Problem{
		Type:   "https://api.symaishop.vn/errors/" + strings.ToLower(strings.ReplaceAll(code, "_", "-")),
		Title:  title,
		Status: status,
		Code:   code,
		Detail: detail,
	}}
}

func Unauthorized(detail string) *Error {
	return New(http.StatusUnauthorized, CodeUnauthorized, "Chưa xác thực", detail)
}

func Forbidden(detail string) *Error {
	return New(http.StatusForbidden, CodeForbidden, "Không đủ quyền", detail)
}

func NotFound(detail string) *Error {
	return New(http.StatusNotFound, CodeNotFound, "Không tìm thấy", detail)
}

func Conflict(code, title, detail string) *Error {
	return New(http.StatusConflict, code, title, detail)
}

// Validation tạo lỗi 422 VALIDATION_ERROR kèm lỗi theo trường.
func Validation(errs ...FieldError) *Error {
	e := New(http.StatusUnprocessableEntity, CodeValidation, "Dữ liệu không hợp lệ", "")
	e.Errors = errs
	return e
}

// Internal là lỗi 500 chung, không lộ chi tiết.
func Internal() *Error {
	return New(http.StatusInternalServerError, CodeInternal, "Lỗi hệ thống", "")
}

// WriteProblem ghi lỗi ra response.
func WriteProblem(w http.ResponseWriter, e *Error) {
	w.Header().Set("Content-Type", ContentTypeProblem)
	w.WriteHeader(e.Status)
	_ = json.NewEncoder(w).Encode(e.Problem)
}

// WriteError ghi err; lỗi không phải *Error được log và trả 500 chung.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var pe *Error
	if errors.As(err, &pe) {
		WriteProblem(w, pe)
		return
	}
	slog.ErrorContext(r.Context(), "unhandled error", "err", err, "method", r.Method, "path", r.URL.Path)
	WriteProblem(w, Internal())
}
