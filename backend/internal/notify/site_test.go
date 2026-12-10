package notify_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/symaishop/symaishop/internal/notify"
	"github.com/symaishop/symaishop/internal/outbox"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

func TestSiteRebuild_EnqueueDebounce_AndDeployHook(t *testing.T) {
	pool, _ := testutil.NewDB(t, true)
	ctx := context.Background()

	// debounce: nhiều lần đổi gộp thành 1 dòng PENDING, tới hạn sau ~2 phút
	for i := 0; i < 3; i++ {
		if err := outbox.EnqueueSiteRebuild(ctx, pool, "post.update"); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	var due bool
	if err := pool.QueryRow(ctx, `SELECT count(*), bool_and(next_attempt_at > now() + interval '90 seconds') FROM outbox_events WHERE event_type='site.rebuild' AND channel='site' AND status='PENDING'`).Scan(&n, &due); err != nil || n != 1 || !due {
		t.Fatalf("enqueue n=%d due=%v err=%v", n, due, err)
	}

	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			hits.Add(1)
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()
	d := &notify.SiteDeploy{Pool: pool, HTTP: srv.Client()}
	ev := outbox.Event{ID: 1, Type: outbox.EventSiteRebuild, Channel: outbox.ChannelSite}

	// chưa cấu hình URL: bỏ qua êm (nil), không gọi HTTP
	if err := d.Send(ctx, ev); err != nil || hits.Load() != 0 {
		t.Fatalf("unconfigured: err=%v hits=%d", err, hits.Load())
	}
	if _, err := pool.Exec(ctx, `INSERT INTO settings (key,value) VALUES ('site_deploy_hook_url', to_jsonb($1::text))`, srv.URL+"/hook/abc"); err != nil {
		t.Fatal(err)
	}
	if err := d.Send(ctx, ev); err != nil || hits.Load() != 1 {
		t.Fatalf("configured: err=%v hits=%d", err, hits.Load())
	}
	// URL không phải https -> lỗi vĩnh viễn (DEAD, không retry)
	if _, err := pool.Exec(ctx, `UPDATE settings SET value = to_jsonb('http://example.com/h'::text) WHERE key='site_deploy_hook_url'`); err != nil {
		t.Fatal(err)
	}
	if err := d.Send(ctx, ev); err == nil || !errorsIsPermanent(err) {
		t.Fatalf("http url: %v", err)
	}
}

func errorsIsPermanent(err error) bool { return err != nil && errors.Is(err, outbox.ErrPermanent) }
