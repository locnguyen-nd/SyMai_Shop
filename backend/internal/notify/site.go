package notify

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/outbox"
)

// SiteDeploy gọi Cloudflare Pages deploy hook (settings.site_deploy_hook_url) khi nội dung storefront đổi.
// Chưa cấu hình URL thì bỏ qua êm (event SENT, không DEAD). Debounce 2 phút do outbox.EnqueueSiteRebuild (next_attempt_at).
type SiteDeploy struct {
	Pool *pgxpool.Pool
	HTTP *http.Client
}

// Channel implements outbox.Notifier.
func (d *SiteDeploy) Channel() string { return outbox.ChannelSite }

// Send implements outbox.Notifier.
func (d *SiteDeploy) Send(ctx context.Context, ev outbox.Event) error {
	if ev.Type != outbox.EventSiteRebuild {
		return fmt.Errorf("%w: unexpected event %q on site channel", outbox.ErrPermanent, ev.Type)
	}
	var hook string
	if !settingJSON(ctx, d.Pool, "site_deploy_hook_url", &hook) || trimStr(hook) == "" {
		return nil // chưa cấu hình: bỏ qua
	}
	hook = trimStr(hook)
	u, err := url.Parse(hook)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("%w: site_deploy_hook_url must be an https URL", outbox.ErrPermanent)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hook, nil)
	if err != nil {
		return fmt.Errorf("%w: bad deploy hook request", outbox.ErrPermanent)
	}
	hc := d.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("deploy hook: %s", sanitizeErr(err)) // không lộ URL (chứa token)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return fmt.Errorf("deploy hook: http %d", resp.StatusCode)
	default:
		return fmt.Errorf("%w: deploy hook http %d", outbox.ErrPermanent, resp.StatusCode)
	}
}
