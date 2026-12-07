package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Máy in giả lập: TCP listener ghi lại byte nhận được.
type fakePrinter struct {
	ln   net.Listener
	mu   sync.Mutex
	got  [][]byte
	done chan struct{}
}

func newFakePrinter(t *testing.T) *fakePrinter {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &fakePrinter{ln: ln, done: make(chan struct{}, 10)}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				b, _ := io.ReadAll(c)
				p.mu.Lock()
				p.got = append(p.got, b)
				p.mu.Unlock()
				p.done <- struct{}{}
			}()
		}
	}()
	return p
}

func (p *fakePrinter) addr() (string, int) {
	a := p.ln.Addr().(*net.TCPAddr)
	return a.IP.String(), a.Port
}

func quietAgent(url string) *agent {
	a := newAgent(config{URL: url, Token: "pa_test"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	a.minBackoff, a.maxBackoff = 10*time.Millisecond, 40*time.Millisecond
	a.dialTimeout = time.Second
	return a
}

func TestAgentPrintsAndReports(t *testing.T) {
	pr := newFakePrinter(t)
	host, port := pr.addr()
	payload := []byte("\x1b@hello-raster\x1dV\x42\x00")

	var claims atomic.Int32
	results := make(chan map[string]any, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer pa_test" {
			w.WriteHeader(401)
			return
		}
		switch {
		case r.URL.Path == "/v1/agent/print/claim":
			switch claims.Add(1) {
			case 1: // lỗi mạng/máy chủ: agent phải tự thử lại
				w.WriteHeader(502)
			case 2: // job tới máy in thật
				_ = json.NewEncoder(w).Encode(map[string]any{"job_id": 7, "host": host, "port": port, "payload_b64": base64.StdEncoding.EncodeToString(payload)})
			case 3: // job tới máy in tắt
				_ = json.NewEncoder(w).Encode(map[string]any{"job_id": 8, "host": "127.0.0.1", "port": 1, "payload_b64": base64.StdEncoding.EncodeToString(payload)})
			default:
				time.Sleep(20 * time.Millisecond)
				w.WriteHeader(204)
			}
		case strings.HasPrefix(r.URL.Path, "/v1/agent/print/") && strings.HasSuffix(r.URL.Path, "/result"):
			var m map[string]any
			_ = json.NewDecoder(r.Body).Decode(&m)
			m["path"] = r.URL.Path
			results <- m
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go quietAgent(srv.URL + "/v1").run(ctx)

	select {
	case <-pr.done:
	case <-ctx.Done():
		t.Fatal("máy in không nhận được dữ liệu")
	}
	pr.mu.Lock()
	if len(pr.got) != 1 || string(pr.got[0]) != string(payload) {
		t.Errorf("máy in nhận %q", pr.got)
	}
	pr.mu.Unlock()

	r1 := <-results
	if r1["path"] != "/v1/agent/print/7/result" || r1["ok"] != true {
		t.Errorf("kết quả job 7: %v", r1)
	}
	r2 := <-results
	if r2["path"] != "/v1/agent/print/8/result" || r2["ok"] != false || !strings.Contains(r2["error"].(string), "máy in") {
		t.Errorf("kết quả job 8: %v", r2)
	}
}

func TestAgentStopsOnContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { quietAgent(srv.URL).run(ctx); close(done) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("agent không dừng")
	}
}

func TestConfigValidate(t *testing.T) {
	for _, c := range []config{{}, {URL: "ftp://x", Token: "t"}, {URL: "https://x"}} {
		if c.validate() == nil {
			t.Errorf("%+v phải lỗi", c)
		}
	}
	if (config{URL: "https://x/v1", Token: "t"}).validate() != nil {
		t.Error("config hợp lệ bị từ chối")
	}
}
