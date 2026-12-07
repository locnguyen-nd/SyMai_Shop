package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/outbox"
)

// WebPush gửi Web Push (VAPID) tới mọi thiết bị OWNER/STAFF đã đăng ký.
type WebPush struct {
	Pool *pgxpool.Pool
	Cfg  Config
	HTTP webpush.HTTPClient
}

// Channel implements outbox.Notifier.
func (w *WebPush) Channel() string { return "webpush" }

// VAPIDKeys trả (public, private): env, rồi settings 'notify.vapid'; chưa có -> sinh và lưu (an toàn khi chạy đồng thời).
func (w *WebPush) VAPIDKeys(ctx context.Context) (string, string, error) {
	if w.Cfg.VAPIDPublic != "" && w.Cfg.VAPIDPrivate != "" {
		return w.Cfg.VAPIDPublic, w.Cfg.VAPIDPrivate, nil
	}
	var k struct{ Public, Private string }
	read := func() bool {
		return settingJSON(ctx, w.Pool, "notify.vapid", &k) && k.Public != "" && k.Private != ""
	}
	if read() {
		return k.Public, k.Private, nil
	}
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return "", "", err
	}
	val, _ := json.Marshal(struct{ Public, Private string }{pub, priv})
	if _, err := w.Pool.Exec(ctx, `INSERT INTO settings (key, value) VALUES ('notify.vapid', $1) ON CONFLICT (key) DO NOTHING`, val); err != nil {
		return "", "", err
	}
	if !read() {
		return "", "", errors.New("vapid keys unavailable")
	}
	return k.Public, k.Private, nil
}

type pushSub struct {
	id                   int64
	endpoint, p256dh, au string
}

func (w *WebPush) subscriptions(ctx context.Context) ([]pushSub, error) {
	rows, err := w.Pool.Query(ctx, `
		SELECT ps.id, ps.endpoint, ps.p256dh, ps.auth FROM push_subscriptions ps
		JOIN users u ON u.id = ps.user_id
		WHERE u.is_active AND u.role IN ('OWNER','STAFF') ORDER BY ps.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []pushSub
	for rows.Next() {
		var s pushSub
		if err := rows.Scan(&s.id, &s.endpoint, &s.p256dh, &s.au); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Send soạn tin và gửi cho mọi thiết bị. Chưa có thiết bị -> nil. 404/410 -> xóa subscription.
func (w *WebPush) Send(ctx context.Context, ev outbox.Event) error {
	msg := Compose(ctx, w.Pool, w.Cfg.POSBaseURL, ev)
	body := msg.Text
	if i := strings.Index(body, "\n"); i > 0 { // thân thông báo gọn: dòng "Tổng"/đầu tiên
		body = firstLineWith(body, "Tổng:", body[:i])
	}
	payload, _ := json.Marshal(map[string]string{"title": msg.Title, "body": body, "url": msg.URL, "tag": msg.Title})
	_, err := w.deliver(ctx, payload)
	return err
}

func firstLineWith(text, prefix, def string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, prefix) {
			return l
		}
	}
	return def
}

// SendText gửi tin thử; trả lỗi nếu không có thiết bị nào.
func (w *WebPush) SendText(ctx context.Context, text string) error {
	payload, _ := json.Marshal(map[string]string{"title": "Sỹ Mai Shop", "body": text, "url": "/", "tag": "test"})
	n, err := w.deliver(ctx, payload)
	if err == nil && n == 0 {
		return errors.New("chưa có thiết bị nào đăng ký Web Push")
	}
	return err
}

func (w *WebPush) deliver(ctx context.Context, payload []byte) (sent int, err error) {
	subs, err := w.subscriptions(ctx)
	if err != nil {
		return 0, err
	}
	if len(subs) == 0 {
		return 0, nil
	}
	pub, priv, err := w.VAPIDKeys(ctx)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", outbox.ErrPermanent, err)
	}
	var transient []string
	for _, s := range subs {
		resp, err := webpush.SendNotificationWithContext(ctx, payload,
			&webpush.Subscription{Endpoint: s.endpoint, Keys: webpush.Keys{P256dh: s.p256dh, Auth: s.au}},
			&webpush.Options{HTTPClient: w.HTTP, Subscriber: w.Cfg.VAPIDSubject, VAPIDPublicKey: pub, VAPIDPrivateKey: priv, TTL: 3600, Urgency: webpush.UrgencyHigh})
		if err != nil {
			// khóa subscription hỏng (không giải mã được) -> không bao giờ gửi được
			if strings.Contains(err.Error(), "decode") || strings.Contains(err.Error(), "illegal base64") || strings.Contains(err.Error(), "Unmarshal") {
				_, _ = w.Pool.Exec(ctx, `UPDATE push_subscriptions SET failed_count=failed_count+1 WHERE id=$1`, s.id)
				continue
			}
			transient = append(transient, "push: "+sanitizeErr(err))
			continue
		}
		code := resp.StatusCode
		_ = resp.Body.Close()
		switch {
		case code == http.StatusNotFound || code == http.StatusGone:
			_, _ = w.Pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE id=$1`, s.id)
		case code/100 == 2:
			sent++
			_, _ = w.Pool.Exec(ctx, `UPDATE push_subscriptions SET last_ok_at=now(), failed_count=0 WHERE id=$1`, s.id)
		case code == http.StatusTooManyRequests || code/100 == 5:
			transient = append(transient, fmt.Sprintf("push: HTTP %d", code))
		default: // 400/401/403...: subscription/VAPID sai
			_, _ = w.Pool.Exec(ctx, `UPDATE push_subscriptions SET failed_count=failed_count+1 WHERE id=$1`, s.id)
		}
	}
	if len(transient) > 0 {
		return sent, errors.New(strings.Join(transient, "; "))
	}
	return sent, nil
}
