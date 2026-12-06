// Package idempotency: middleware Idempotency-Key lưu trong bảng idempotency_keys.
//
// Quy tắc:
//   - Header bắt buộc, phải là UUID, thiếu/sai -> 422 VALIDATION_ERROR.
//   - Khóa duy nhất theo (scope, key). request_hash = sha256(method, path, body).
//   - Lần đầu: "claim" bằng INSERT ... ON CONFLICT DO NOTHING (nguyên tử) rồi chạy handler.
//     Nhờ đó 2 request đồng thời cùng key chỉ có 1 request chạy handler; request kia chờ rồi phát lại kết quả.
//   - Chỉ response 2xx được lưu để phát lại. Response khác 2xx (hoặc panic) giải phóng claim để client thử lại với cùng key.
//   - Cùng key khác hash -> 409 IDEMPOTENCY_CONFLICT. Bản ghi quá TTL (24h) coi như không tồn tại.
//   - Body phản hồi không phải JSON hợp lệ sẽ không được lưu (phát lại chỉ có status).
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Header là tên header theo openapi.
const Header = "Idempotency-Key"

// ReplayedHeader báo response được phát lại.
const ReplayedHeader = "Idempotent-Replayed"

// Store lưu và tra cứu key.
type Store struct {
	Pool         *pgxpool.Pool
	TTL          time.Duration // mặc định 24h
	StaleAfter   time.Duration // claim chưa hoàn tất quá lâu (process chết) sẽ bị chiếm lại; mặc định 60s
	WaitTimeout  time.Duration // thời gian chờ request đồng thời hoàn tất; mặc định 10s
	PollInterval time.Duration // mặc định 25ms
}

// NewStore tạo Store với mặc định.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{Pool: pool, TTL: 24 * time.Hour, StaleAfter: 60 * time.Second, WaitTimeout: 10 * time.Second, PollInterval: 25 * time.Millisecond}
}

// Purge xóa key quá TTL; gọi định kỳ.
func (s *Store) Purge(ctx context.Context) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM idempotency_keys WHERE created_at < now() - make_interval(secs => $1)`, s.TTL.Seconds())
	return tag.RowsAffected(), err
}

type row struct {
	hash    string
	status  *int
	body    []byte
	expired bool
	stale   bool
}

func (s *Store) get(ctx context.Context, scope, key string) (*row, error) {
	var r row
	err := s.Pool.QueryRow(ctx,
		`SELECT request_hash, response_status, response_body,
		        created_at < now() - make_interval(secs => $3),
		        created_at < now() - make_interval(secs => $4)
		   FROM idempotency_keys WHERE scope=$1 AND key=$2`,
		scope, key, s.TTL.Seconds(), s.StaleAfter.Seconds()).
		Scan(&r.hash, &r.status, &r.body, &r.expired, &r.stale)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

func (s *Store) claim(ctx context.Context, scope, key, hash string) (bool, error) {
	tag, err := s.Pool.Exec(ctx,
		`INSERT INTO idempotency_keys (scope, key, request_hash) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, scope, key, hash)
	return tag.RowsAffected() == 1, err
}

// release xóa claim chưa hoàn tất (response_status IS NULL).
func (s *Store) release(ctx context.Context, scope, key string) {
	_, _ = s.Pool.Exec(ctx, `DELETE FROM idempotency_keys WHERE scope=$1 AND key=$2 AND response_status IS NULL`, scope, key)
}

func (s *Store) finish(ctx context.Context, scope, key string, status int, body []byte) error {
	var b any
	if len(body) > 0 && json.Valid(body) {
		b = body
	}
	_, err := s.Pool.Exec(ctx,
		`UPDATE idempotency_keys SET response_status=$3, response_body=$4::jsonb WHERE scope=$1 AND key=$2`, scope, key, status, b)
	return err
}

// Middleware trả middleware cho scope ('pos.order' | 'store.order' | 'payment' …).
func (s *Store) Middleware(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s.serve(scope, next, w, r)
		})
	}
}

func (s *Store) serve(scope string, next http.Handler, w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get(Header)
	if _, err := uuid.Parse(key); err != nil {
		msg := "header is required"
		if key != "" {
			msg = "must be a UUID"
		}
		httpx.WriteProblem(w, httpx.Validation(httpx.FieldError{Field: Header, Message: msg}))
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, httpx.MaxBodyBytes))
	if err != nil {
		httpx.WriteProblem(w, httpx.Validation(httpx.FieldError{Field: "body", Message: "cannot read body or too large"}))
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	sum := sha256.New()
	sum.Write([]byte(r.Method + " " + r.URL.Path + "\n"))
	sum.Write(body)
	hash := hex.EncodeToString(sum.Sum(nil))
	ctx := r.Context()

	deadline := time.Now().Add(s.WaitTimeout)
	for {
		ok, err := s.claim(ctx, scope, key, hash)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if ok {
			s.run(ctx, scope, key, next, w, r)
			return
		}
		cur, err := s.get(ctx, scope, key)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		switch {
		case cur == nil:
			continue // bị xóa giữa chừng -> claim lại
		case cur.expired:
			_, _ = s.Pool.Exec(ctx, `DELETE FROM idempotency_keys WHERE scope=$1 AND key=$2 AND request_hash=$3`, scope, key, cur.hash)
			continue
		case cur.hash != hash:
			httpx.WriteProblem(w, httpx.Conflict(httpx.CodeIdempotencyConflict, "Idempotency-Key đã dùng cho request khác",
				"the same Idempotency-Key was used with a different request"))
			return
		case cur.status != nil:
			replay(w, *cur.status, cur.body)
			return
		case cur.stale:
			s.release(ctx, scope, key) // chủ claim đã chết
			continue
		}
		if time.Now().After(deadline) {
			httpx.WriteProblem(w, httpx.Conflict(httpx.CodeConflict, "Request đang được xử lý", "a request with this Idempotency-Key is still in progress"))
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.PollInterval):
		}
	}
}

func (s *Store) run(ctx context.Context, scope, key string, next http.Handler, w http.ResponseWriter, r *http.Request) {
	rec := &recorder{ResponseWriter: w, status: http.StatusOK}
	done := false
	defer func() {
		if !done { // panic hoặc không lưu được -> giải phóng để client thử lại
			s.release(context.WithoutCancel(ctx), scope, key)
		}
	}()
	next.ServeHTTP(rec, r)
	bg := context.WithoutCancel(ctx)
	if rec.status >= 200 && rec.status < 300 {
		if err := s.finish(bg, scope, key, rec.status, rec.buf.Bytes()); err == nil {
			done = true
		}
		return
	}
	// không phải 2xx: giải phóng (deferred) để retry cùng key được xử lý lại
}

func replay(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set(ReplayedHeader, "true")
	if len(body) > 0 {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(status)
	if len(body) > 0 {
		_, _ = w.Write(body)
	}
}

type recorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	buf         bytes.Buffer
}

func (r *recorder) WriteHeader(code int) {
	if !r.wroteHeader {
		r.status, r.wroteHeader = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	r.wroteHeader = true
	if r.buf.Len() < httpx.MaxBodyBytes {
		r.buf.Write(b)
	}
	return r.ResponseWriter.Write(b)
}
