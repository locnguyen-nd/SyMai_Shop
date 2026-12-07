package outbox_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/outbox"
	"github.com/symaishop/symaishop/internal/platform/testutil"
	"github.com/symaishop/symaishop/migrations"
)

type fake struct {
	ch    string
	mu    sync.Mutex
	err   error
	calls map[int64]int
	n     atomic.Int64
}

func (f *fake) Channel() string { return f.ch }
func (f *fake) Send(_ context.Context, ev outbox.Event) error {
	f.n.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls == nil {
		f.calls = map[int64]int{}
	}
	f.calls[ev.ID]++
	return f.err
}

func newDisp(pool *pgxpool.Pool, now *time.Time, ns ...outbox.Notifier) *outbox.Dispatcher {
	*now = time.Now().Add(time.Minute) // vượt lệch đồng hồ giữa Go và Postgres
	d := outbox.New(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), ns...)
	d.Now = func() time.Time { return *now }
	return d
}

func insert(t *testing.T, pool *pgxpool.Pool, channel string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO outbox_events (event_type, channel, payload) VALUES ('order.created',$1,'{"code":"SM1"}') RETURNING id`, channel).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

type row struct {
	status   string
	attempts int
	next     time.Time
	lastErr  *string
}

func get(t *testing.T, pool *pgxpool.Pool, id int64) row {
	t.Helper()
	var r row
	if err := pool.QueryRow(context.Background(), `SELECT status::text, attempts, next_attempt_at, last_error FROM outbox_events WHERE id=$1`, id).
		Scan(&r.status, &r.attempts, &r.next, &r.lastErr); err != nil {
		t.Fatal(err)
	}
	return r
}

// AC1: migration 0191 chạy lại an toàn; có bảng, kênh mới được chấp nhận.
func TestMigrationIdempotent(t *testing.T) {
	pool, _ := testutil.NewDB(t, true)
	b, err := migrations.FS.ReadFile("0191_notifications.sql")
	if err != nil {
		t.Fatal(err)
	}
	up := string(b)
	if i := indexOf(up, "-- +goose Down"); i > 0 {
		up = up[:i]
	}
	for i := 0; i < 2; i++ {
		if _, err := pool.Exec(context.Background(), up); err != nil {
			t.Fatalf("lần %d: %v", i+1, err)
		}
	}
	for _, ch := range []string{"zalo_bot", "webpush", "sse", "messenger", "zalo_oa", "zns"} {
		insert(t, pool, ch)
	}
	for _, tb := range []string{"push_subscriptions", "messenger_threads"} {
		var n int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM `+tb).Scan(&n); err != nil {
			t.Fatal(err)
		}
	}
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// AC2: backoff 5s,30s,2m,10m,30m,1h,3h,6h rồi DEAD.
func TestBackoffThenDead(t *testing.T) {
	pool, _ := testutil.NewDB(t, true)
	now := time.Now()
	f := &fake{ch: "zalo_bot", err: errors.New("boom")}
	d := newDisp(pool, &now, f)
	id := insert(t, pool, "zalo_bot")
	want := []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour}
	for i, w := range want {
		now = now.Add(7 * time.Hour)
		if n, err := d.RunOnce(context.Background()); err != nil || n != 1 {
			t.Fatalf("lần %d: n=%d err=%v", i+1, n, err)
		}
		r := get(t, pool, id)
		if r.status != "PENDING" || r.attempts != i+1 {
			t.Fatalf("lần %d: %+v", i+1, r)
		}
		if got := r.next.Sub(now); got < w-time.Second || got > w+time.Second {
			t.Fatalf("lần %d: backoff %v, muốn %v", i+1, got, w)
		}
		// chưa tới hạn thì không nhận
		if n, _ := d.RunOnce(context.Background()); n != 0 {
			t.Fatalf("event chưa tới hạn vẫn bị nhận")
		}
	}
	now = now.Add(7 * time.Hour)
	if _, err := d.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := get(t, pool, id); r.status != "DEAD" || r.attempts != 9 || r.lastErr == nil {
		t.Fatalf("muốn DEAD: %+v", r)
	}
}

func TestPermanentAndUnknownChannelDead(t *testing.T) {
	pool, _ := testutil.NewDB(t, true)
	now := time.Now()
	f := &fake{ch: "messenger", err: fmt.Errorf("%w: ngoài cửa sổ 24h", outbox.ErrPermanent)}
	d := newDisp(pool, &now, f)
	a, b := insert(t, pool, "messenger"), insert(t, pool, "zns") // zns chưa có notifier
	if _, err := d.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{a, b} {
		if r := get(t, pool, id); r.status != "DEAD" || r.attempts != 1 {
			t.Fatalf("id %d: %+v", id, r)
		}
	}
}

func TestSuccessSent(t *testing.T) {
	pool, _ := testutil.NewDB(t, true)
	now := time.Now()
	f := &fake{ch: "sse"}
	d := newDisp(pool, &now, f)
	id := insert(t, pool, "sse")
	if _, err := d.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := get(t, pool, id); r.status != "SENT" || r.attempts != 1 {
		t.Fatalf("%+v", r)
	}
}

// AC3: PROCESSING quá 1 phút -> PENDING; event "chết giữa chừng" được gửi lại.
func TestRecoverStaleProcessing(t *testing.T) {
	pool, _ := testutil.NewDB(t, true)
	ctx := context.Background()
	now := time.Now()
	f := &fake{ch: "sse"}
	d := newDisp(pool, &now, f)
	stale, fresh := insert(t, pool, "sse"), insert(t, pool, "sse")
	if _, err := pool.Exec(ctx, `UPDATE outbox_events SET status='PROCESSING', processing_at=$2 WHERE id=$1`, stale, now.Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE outbox_events SET status='PROCESSING', processing_at=$2 WHERE id=$1`, fresh, now.Add(-10*time.Second)); err != nil {
		t.Fatal(err)
	}
	n, err := d.Recover(ctx)
	if err != nil || n != 1 {
		t.Fatalf("recover n=%d err=%v", n, err)
	}
	if get(t, pool, stale).status != "PENDING" || get(t, pool, fresh).status != "PROCESSING" {
		t.Fatal("recover sai dòng")
	}
	if _, err := d.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if get(t, pool, stale).status != "SENT" || f.calls[stale] != 1 {
		t.Fatal("event stale phải được gửi lại")
	}
}

// AC2: SKIP LOCKED - hai dispatcher chạy song song không gửi trùng.
func TestSkipLockedNoDuplicates(t *testing.T) {
	pool, _ := testutil.NewDB(t, true)
	now := time.Now()
	f := &fake{ch: "sse"}
	d1, d2 := newDisp(pool, &now, f), newDisp(pool, &now, f)
	for i := 0; i < 60; i++ {
		insert(t, pool, "sse")
	}
	var wg sync.WaitGroup
	for _, d := range []*outbox.Dispatcher{d1, d2, d1, d2} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 5; i++ {
				_, _ = d.RunOnce(context.Background())
			}
		}()
	}
	wg.Wait()
	if len(f.calls) != 60 {
		t.Fatalf("đã gửi %d/60 event", len(f.calls))
	}
	for id, c := range f.calls {
		if c != 1 {
			t.Fatalf("event %d gửi %d lần", id, c)
		}
	}
}

// LISTEN/NOTIFY: tick rất dài nhưng event vẫn được gửi gần như ngay; đo độ trễ p95 trên Notifier giả (< 10s).
func TestListenWakeLatency(t *testing.T) {
	pool, _ := testutil.NewDB(t, true)
	got := make(chan time.Duration, 40)
	var mu sync.Mutex
	started := map[int64]time.Time{}
	n := &latNotifier{fn: func(id int64) {
		mu.Lock()
		s := started[id]
		mu.Unlock()
		got <- time.Since(s)
	}}
	d := outbox.New(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), n)
	d.Tick = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	time.Sleep(500 * time.Millisecond) // chờ LISTEN
	var lat []time.Duration
	for i := 0; i < 20; i++ {
		mu.Lock()
		id := insertLocked(t, pool)
		started[id] = time.Now()
		mu.Unlock()
		select {
		case l := <-got:
			lat = append(lat, l)
		case <-time.After(10 * time.Second):
			t.Fatal("event không được gửi trong 10s")
		}
	}
	max := time.Duration(0)
	for _, l := range lat {
		if l > max {
			max = l
		}
	}
	if max > 5*time.Second {
		t.Fatalf("độ trễ tối đa %v", max)
	}
	t.Logf("độ trễ tối đa %v / %d event", max, len(lat))
}

func insertLocked(t *testing.T, pool *pgxpool.Pool) int64 { return insert(t, pool, "sse") }

type latNotifier struct{ fn func(int64) }

func (l *latNotifier) Channel() string { return "sse" }
func (l *latNotifier) Send(_ context.Context, ev outbox.Event) error {
	l.fn(ev.ID)
	return nil
}
