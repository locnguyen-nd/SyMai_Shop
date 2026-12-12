package einvoice

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStreamPDFRejectsNonHTTPS(t *testing.T) {
	w := httptest.NewRecorder()
	if err := streamPDF(context.Background(), w, "http://x.test/a.pdf"); err == nil {
		t.Fatal("phải từ chối URL không phải https")
	}
}

func TestStreamPDFFromProvider(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("%PDF-1.4 test"))
	}))
	defer ts.Close()
	old := http.DefaultClient
	http.DefaultClient = ts.Client()
	defer func() { http.DefaultClient = old }()
	w := httptest.NewRecorder()
	if err := streamPDF(context.Background(), w, ts.URL+"/a.pdf"); err != nil {
		t.Fatal(err)
	}
	if w.Header().Get("Content-Type") != "application/pdf" || w.Body.String() != "%PDF-1.4 test" {
		t.Fatalf("sai phản hồi: %q %q", w.Header().Get("Content-Type"), w.Body.String())
	}
}
