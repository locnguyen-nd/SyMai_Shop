package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/symaishop/symaishop/internal/outbox"
)

// SettingZaloRecipients là khóa settings chứa mảng {user_id, chat_id}.
const SettingZaloRecipients = "notify.zalo_bot_recipients"

// ZaloRecipient là một người nhận tin Zalo Bot.
type ZaloRecipient struct {
	UserID int64  `json:"user_id"`
	ChatID string `json:"chat_id"`
}

// ZaloBot gửi tin qua Zalo Bot API: POST {base}/bot<TOKEN>/sendMessage {chat_id,text}.
type ZaloBot struct {
	Pool querier
	Cfg  Config
	HTTP *http.Client
}

// Channel implements outbox.Notifier.
func (z *ZaloBot) Channel() string { return "zalo_bot" }

func (z *ZaloBot) token(ctx context.Context) string {
	var t string
	if settingJSON(ctx, z.Pool, "notify_zalo_bot_token", &t) && trimStr(t) != "" {
		return trimStr(t)
	}
	return z.Cfg.ZaloTokenEnv
}

// Recipients đọc danh sách chat_id đã đăng ký.
func (z *ZaloBot) Recipients(ctx context.Context) []ZaloRecipient {
	var rs []ZaloRecipient
	settingJSON(ctx, z.Pool, SettingZaloRecipients, &rs)
	return rs
}

// Send gửi tin cho mọi người nhận (hoặc riêng chat_id nếu payload là zalo.reply). Chưa cấu hình -> bỏ qua (nil).
func (z *ZaloBot) Send(ctx context.Context, ev outbox.Event) error {
	// Zalo chỉ báo ĐƠN MỚI (và trả lời hội thoại); các sự kiện khác (cập nhật đơn, nhận CK, chốt ca...) đi kênh khác.
	if ev.Type != "order.created" && ev.Type != "zalo.reply" {
		return nil
	}
	token := z.token(ctx)
	if token == "" {
		return nil
	}
	var chats []string
	var text string
	if ev.Type == "zalo.reply" {
		var p struct {
			ChatID string `json:"chat_id"`
			Text   string `json:"text"`
		}
		if err := json.Unmarshal(ev.Payload, &p); err != nil || p.ChatID == "" {
			return fmt.Errorf("%w: bad zalo.reply payload", outbox.ErrPermanent)
		}
		chats, text = []string{p.ChatID}, p.Text
	} else {
		for _, r := range z.Recipients(ctx) {
			chats = append(chats, r.ChatID)
		}
		text = Compose(ctx, z.Pool, z.Cfg.POSBaseURL, ev).Text
	}
	return z.sendAll(ctx, token, chats, text)
}

// SendText gửi một đoạn text (dùng cho /notifications/test); trả lỗi nếu chưa cấu hình.
func (z *ZaloBot) SendText(ctx context.Context, text string) error {
	token := z.token(ctx)
	if token == "" {
		return errors.New("chưa cấu hình token Zalo Bot")
	}
	rs := z.Recipients(ctx)
	if len(rs) == 0 {
		return errors.New("chưa có người nhận (chưa /dangky)")
	}
	chats := make([]string, len(rs))
	for i, r := range rs {
		chats[i] = r.ChatID
	}
	err := z.sendAll(ctx, token, chats, text)
	if errors.Is(err, outbox.ErrPermanent) {
		return errors.New(strings.TrimPrefix(err.Error(), outbox.ErrPermanent.Error()+": "))
	}
	return err
}

func (z *ZaloBot) sendAll(ctx context.Context, token string, chats []string, text string) error {
	var transient, permanent []string
	for _, c := range chats {
		perm, err := z.sendOne(ctx, token, c, text)
		switch {
		case err == nil:
		case perm:
			permanent = append(permanent, err.Error())
		default:
			transient = append(transient, err.Error())
		}
	}
	if len(transient) > 0 {
		return errors.New(strings.Join(transient, "; "))
	}
	if len(permanent) > 0 {
		return fmt.Errorf("%w: %s", outbox.ErrPermanent, strings.Join(permanent, "; "))
	}
	return nil
}

// sendOne trả (permanent, err): 4xx (trừ 429) là lỗi vĩnh viễn; mạng/5xx/429 thử lại.
func (z *ZaloBot) sendOne(ctx context.Context, token, chatID, text string) (bool, error) {
	body, _ := json.Marshal(map[string]string{"chat_id": chatID, "text": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(z.Cfg.ZaloAPIBase, "/")+"/bot"+token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return true, errors.New("zalo sendMessage: bad request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := z.HTTP.Do(req)
	if err != nil {
		return false, fmt.Errorf("zalo sendMessage: %s", sanitizeErr(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 == 2 {
		return false, nil
	}
	perm := resp.StatusCode/100 == 4 && resp.StatusCode != http.StatusTooManyRequests
	return perm, fmt.Errorf("zalo sendMessage: HTTP %d", resp.StatusCode)
}
