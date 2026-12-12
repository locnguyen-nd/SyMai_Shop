package notify_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/symaishop/symaishop/internal/notify"
	"github.com/symaishop/symaishop/internal/outbox"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

// Zalo Bot API trả HTTP 200 kể cả khi lỗi ({"ok":false,"error_code":...}); trước đây mọi tin đều bị ghi SENT.
func TestZaloBotBodyErrors(t *testing.T) {
	pool, _ := testutil.NewDB(t, true)
	var hits atomic.Int64
	var status atomic.Int64
	var body atomic.Value
	status.Store(200)
	body.Store(`{"ok":true,"result":{"message_id":"m1"}}`)
	zs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(int(status.Load()))
		_, _ = io.WriteString(w, body.Load().(string))
	}))
	defer zs.Close()
	tok := strings.Repeat("a", 40) + ":" + strings.Repeat("B", 43) // ~84 ký tự như token thật
	if _, err := pool.Exec(context.Background(), `INSERT INTO settings (key,value) VALUES ('notify_zalo_bot_token', to_jsonb($1::text)), ('notify.zalo_bot_recipients','[{"user_id":1,"chat_id":"c1"}]')`, tok); err != nil {
		t.Fatal(err)
	}
	z := &notify.ZaloBot{Pool: pool, Cfg: notify.Config{ZaloAPIBase: zs.URL}, HTTP: &http.Client{Timeout: 5 * time.Second}}
	_ = slog.Default()
	ctx := context.Background()

	if err := z.SendText(ctx, "xin chào"); err != nil {
		t.Fatalf("ok:true phải thành công: %v", err)
	}
	// 200 + ok:false kèm error_code kiểu 4xx → lỗi vĩnh viễn, có mô tả
	body.Store(`{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`)
	err := z.SendText(ctx, "x")
	if err == nil || !strings.Contains(err.Error(), "chat not found") || strings.Contains(err.Error(), tok) {
		t.Fatalf("ok:false phải lỗi, không lộ token: %v", err)
	}
	// qua đường Send (outbox): ErrPermanent
	if err := z.Send(ctx, outbox.Event{Type: "zalo.reply", Payload: []byte(`{"chat_id":"c1","text":"hi"}`)}); !errors.Is(err, outbox.ErrPermanent) {
		t.Fatalf("muốn ErrPermanent: %v", err)
	}
	// error_code 429 / 5xx → lỗi tạm (retry)
	for _, b := range []string{`{"ok":false,"error_code":429,"description":"Too Many Requests"}`, `{"ok":false,"error_code":503,"description":"unavailable"}`} {
		body.Store(b)
		if err := z.Send(ctx, outbox.Event{Type: "zalo.reply", Payload: []byte(`{"chat_id":"c1","text":"hi"}`)}); err == nil || errors.Is(err, outbox.ErrPermanent) {
			t.Fatalf("%s phải là lỗi tạm: %v", b, err)
		}
	}
	// ok:false không kèm mã (token/chat_id sai) → vĩnh viễn; error_code != 0 mà thiếu ok vẫn là lỗi
	for _, b := range []string{`{"ok":false}`, `{"error_code":401,"description":"Unauthorized"}`} {
		body.Store(b)
		if err := z.Send(ctx, outbox.Event{Type: "zalo.reply", Payload: []byte(`{"chat_id":"c1","text":"hi"}`)}); !errors.Is(err, outbox.ErrPermanent) {
			t.Fatalf("%s phải ErrPermanent: %v", b, err)
		}
	}
	// thân rỗng + 200 (mock/cũ) vẫn là thành công
	body.Store("")
	if err := z.SendText(ctx, "x"); err != nil {
		t.Fatalf("thân rỗng: %v", err)
	}
	// 500 không thân → lỗi tạm
	status.Store(500)
	if err := z.SendText(ctx, "x"); err == nil || errors.Is(err, outbox.ErrPermanent) {
		t.Fatalf("500: %v", err)
	}
}

// Token lưu trong settings (JSON string) phải được dùng nguyên vẹn, kể cả khi bị bọc thêm ngoặc kép.
func TestZaloBotTokenFromSettings(t *testing.T) {
	pool, _ := testutil.NewDB(t, true)
	var path atomic.Value
	zs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path.Store(r.URL.Path)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer zs.Close()
	z := &notify.ZaloBot{Pool: pool, Cfg: notify.Config{ZaloAPIBase: zs.URL}, HTTP: http.DefaultClient}
	for _, stored := range []string{`"123:abcDEF"`, `" 123:abcDEF "`, `"\"123:abcDEF\""`} {
		if _, err := pool.Exec(context.Background(), `INSERT INTO settings (key,value) VALUES ('notify_zalo_bot_token', $1::jsonb), ('notify.zalo_bot_recipients','[{"user_id":1,"chat_id":"c1"}]') ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, stored); err != nil {
			t.Fatal(err)
		}
		if err := z.SendText(context.Background(), "x"); err != nil {
			t.Fatalf("%s: %v", stored, err)
		}
		if p := path.Load().(string); p != "/bot123:abcDEF/sendMessage" {
			t.Fatalf("%s -> path %q", stored, p)
		}
	}
}
