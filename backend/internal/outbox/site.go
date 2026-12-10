package outbox

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgconn"
)

// Hằng cho sự kiện dựng lại site tĩnh (Cloudflare Pages deploy hook).
const (
	EventSiteRebuild = "site.rebuild"
	ChannelSite      = "site"
	// SiteRebuildDebounce: sự kiện tới hạn sau chừng này; sửa liên tiếp trong lúc chờ gộp vào cùng một lần deploy.
	SiteRebuildDebounce = "2 minutes"
)

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// EnqueueSiteRebuild ghi (trong TX gọi) một outbox site.rebuild nếu chưa có dòng PENDING nào (debounce 2 phút:
// dòng mới có next_attempt_at = now()+2 phút). reason chỉ để truy vết, không chứa PII.
func EnqueueSiteRebuild(ctx context.Context, q execer, reason string) error {
	payload, _ := json.Marshal(map[string]any{"reason": reason})
	_, err := q.Exec(ctx,
		`INSERT INTO outbox_events (event_type, channel, payload, next_attempt_at)
		 SELECT $1, $2, $3::jsonb, now() + interval '`+SiteRebuildDebounce+`'
		  WHERE NOT EXISTS (SELECT 1 FROM outbox_events WHERE event_type = $1 AND status = 'PENDING')`,
		EventSiteRebuild, ChannelSite, string(payload))
	return err
}
