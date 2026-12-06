package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// MaxBodyBytes là giới hạn body JSON mặc định.
const MaxBodyBytes = 1 << 20

// HandlerFunc là handler trả error để WriteError xử lý tập trung.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// Handle chuyển HandlerFunc thành http.HandlerFunc.
func Handle(h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			WriteError(w, r, err)
		}
	}
}

// WriteJSON ghi v với status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// DecodeJSON đọc body JSON vào v; lỗi cú pháp -> 422 VALIDATION_ERROR.
func DecodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return Validation(FieldError{Field: "body", Message: "body is required"})
		}
		return Validation(FieldError{Field: "body", Message: "invalid JSON: " + err.Error()})
	}
	return nil
}
