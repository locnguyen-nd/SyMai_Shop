package notify

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Mount gắn route thông báo vào /v1.
func Mount(r chi.Router, s *Service, tm *auth.TokenManager) {
	authn := auth.Authenticate(tm)
	owner := auth.RequireRole(auth.RoleOwner)
	r.Post("/webhooks/zalo-bot", s.ZaloWebhook)
	r.Get("/events/stream", s.Stream) // xác thực bằng ticket
	r.Group(func(g chi.Router) {
		g.Use(authn)
		g.Get("/push/vapid-key", httpx.Handle(s.VAPIDKey))
		g.Post("/push/subscriptions", httpx.Handle(s.Subscribe))
		g.Delete("/push/subscriptions", httpx.Handle(s.Unsubscribe))
		g.Post("/events/ticket", httpx.Handle(s.Ticket))
		g.Group(func(o chi.Router) {
			o.Use(owner)
			o.Post("/notifications/test", httpx.Handle(s.Test))
			o.Post("/notifications/zalo-bot/pairing-code", httpx.Handle(s.PairingCode))
			o.Get("/admin/outbox", httpx.Handle(s.ListOutbox))
			o.Post("/admin/outbox/{id}/retry", httpx.Handle(s.RetryOutbox))
		})
	})
}

// ---- Web Push ----

func (s *Service) VAPIDKey(w http.ResponseWriter, r *http.Request) error {
	pub, _, err := s.Push.VAPIDKeys(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"public_key": pub})
	return nil
}

func (s *Service) Subscribe(w http.ResponseWriter, r *http.Request) error {
	p, _ := auth.FromContext(r.Context())
	var in struct {
		Endpoint  string                        `json:"endpoint"`
		Keys      struct{ P256dh, Auth string } `json:"keys"`
		UserAgent string                        `json:"user_agent"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	var errs []httpx.FieldError
	if !strings.HasPrefix(in.Endpoint, "https://") || len(in.Endpoint) > 2000 {
		errs = append(errs, httpx.FieldError{Field: "endpoint", Message: "phải là URL https"})
	}
	if in.Keys.P256dh == "" || in.Keys.Auth == "" || len(in.Keys.P256dh) > 200 || len(in.Keys.Auth) > 100 {
		errs = append(errs, httpx.FieldError{Field: "keys", Message: "thiếu p256dh/auth"})
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	ua := in.UserAgent
	if len(ua) > 300 {
		ua = ua[:300]
	}
	_, err := s.Pool.Exec(r.Context(), `
		INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, user_agent) VALUES ($1,$2,$3,$4,NULLIF($5,''))
		ON CONFLICT (endpoint) DO UPDATE SET user_id=EXCLUDED.user_id, p256dh=EXCLUDED.p256dh, auth=EXCLUDED.auth,
		  user_agent=EXCLUDED.user_agent, failed_count=0`, p.UserID, in.Endpoint, in.Keys.P256dh, in.Keys.Auth, ua)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]bool{"ok": true})
	return nil
}

func (s *Service) Unsubscribe(w http.ResponseWriter, r *http.Request) error {
	p, _ := auth.FromContext(r.Context())
	ep := r.URL.Query().Get("endpoint")
	if ep == "" {
		return httpx.Validation(httpx.FieldError{Field: "endpoint", Message: "bắt buộc"})
	}
	if _, err := s.Pool.Exec(r.Context(), `DELETE FROM push_subscriptions WHERE endpoint=$1 AND user_id=$2`, ep, p.UserID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---- Test ----

type testResult struct {
	Channel string  `json:"channel"`
	OK      bool    `json:"ok"`
	Error   *string `json:"error"`
}

func (s *Service) Test(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	text := "🔔 Tin thử từ Sỹ Mai Shop " + s.Now().In(vnLoc()).Format("15:04 02/01")
	run := func(ch string, f func() error) testResult {
		res := testResult{Channel: ch, OK: true}
		if err := f(); err != nil {
			msg := err.Error()
			res.OK, res.Error = false, &msg
		}
		return res
	}
	out := []testResult{
		run("zalo_bot", func() error { return s.Zalo.SendText(ctx, text) }),
		run("webpush", func() error { return s.Push.SendText(ctx, text) }),
		run("sse", func() error {
			d, _ := json.Marshal(map[string]string{"text": text})
			s.Hub.Publish("notification.test", d)
			return nil
		}),
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func vnLoc() *time.Location {
	if l, err := time.LoadLocation("Asia/Ho_Chi_Minh"); err == nil {
		return l
	}
	return time.FixedZone("ICT", 7*3600)
}

// ---- Outbox admin ----

func (s *Service) ListOutbox(w http.ResponseWriter, r *http.Request) error {
	st := r.URL.Query().Get("status")
	if st == "" {
		st = "DEAD"
	}
	switch st {
	case "PENDING", "PROCESSING", "SENT", "DEAD":
	default:
		return httpx.Validation(httpx.FieldError{Field: "status", Message: "PENDING|PROCESSING|SENT|DEAD"})
	}
	// limit/cursor tùy chọn (cursor = id cuối trang trước); không gửi → mảng tối đa 200 như cũ.
	pg, err := httpx.ParsePage(r.URL.Query(), 200, 200)
	if err != nil {
		return err
	}
	fetch := 200
	if pg.Paged {
		fetch = pg.Limit + 1
	}
	rows, err := s.Pool.Query(r.Context(), `
		SELECT id, event_type, channel, status::text, attempts, last_error, payload, next_attempt_at, created_at, sent_at
		FROM outbox_events WHERE status=$1::outbox_status AND ($2::bigint = 0 OR id < $2) ORDER BY id DESC LIMIT $3`, st, pg.After, fetch)
	if err != nil {
		return err
	}
	defer rows.Close()
	type item struct {
		ID            int64           `json:"id"`
		EventType     string          `json:"event_type"`
		Channel       string          `json:"channel"`
		Status        string          `json:"status"`
		Attempts      int             `json:"attempts"`
		LastError     *string         `json:"last_error"`
		Payload       json.RawMessage `json:"payload"`
		NextAttemptAt time.Time       `json:"next_attempt_at"`
		CreatedAt     time.Time       `json:"created_at"`
		SentAt        *time.Time      `json:"sent_at"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.EventType, &it.Channel, &it.Status, &it.Attempts, &it.LastError, &it.Payload, &it.NextAttemptAt, &it.CreatedAt, &it.SentAt); err != nil {
			return err
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if pg.Paged {
		keep, next := pg.Trim(len(out), func(i int) int64 { return out[i].ID })
		httpx.WritePage(w, out[:keep], next)
		return nil
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) RetryOutbox(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return httpx.NotFound("outbox event not found")
	}
	tag, err := s.Pool.Exec(r.Context(), `UPDATE outbox_events SET status='PENDING', attempts=0, next_attempt_at=now(), processing_at=NULL WHERE id=$1 AND status='DEAD'`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var st string
		if err := s.Pool.QueryRow(r.Context(), `SELECT status::text FROM outbox_events WHERE id=$1`, id).Scan(&st); errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("outbox event not found")
		}
		return httpx.Conflict("NOT_DEAD", "Sự kiện không ở trạng thái DEAD", "")
	}
	_, _ = s.Pool.Exec(r.Context(), `SELECT pg_notify('outbox','')`)
	w.WriteHeader(http.StatusAccepted)
	return nil
}

// ---- Zalo Bot pairing + webhook ----

const pairingTTL = 10 * time.Minute

func (s *Service) PairingCode(w http.ResponseWriter, r *http.Request) error {
	p, _ := auth.FromContext(r.Context())
	uid := p.UserID
	if r.ContentLength != 0 {
		var in struct {
			UserID int64 `json:"user_id"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		if in.UserID > 0 {
			var ok bool
			if err := s.Pool.QueryRow(r.Context(), `SELECT is_active FROM users WHERE id=$1`, in.UserID).Scan(&ok); err != nil || !ok {
				return httpx.Validation(httpx.FieldError{Field: "user_id", Message: "người dùng không tồn tại hoặc đã khóa"})
			}
			uid = in.UserID
		}
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	exp := s.Now().Add(pairingTTL)
	val, _ := json.Marshal(map[string]any{"user_id": uid, "expires_at": exp})
	ctx := r.Context()
	_, _ = s.Pool.Exec(ctx, `DELETE FROM settings WHERE key LIKE 'notify.pairing.%' AND (value->>'expires_at')::timestamptz < now()`)
	if _, err := s.Pool.Exec(ctx, `INSERT INTO settings (key, value, updated_by) VALUES ($1,$2,$3) ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`,
		"notify.pairing."+code, val, p.UserID); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"code": code, "expires_at": exp})
	return nil
}

var reDangKy = regexp.MustCompile(`^/dangky(?:@\S+)?\s+(\d{6})\s*$`)

// ZaloWebhook nhận update từ Zalo Bot. Luôn 200 nhanh (trừ sai secret -> 401); trả lời bằng outbox, không gọi HTTP ngoài.
func (s *Service) ZaloWebhook(w http.ResponseWriter, r *http.Request) {
	secret := s.Cfg.ZaloWebhookSecret
	got := r.Header.Get("X-Bot-Api-Secret-Token")
	if secret == "" || subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
		httpx.WriteProblem(w, httpx.Unauthorized("invalid secret"))
		return
	}
	var up struct {
		Result struct {
			Message zaloMessage `json:"message"`
		} `json:"result"`
		Message zaloMessage `json:"message"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&up); err == nil {
		m := up.Result.Message
		if m.Text == "" {
			m = up.Message
		}
		if err := s.handleZaloMessage(r.Context(), m); err != nil {
			s.Log.Error("zalo webhook failed", "err", err)
		}
	}
	w.WriteHeader(http.StatusOK)
}

type zaloMessage struct {
	Text string `json:"text"`
	Chat struct {
		ID any `json:"id"`
	} `json:"chat"`
}

func (s *Service) handleZaloMessage(ctx context.Context, m zaloMessage) error {
	chatID := ""
	switch v := m.Chat.ID.(type) {
	case string:
		chatID = v
	case float64:
		chatID = strconv.FormatInt(int64(v), 10)
	}
	sub := reDangKy.FindStringSubmatch(strings.TrimSpace(m.Text))
	if chatID == "" || sub == nil {
		return nil
	}
	reply := func(tx pgx.Tx, text string) error {
		payload, _ := json.Marshal(map[string]string{"chat_id": chatID, "text": text})
		_, err := tx.Exec(ctx, `INSERT INTO outbox_events (event_type, channel, payload) VALUES ('zalo.reply','zalo_bot',$1)`, payload)
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var raw []byte
	err = tx.QueryRow(ctx, `DELETE FROM settings WHERE key=$1 RETURNING value`, "notify.pairing."+sub[1]).Scan(&raw) // dùng 1 lần
	if errors.Is(err, pgx.ErrNoRows) {
		if err := reply(tx, "Mã không đúng hoặc đã hết hạn. Nhờ chủ shop tạo mã mới."); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	var pc struct {
		UserID    int64     `json:"user_id"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if json.Unmarshal(raw, &pc) != nil || !s.Now().Before(pc.ExpiresAt) {
		if err := reply(tx, "Mã không đúng hoặc đã hết hạn. Nhờ chủ shop tạo mã mới."); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO settings (key, value) VALUES ($1,'[]') ON CONFLICT (key) DO NOTHING`, SettingZaloRecipients); err != nil {
		return err
	}
	var cur []byte
	if err := tx.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1 FOR UPDATE`, SettingZaloRecipients).Scan(&cur); err != nil {
		return err
	}
	var rs []ZaloRecipient
	_ = json.Unmarshal(cur, &rs)
	out := rs[:0:0]
	for _, x := range rs {
		if x.ChatID != chatID {
			out = append(out, x)
		}
	}
	out = append(out, ZaloRecipient{UserID: pc.UserID, ChatID: chatID})
	nb, _ := json.Marshal(out)
	if _, err := tx.Exec(ctx, `UPDATE settings SET value=$2, updated_at=now() WHERE key=$1`, SettingZaloRecipients, nb); err != nil {
		return err
	}
	if err := reply(tx, "✅ Đã đăng ký nhận thông báo Sỹ Mai Shop."); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---- SSE ----

type ticketInfo struct {
	p   auth.Principal
	exp time.Time
}

type tickets struct {
	mu sync.Mutex
	m  map[string]ticketInfo
}

func newTickets() *tickets { return &tickets{m: map[string]ticketInfo{}} }

// TicketTTL là thời hạn ticket mở stream.
const TicketTTL = 60 * time.Second

func (s *Service) Ticket(w http.ResponseWriter, r *http.Request) error {
	p, _ := auth.FromContext(r.Context())
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	tk := base64.RawURLEncoding.EncodeToString(b)
	now := s.Now()
	s.tickets.mu.Lock()
	for k, v := range s.tickets.m {
		if now.After(v.exp) {
			delete(s.tickets.m, k)
		}
	}
	s.tickets.m[tk] = ticketInfo{p: p, exp: now.Add(TicketTTL)}
	s.tickets.mu.Unlock()
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"ticket": tk, "expires_at": now.Add(TicketTTL)})
	return nil
}

func (s *Service) validTicket(tk string) bool {
	s.tickets.mu.Lock()
	defer s.tickets.mu.Unlock()
	v, ok := s.tickets.m[tk]
	if ok && s.Now().After(v.exp) {
		delete(s.tickets.m, tk)
		return false
	}
	return ok
}

// Stream là GET /events/stream: SSE, heartbeat, replay theo Last-Event-ID (5 phút).
func (s *Service) Stream(w http.ResponseWriter, r *http.Request) {
	if !s.validTicket(r.URL.Query().Get("ticket")) {
		httpx.WriteProblem(w, httpx.Unauthorized("invalid or expired ticket"))
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		httpx.WriteProblem(w, httpx.Internal())
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{}) // WriteTimeout của server không được cắt stream
	last, _ := strconv.ParseInt(firstNonEmpty(r.Header.Get("Last-Event-ID"), r.URL.Query().Get("last_event_id")), 10, 64)
	ch, missed, cancel := s.Hub.Subscribe(last)
	defer cancel()
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform") // no-transform: Cloudflare/proxy không nén/đệm stream
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, "retry: 3000\n\n")
	for _, e := range missed {
		writeSSE(w, e)
	}
	fl.Flush()
	hb := time.NewTicker(s.Cfg.Heartbeat)
	defer hb.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e := <-ch:
			writeSSE(w, e)
		case <-hb.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
		}
		fl.Flush()
	}
}

func writeSSE(w http.ResponseWriter, e HubEvent) {
	data := strings.ReplaceAll(string(e.Data), "\n", " ")
	_, _ = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", e.ID, e.Name, data)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
