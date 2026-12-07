package store

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const (
	maxEventBody   = 8 << 10
	maxEventsBatch = 20
	eventsWindow   = time.Minute
	flagTTL        = 30 * time.Second
	// RetentionDays là thời gian giữ store_events.
	RetentionDays = 90
)

var (
	eventNames   = map[string]bool{"view_item": true, "add_to_cart": true, "begin_checkout": true, "purchase": true}
	orderCodeRe  = regexp.MustCompile(`^SM[0-9]{10}$`)
	errBodyLarge = errors.New("body too large")
)

type eventIn struct {
	Name      string            `json:"name"`
	TS        string            `json:"ts"`
	SessionID string            `json:"session_id"`
	Slug      string            `json:"slug"`
	UnitID    int64             `json:"unit_id"`
	Value     *int64            `json:"value"`
	OrderCode string            `json:"order_code"`
	UTM       map[string]string `json:"utm"`
}

type eventRow struct {
	name, session string
	slug          *string
	unitID, value *int64
	orderCode     *string
	utm           []byte
	at            time.Time
}

// eventsEnabled đọc cờ feature_flags.store_events (cache 30s). Cờ chưa đặt = tắt (quy ước chung của feature_flags).
func (s *Service) eventsEnabled(ctx context.Context) bool {
	s.flagMu.Lock()
	defer s.flagMu.Unlock()
	if !s.flagAt.IsZero() && time.Since(s.flagAt) < flagTTL {
		return s.flagVal
	}
	var raw []byte
	on := false
	if err := s.pool.QueryRow(ctx, `SELECT value FROM settings WHERE key = 'feature_flags'`).Scan(&raw); err == nil {
		var m map[string]bool
		if json.Unmarshal(raw, &m) == nil {
			on = m["store_events"]
		}
	}
	s.flagVal, s.flagAt = on, time.Now()
	return on
}

// ResetFlagCache xóa cache cờ (test).
func (s *Service) ResetFlagCache() {
	s.flagMu.Lock()
	s.flagAt = time.Time{}
	s.flagMu.Unlock()
}

func (s *Service) handleEvents(w http.ResponseWriter, r *http.Request) error {
	if o := r.Header.Get("Origin"); o != "" && !s.originAllowed(o) {
		w.WriteHeader(http.StatusForbidden)
		return nil
	}
	if !s.eventsLim.hit("ip:"+clientIP(r), s.cfg.EventsLimitPerIP, eventsWindow, s.now()) {
		return tooMany("too many event requests")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEventBody))
	if err != nil {
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			return httpErr413()
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	w.WriteHeader(http.StatusNoContent) // luôn 204 nhanh
	if !s.eventsEnabled(r.Context()) {
		return nil
	}
	rows := s.parseEvents(body, s.now())
	if len(rows) > 0 {
		s.enqueue(rows)
	}
	return nil
}

func (s *Service) parseEvents(body []byte, now time.Time) []eventRow {
	var env struct {
		Events []eventIn `json:"events"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		var arr []eventIn // chấp nhận mảng trần
		if json.Unmarshal(body, &arr) != nil {
			return nil
		}
		env.Events = arr
	}
	if len(env.Events) > maxEventsBatch {
		env.Events = env.Events[:maxEventsBatch]
	}
	var out []eventRow
	for _, e := range env.Events {
		if !eventNames[e.Name] || e.SessionID == "" || len(e.SessionID) > 40 {
			continue
		}
		at := now
		if t, err := time.Parse(time.RFC3339, e.TS); err == nil && t.After(now.Add(-24*time.Hour)) && t.Before(now.Add(5*time.Minute)) {
			at = t
		}
		row := eventRow{name: e.Name, session: e.SessionID, at: at.UTC()}
		if e.Slug != "" && len(e.Slug) <= 150 {
			sl := e.Slug
			row.slug = &sl
		}
		if e.UnitID > 0 {
			u := e.UnitID
			row.unitID = &u
		}
		if e.Value != nil && *e.Value >= 0 && *e.Value <= 10_000_000_000 {
			row.value = e.Value
		}
		if e.Name == "purchase" && orderCodeRe.MatchString(e.OrderCode) {
			c := e.OrderCode
			row.orderCode = &c
		}
		row.utm, _ = json.Marshal(cleanUTM(e.UTM))
		out = append(out, row)
	}
	return out
}

func httpErr413() error {
	return httpx.New(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Nội dung quá lớn", "body exceeds 8 KB")
}

// enqueue đẩy vào hàng đợi; ghi DB ở goroutine nền, đầy hàng đợi thì bỏ (204 vẫn trả).
func (s *Service) enqueue(rows []eventRow) {
	s.evOnce.Do(func() {
		s.evCh = make(chan []eventRow, 1024)
		go s.evLoop()
	})
	s.evWG.Add(1)
	select {
	case s.evCh <- rows:
	default:
		s.evWG.Done()
	}
}

func (s *Service) evLoop() {
	for rows := range s.evCh {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		b := &pgx.Batch{}
		for _, e := range rows {
			b.Queue(`INSERT INTO store_events (name, session_id, slug, unit_id, value, order_code, utm, occurred_at) VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8)`,
				e.name, e.session, e.slug, e.unitID, e.value, e.orderCode, string(e.utm), e.at)
		}
		if err := s.pool.SendBatch(ctx, b).Close(); err != nil {
			s.log.Warn("store events insert failed", "err", err)
		}
		cancel()
		s.evWG.Done()
	}
}

// Flush chờ hàng đợi ghi xong (test, tắt máy).
func (s *Service) Flush() { s.evWG.Wait() }

// PurgeEvents xóa sự kiện cũ hơn RetentionDays tính từ now; trả số dòng xóa. Chạy hằng đêm.
func PurgeEvents(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int64, error) {
	tag, err := pool.Exec(ctx, `DELETE FROM store_events WHERE occurred_at < $1`, now.AddDate(0, 0, -RetentionDays))
	return tag.RowsAffected(), err
}
