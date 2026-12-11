// Package store phục vụ API công khai của storefront (/store/*): catalog, availability, đặt hàng web, tra cứu đơn, sự kiện funnel.
package store

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
)

// CacheShort là Cache-Control cho dữ liệu công khai (CDN 60s).
const CacheShort = "public, s-maxage=60, stale-while-revalidate=300"

// Config là cấu hình runtime của storefront API.
type Config struct {
	PublicBaseURL    string   // R2_PUBLIC_BASE_URL (ảnh)
	TurnstileSecret  string   // TURNSTILE_SECRET; rỗng + không production -> bỏ qua verify
	TurnstileURL     string   // mặc định siteverify của Cloudflare
	Production       bool     // APP_ENV=production: thiếu secret thì từ chối đặt hàng
	AllowedOrigins   []string // STORE_ALLOWED_ORIGINS; rỗng = không kiểm Origin (dev)
	HTTP             *http.Client
	OrderLimitPhone  int    // đơn WEB / giờ / SĐT (mặc định 5)
	OrderLimitIP     int    // đơn WEB / giờ / IP (mặc định 20)
	EventsLimitPerIP int    // yêu cầu /store/events / phút / IP (mặc định 120)
	RedeemSecret     string // STORE_REDEEM_SECRET: khóa ký redeem_token; rỗng = khóa ngẫu nhiên theo tiến trình
}

// ConfigFromEnv đọc cấu hình từ biến môi trường.
func ConfigFromEnv(getenv func(string) string) Config {
	var origins []string
	for _, o := range strings.Split(getenv("STORE_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			origins = append(origins, o)
		}
	}
	return Config{
		PublicBaseURL:   strings.TrimRight(getenv("R2_PUBLIC_BASE_URL"), "/"),
		TurnstileSecret: getenv("TURNSTILE_SECRET"),
		RedeemSecret:    getenv("STORE_REDEEM_SECRET"),
		Production:      getenv("APP_ENV") == "production",
		AllowedOrigins:  origins,
	}
}

// Service giữ pool và trạng thái bộ nhớ (rate limit, hàng đợi sự kiện).
type Service struct {
	pool *pgxpool.Pool
	log  *slog.Logger
	cfg  Config
	now  func() time.Time

	lookupLim *limiter
	eventsLim *limiter
	quoteLim  *limiter

	evOnce sync.Once
	evCh   chan []eventRow
	evWG   sync.WaitGroup

	redeemOnce   sync.Once
	redeemSecret []byte

	flagMu  sync.Mutex
	flagVal bool
	flagAt  time.Time
}

// NewService tạo Service với mặc định hợp lý.
func NewService(pool *pgxpool.Pool, log *slog.Logger, cfg Config) *Service {
	if cfg.TurnstileURL == "" {
		cfg.TurnstileURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 4 * time.Second}
	}
	if cfg.OrderLimitPhone <= 0 {
		cfg.OrderLimitPhone = 5
	}
	if cfg.OrderLimitIP <= 0 {
		cfg.OrderLimitIP = 20
	}
	if cfg.EventsLimitPerIP <= 0 {
		cfg.EventsLimitPerIP = 120
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{pool: pool, log: log, cfg: cfg, now: time.Now, lookupLim: newLimiter(), eventsLim: newLimiter(), quoteLim: newLimiter()}
}

// SetClock thay đồng hồ (test).
func (s *Service) SetClock(f func() time.Time) { s.now = f }

// Mount gắn các route /store/* (đường dẫn đầy đủ để module B-12 gắn thêm /store/home… không đụng nhau).
func Mount(r chi.Router, svc *Service, idem *idempotency.Store) {
	c := svc.cors
	r.With(c).Get("/store/catalog", httpx.Handle(svc.handleCatalog))
	r.With(c).Get("/store/availability", httpx.Handle(svc.handleAvailability))
	r.With(c).Get("/store/products/{slug}", httpx.Handle(svc.handleProduct))
	r.With(c).Get("/store/orders/lookup", httpx.Handle(svc.handleLookup))
	r.With(c).Get("/store/home", httpx.Handle(svc.handleHome))
	r.With(c).Get("/store/promotions", httpx.Handle(svc.handlePromotions))
	r.With(c).Get("/store/promotions/{slug}", httpx.Handle(svc.handlePromotion))
	r.With(c).Get("/store/posts", httpx.Handle(svc.handlePosts))
	r.With(c).Get("/store/posts/{slug}", httpx.Handle(svc.handlePost))
	r.With(c).Get("/store/pages/{slug}", httpx.Handle(svc.handlePage))
	r.With(c, idem.Middleware("store.order")).Post("/store/orders", httpx.Handle(svc.handleCreateOrder))
	r.With(c).Post("/store/events", httpx.Handle(svc.handleEvents))
	r.With(c).Post("/store/loyalty/lookup", httpx.Handle(svc.handleLoyaltyLookup))
	r.With(c).Post("/store/cart/quote", httpx.Handle(svc.handleQuote))
	r.With(c).Post("/store/vouchers/validate", httpx.Handle(svc.handleVoucherValidate))
	r.Options("/store/*", svc.preflight)
}

func (s *Service) originAllowed(origin string) bool {
	if origin == "" || len(s.cfg.AllowedOrigins) == 0 {
		return true
	}
	for _, o := range s.cfg.AllowedOrigins {
		if strings.EqualFold(o, origin) {
			return true
		}
	}
	return false
}

func (s *Service) setCORS(w http.ResponseWriter, r *http.Request) {
	if o := r.Header.Get("Origin"); o != "" && s.originAllowed(o) {
		w.Header().Set("Access-Control-Allow-Origin", o)
		w.Header().Add("Vary", "Origin")
	}
}

func (s *Service) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.setCORS(w, r)
		next.ServeHTTP(w, r)
	})
}

func (s *Service) preflight(w http.ResponseWriter, r *http.Request) {
	if !s.originAllowed(r.Header.Get("Origin")) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	s.setCORS(w, r)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key")
	w.Header().Set("Access-Control-Max-Age", "86400")
	w.WriteHeader(http.StatusNoContent)
}

// clientIP lấy IP từ RemoteAddr (middleware RealIP đã áp X-Forwarded-For nếu có).
func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		h = r.RemoteAddr
	}
	if ip := net.ParseIP(strings.TrimSpace(h)); ip != nil {
		return ip.String()
	}
	return ""
}

func fieldErr(field, msg string) error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

func tooMany(detail string) *httpx.Error {
	return httpx.New(http.StatusTooManyRequests, httpx.CodeRateLimited, "Quá nhiều yêu cầu", detail)
}

// ---- rate limiter trong bộ nhớ (cửa sổ trượt) ----

type limiter struct {
	mu sync.Mutex
	m  map[string][]time.Time
	n  int
}

func newLimiter() *limiter { return &limiter{m: map[string][]time.Time{}} }

func (l *limiter) prune(key string, now time.Time, win time.Duration) []time.Time {
	ts := l.m[key]
	i := 0
	for i < len(ts) && now.Sub(ts[i]) >= win {
		i++
	}
	ts = ts[i:]
	if len(ts) == 0 {
		delete(l.m, key)
		return nil
	}
	l.m[key] = ts
	return ts
}

func (l *limiter) gc(now time.Time, win time.Duration) {
	l.n++
	if l.n%512 != 0 {
		return
	}
	for k := range l.m {
		l.prune(k, now, win)
	}
}

// hit ghi 1 lượt; false nếu đã vượt max trong cửa sổ.
func (l *limiter) hit(key string, max int, win time.Duration, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gc(now, win)
	ts := l.prune(key, now, win)
	if len(ts) >= max {
		return false
	}
	l.m[key] = append(ts, now)
	return true
}

// blocked: đã đủ max lượt (không ghi thêm).
func (l *limiter) blocked(key string, max int, win time.Duration, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.prune(key, now, win)) >= max
}

// add ghi 1 lượt không kiểm.
func (l *limiter) add(key string, win time.Duration, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gc(now, win)
	l.m[key] = append(l.prune(key, now, win), now)
}

// settingString đọc settings value kiểu JSON string; thiếu -> "".
func (s *Service) settingString(ctx context.Context, key string) string {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return ""
	}
	var v string
	_ = json.Unmarshal(raw, &v)
	return v
}
