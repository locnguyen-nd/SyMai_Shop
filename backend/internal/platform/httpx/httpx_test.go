package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteProblemShape(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteProblem(rec, Validation(FieldError{Field: "username", Message: "required"}))
	if rec.Code != 422 || rec.Header().Get("Content-Type") != ContentTypeProblem {
		t.Fatalf("code=%d ct=%s", rec.Code, rec.Header().Get("Content-Type"))
	}
	var p Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.Code != CodeValidation || p.Status != 422 || p.Type == "" || p.Title == "" || len(p.Errors) != 1 {
		t.Fatalf("bad problem: %+v", p)
	}
	if p.Type != "https://api.symaishop.vn/errors/validation-error" {
		t.Fatalf("type=%s", p.Type)
	}
}

func TestWriteErrorUnknownIs500NoLeak(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, httptest.NewRequest("GET", "/", nil), errors.New("pq: secret detail"))
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDecodeJSON(t *testing.T) {
	var v struct{ A string }
	rec := httptest.NewRecorder()
	if err := DecodeJSON(rec, httptest.NewRequest("POST", "/", strings.NewReader(`{"A":"x"}`)), &v); err != nil || v.A != "x" {
		t.Fatalf("err=%v v=%+v", err, v)
	}
	for _, body := range []string{``, `{bad`, `{"B":1}`} {
		err := DecodeJSON(rec, httptest.NewRequest("POST", "/", strings.NewReader(body)), &v)
		var pe *Error
		if !errors.As(err, &pe) || pe.Code != CodeValidation {
			t.Fatalf("body %q: err=%v", body, err)
		}
	}
}

func TestRecoverer(t *testing.T) {
	h := Recoverer(slogDiscard())(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 500 || rec.Header().Get("Content-Type") != ContentTypeProblem {
		t.Fatalf("code=%d", rec.Code)
	}
}
