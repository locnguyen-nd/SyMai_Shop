package provider_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/symaishop/symaishop/internal/receiptscan/provider"
)

const goodJSON = `{"supplier":"Công ty A","lines":[{"name":"Sữa Meiji số 0 800g","barcode":"4902705","qty":6,"unit":"Thùng","unit_cost":1200000,"batch_code":"L01","expiry_date":"2027-12-01"}]}`

var img = []provider.Image{{Data: []byte("x"), MIME: "image/jpeg"}}

func TestParse(t *testing.T) {
	pr, err := provider.Parse("```json\n" + goodJSON + "\n```")
	if err != nil || len(pr.Lines) != 1 || pr.Lines[0].UnitCost != 1200000 || pr.Lines[0].Qty != 6 || pr.Supplier != "Công ty A" {
		t.Fatalf("%v %+v", err, pr)
	}
	// số dạng chuỗi chấp nhận; HSD sai định dạng bị bỏ
	pr, err = provider.Parse(`{"lines":[{"name":"A","qty":"2","unit_cost":"500","expiry_date":"01/12/2027"}]}`)
	if err != nil || pr.Lines[0].Qty != 2 || pr.Lines[0].UnitCost != 500 || pr.Lines[0].ExpiryDate != "" {
		t.Fatalf("%v %+v", err, pr)
	}
	for _, bad := range []string{``, `not json`, `{"supplier":"x"}`, `{"lines":[{"name":"","qty":1,"unit_cost":1}]}`,
		`{"lines":[{"name":"A","qty":0,"unit_cost":1}]}`, `{"lines":[{"name":"A","qty":1,"unit_cost":-5}]}`, `{"lines":[{"name":"A","qty":"abc","unit_cost":1}]}`} {
		if _, err := provider.Parse(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func extractVia(t *testing.T, cfg provider.Config) (provider.ParsedReceipt, provider.Usage, error) {
	t.Helper()
	ex, err := provider.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return ex.Extract(context.Background(), img)
}

func TestGeminiContract(t *testing.T) {
	var gotKey, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotPath = r.Header.Get("x-goog-api-key"), r.URL.Path
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), "inline_data") || strings.Contains(r.URL.RawQuery, "key=") {
			t.Errorf("body/query: %s %s", b, r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates":    []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": goodJSON}}}}},
			"usageMetadata": map[string]int{"promptTokenCount": 1500, "candidatesTokenCount": 300},
		})
	}))
	defer srv.Close()
	pr, u, err := extractVia(t, provider.Config{Provider: "gemini", APIKey: "k1", BaseURL: srv.URL})
	if err != nil || len(pr.Lines) != 1 || u.In != 1500 || u.Out != 300 {
		t.Fatalf("%v %+v %+v", err, pr, u)
	}
	if gotKey != "k1" || gotPath != "/v1beta/models/gemini-3.1-flash-lite:generateContent" {
		t.Fatalf("key=%q path=%q", gotKey, gotPath)
	}
}

func TestAnthropicContract(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "k2" || r.Header.Get("anthropic-version") == "" || r.URL.Path != "/v1/messages" {
			t.Errorf("headers/path %v %s", r.Header, r.URL.Path)
		}
		var body struct{ Model string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Model != "claude-haiku-5-5" {
			t.Errorf("model %q", body.Model)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"content": []any{map[string]any{"type": "text", "text": goodJSON}}, "usage": map[string]int{"input_tokens": 10, "output_tokens": 5}})
	}))
	defer srv.Close()
	pr, u, err := extractVia(t, provider.Config{Provider: "anthropic", APIKey: "k2", BaseURL: srv.URL})
	if err != nil || len(pr.Lines) != 1 || u.In != 10 {
		t.Fatalf("%v %+v", err, pr)
	}
}

func TestOpenAICompatContractAndRepair(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k3" || r.URL.Path != "/v1/chat/completions" {
			t.Errorf("auth/path %q %s", r.Header.Get("Authorization"), r.URL.Path)
		}
		out := "xin lỗi, không đọc được" // lần 1 hỏng → lần 2 (prompt sửa lỗi) đúng
		if calls.Add(1) == 2 {
			b, _ := json.Marshal(map[string]any{})
			_ = b
			out = goodJSON
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": out}}}, "usage": map[string]int{"prompt_tokens": 7, "completion_tokens": 3}})
	}))
	defer srv.Close()
	pr, u, err := extractVia(t, provider.Config{Provider: "openai_compat", Model: "m", APIKey: "k3", BaseURL: srv.URL + "/v1"})
	if err != nil || len(pr.Lines) != 1 || calls.Load() != 2 || u.In != 14 {
		t.Fatalf("%v calls=%d %+v", err, calls.Load(), u)
	}
}

func TestInvalidJSONTwiceIsPermanent(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"lines":[]`}}}})
	}))
	defer srv.Close()
	ex, _ := provider.New(provider.Config{Provider: "openai_compat", APIKey: "k", BaseURL: srv.URL})
	_, _, err := ex.Extract(context.Background(), img)
	if !errors.Is(err, provider.ErrInvalidJSON) || calls.Load() != 2 {
		t.Fatalf("err=%v calls=%d", err, calls.Load())
	}
}

func TestHTTPErrorHidesKeyAndIsNotInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "boom secret-key", 500) }))
	defer srv.Close()
	ex, _ := provider.New(provider.Config{Provider: "gemini", APIKey: "secret-key", BaseURL: srv.URL})
	_, _, err := ex.Extract(context.Background(), img)
	if err == nil || errors.Is(err, provider.ErrInvalidJSON) || strings.Contains(err.Error(), "secret-key") {
		t.Fatalf("err=%v", err)
	}
}

func TestNewValidation(t *testing.T) {
	if _, err := provider.New(provider.Config{Provider: "gemini"}); err == nil {
		t.Fatal("missing key")
	}
	if _, err := provider.New(provider.Config{Provider: "openai_compat", APIKey: "k"}); err == nil {
		t.Fatal("missing base url")
	}
	if _, err := provider.New(provider.Config{Provider: "zzz", APIKey: "k"}); err == nil {
		t.Fatal("unknown provider")
	}
	ex, err := provider.New(provider.Config{APIKey: "k"})
	if err != nil || ex.Name() != "gemini" || ex.Model() != "gemini-3.1-flash-lite" {
		t.Fatalf("%v %v", err, ex)
	}
}
