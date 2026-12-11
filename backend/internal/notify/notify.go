// Package notify: các kênh thông báo của outbox (Zalo Bot, Web Push, SSE) và HTTP API tương ứng (I-02, ADR-10).
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/outbox"
)

// Config cấu hình qua biến môi trường.
type Config struct {
	POSBaseURL        string // ZALO/Web Push link: POS_BASE_URL
	ZaloAPIBase       string // ZALO_BOT_API_BASE
	ZaloTokenEnv      string // ZALO_BOT_TOKEN (dự phòng khi settings chưa có)
	ZaloWebhookSecret string // ZALO_BOT_WEBHOOK_SECRET
	VAPIDPublic       string
	VAPIDPrivate      string
	VAPIDSubject      string
	Heartbeat         time.Duration
}

// ConfigFromEnv đọc cấu hình.
func ConfigFromEnv(getenv func(string) string) Config {
	def := func(v, d string) string {
		if v == "" {
			return d
		}
		return v
	}
	return Config{
		POSBaseURL:        def(getenv("POS_BASE_URL"), "https://pos.symaishop.com"),
		ZaloAPIBase:       def(getenv("ZALO_BOT_API_BASE"), "https://bot-api.zaloplatforms.com"),
		ZaloTokenEnv:      getenv("ZALO_BOT_TOKEN"),
		ZaloWebhookSecret: getenv("ZALO_BOT_WEBHOOK_SECRET"),
		VAPIDPublic:       getenv("VAPID_PUBLIC_KEY"),
		VAPIDPrivate:      getenv("VAPID_PRIVATE_KEY"),
		VAPIDSubject:      def(getenv("VAPID_SUBJECT"), "mailto:admin@symaishop.com"),
	}
}

// Service gom ba kênh, hub SSE và handler HTTP.
type Service struct {
	Pool    *pgxpool.Pool
	Log     *slog.Logger
	Cfg     Config
	Hub     *Hub
	Zalo    *ZaloBot
	Push    *WebPush
	SSE     *SSE
	tickets *tickets
	Now     func() time.Time
}

// NewService dựng service với client HTTP mặc định (timeout 10s).
func NewService(pool *pgxpool.Pool, log *slog.Logger, cfg Config) *Service {
	if log == nil {
		log = slog.Default()
	}
	hub := NewHub()
	if cfg.Heartbeat <= 0 {
		cfg.Heartbeat = 15 * time.Second // < thời gian rảnh của Cloudflare/HTTP3 để stream không bị cắt
	}
	s := &Service{Pool: pool, Log: log, Cfg: cfg, Hub: hub, tickets: newTickets(), Now: time.Now}
	hc := &http.Client{Timeout: 10 * time.Second}
	s.Zalo = &ZaloBot{Pool: pool, Cfg: cfg, HTTP: hc}
	s.Push = &WebPush{Pool: pool, Cfg: cfg, HTTP: hc}
	s.SSE = &SSE{Hub: hub}
	return s
}

// Notifiers trả các Notifier để đăng ký vào Dispatcher.
func (s *Service) Notifiers() []outbox.Notifier {
	return []outbox.Notifier{s.Zalo, s.Push, s.SSE, &SiteDeploy{Pool: s.Pool, HTTP: &http.Client{Timeout: 10 * time.Second}}}
}

// ---- helper dùng chung ----

// sanitizeErr bỏ URL (chứa bot token) khỏi lỗi HTTP trước khi lưu/log.
func sanitizeErr(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Op + ": " + ue.Err.Error()
	}
	return err.Error()
}

func settingJSON(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, key string, dst any) bool {
	var raw []byte
	if err := q.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return false
	}
	return json.Unmarshal(raw, dst) == nil
}

func trimStr(s string) string { return strings.TrimSpace(s) }
