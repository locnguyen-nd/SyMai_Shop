// Package outbox: dispatcher cho bảng outbox_events (ADR-2, integrations.md mục 1).
// Mỗi dòng outbox_events ứng với một kênh; dispatcher gửi at-least-once, retry theo backoff rồi DEAD.
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrPermanent do Notifier trả về để chuyển DEAD ngay (không retry).
var ErrPermanent = errors.New("permanent failure")

// Event là một dòng outbox_events đang xử lý.
type Event struct {
	ID        int64
	Type      string
	Channel   string
	Payload   json.RawMessage
	Attempts  int // số lần đã thử trước lần này
	CreatedAt time.Time
}

// Notifier gửi một event qua một kênh.
type Notifier interface {
	Channel() string
	Send(ctx context.Context, ev Event) error
}

// Backoff theo số lần thất bại (lần 1 -> 5s ... lần 8 -> 6h); thất bại lần 9 -> DEAD.
var Backoff = []time.Duration{
	5 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute,
	30 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour,
}

// Dispatcher quét outbox và gọi Notifier theo kênh.
type Dispatcher struct {
	Pool      *pgxpool.Pool
	Log       *slog.Logger
	Notifiers map[string]Notifier
	Workers   int           // mặc định 4
	Batch     int           // mặc định 20
	Tick      time.Duration // mặc định 2s
	Timeout   time.Duration // mỗi lần gửi, mặc định 10s
	StaleAge  time.Duration // PROCESSING quá hạn -> PENDING, mặc định 1 phút
	Now       func() time.Time
}

// New dựng Dispatcher với các Notifier.
func New(pool *pgxpool.Pool, log *slog.Logger, ns ...Notifier) *Dispatcher {
	m := map[string]Notifier{}
	for _, n := range ns {
		m[n.Channel()] = n
	}
	return &Dispatcher{Pool: pool, Log: log, Notifiers: m}
}

func (d *Dispatcher) defaults() {
	if d.Workers <= 0 {
		d.Workers = 4
	}
	if d.Batch <= 0 {
		d.Batch = 20
	}
	if d.Tick <= 0 {
		d.Tick = 2 * time.Second
	}
	if d.Timeout <= 0 {
		d.Timeout = 10 * time.Second
	}
	if d.StaleAge <= 0 {
		d.StaleAge = time.Minute
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
}

// Run chạy đến khi ctx hủy: khôi phục PROCESSING cũ, LISTEN outbox + tick.
func (d *Dispatcher) Run(ctx context.Context) {
	d.defaults()
	wake := make(chan struct{}, 1)
	go d.listen(ctx, wake)
	t := time.NewTicker(d.Tick)
	defer t.Stop()
	for {
		if _, err := d.Recover(ctx); err != nil && ctx.Err() == nil {
			d.Log.Warn("outbox recover failed", "err", err)
		}
		for {
			n, err := d.RunOnce(ctx)
			if err != nil {
				if ctx.Err() == nil {
					d.Log.Warn("outbox dispatch failed", "err", err)
				}
				break
			}
			if n < d.Batch {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-wake:
		}
	}
}

func (d *Dispatcher) listen(ctx context.Context, wake chan<- struct{}) {
	for ctx.Err() == nil {
		func() {
			conn, err := d.Pool.Acquire(ctx)
			if err != nil {
				return
			}
			defer conn.Release()
			if _, err := conn.Exec(ctx, "LISTEN outbox"); err != nil {
				return
			}
			for {
				if _, err := conn.Conn().WaitForNotification(ctx); err != nil {
					return
				}
				select {
				case wake <- struct{}{}:
				default:
				}
			}
		}()
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

// Recover đưa PROCESSING quá StaleAge về PENDING (process chết giữa chừng).
func (d *Dispatcher) Recover(ctx context.Context) (int64, error) {
	d.defaults()
	tag, err := d.Pool.Exec(ctx, `
		UPDATE outbox_events SET status='PENDING', processing_at=NULL
		WHERE status='PROCESSING' AND (processing_at IS NULL OR processing_at < $1)`, d.Now().Add(-d.StaleAge))
	return tag.RowsAffected(), err
}

// RunOnce nhận tối đa Batch event tới hạn (FOR UPDATE SKIP LOCKED), gửi song song bằng pool Workers
// và ghi kết quả. Trả số event đã xử lý.
func (d *Dispatcher) RunOnce(ctx context.Context) (int, error) {
	d.defaults()
	evs, err := d.claim(ctx)
	if err != nil || len(evs) == 0 {
		return 0, err
	}
	jobs := make(chan Event)
	var wg sync.WaitGroup
	for i := 0; i < d.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ev := range jobs {
				d.handle(ctx, ev)
			}
		}()
	}
	for _, ev := range evs {
		jobs <- ev
	}
	close(jobs)
	wg.Wait()
	return len(evs), nil
}

func (d *Dispatcher) claim(ctx context.Context) ([]Event, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	now := d.Now()
	rows, err := tx.Query(ctx, `
		SELECT id, event_type, channel, payload, attempts, created_at FROM outbox_events
		WHERE status='PENDING' AND next_attempt_at <= $1
		ORDER BY id LIMIT $2 FOR UPDATE SKIP LOCKED`, now, d.Batch)
	if err != nil {
		return nil, err
	}
	var evs []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Type, &e.Channel, &e.Payload, &e.Attempts, &e.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		evs = append(evs, e)
	}
	rows.Close()
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	if len(evs) == 0 {
		return nil, nil
	}
	ids := make([]int64, len(evs))
	for i, e := range evs {
		ids[i] = e.ID
	}
	if _, err := tx.Exec(ctx, `UPDATE outbox_events SET status='PROCESSING', processing_at=$2 WHERE id = ANY($1)`, ids, now); err != nil {
		return nil, err
	}
	return evs, tx.Commit(ctx)
}

func (d *Dispatcher) handle(ctx context.Context, ev Event) {
	n, ok := d.Notifiers[ev.Channel]
	var err error
	if !ok {
		err = fmt.Errorf("%w: no notifier for channel %q", ErrPermanent, ev.Channel)
	} else {
		sctx, cancel := context.WithTimeout(ctx, d.Timeout)
		err = safeSend(sctx, n, ev)
		cancel()
	}
	if ctx.Err() != nil && err != nil {
		return // đang tắt: để PROCESSING, Recover sẽ đưa về PENDING
	}
	if werr := d.finish(ctx, ev, err); werr != nil {
		d.Log.Error("outbox finish failed", "id", ev.ID, "err", werr)
	}
}

func safeSend(ctx context.Context, n Notifier, ev Event) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("notifier panic: %v", r)
		}
	}()
	return n.Send(ctx, ev)
}

func (d *Dispatcher) finish(ctx context.Context, ev Event, sendErr error) error {
	now := d.Now()
	if sendErr == nil {
		_, err := d.Pool.Exec(ctx, `UPDATE outbox_events SET status='SENT', attempts=attempts+1, sent_at=$2, last_error=NULL, processing_at=NULL WHERE id=$1`, ev.ID, now)
		return err
	}
	msg := sendErr.Error()
	if len(msg) > 500 {
		msg = msg[:500]
	}
	attempts := ev.Attempts + 1
	if errors.Is(sendErr, ErrPermanent) || attempts > len(Backoff) {
		d.Log.Warn("outbox event dead", "id", ev.ID, "channel", ev.Channel, "type", ev.Type, "attempts", attempts)
		_, err := d.Pool.Exec(ctx, `UPDATE outbox_events SET status='DEAD', attempts=$2, last_error=$3, processing_at=NULL WHERE id=$1`, ev.ID, attempts, msg)
		return err
	}
	_, err := d.Pool.Exec(ctx, `UPDATE outbox_events SET status='PENDING', attempts=$2, last_error=$3, next_attempt_at=$4, processing_at=NULL WHERE id=$1`,
		ev.ID, attempts, msg, now.Add(Backoff[attempts-1]))
	return err
}

// DeadCount trả số event DEAD (hiện trên màn chính).
func DeadCount(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) (int64, error) {
	var n int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE status='DEAD'`).Scan(&n)
	return n, err
}
