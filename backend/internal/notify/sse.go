package notify

import (
	"context"

	"github.com/symaishop/symaishop/internal/outbox"
)

// SSE là Notifier đẩy event vào Hub; client đang nối nhận ngay, client nối lại nhận theo Last-Event-ID.
type SSE struct{ Hub *Hub }

// Channel implements outbox.Notifier.
func (s *SSE) Channel() string { return "sse" }

// Send phát event (tên = event_type, data = payload JSON).
func (s *SSE) Send(_ context.Context, ev outbox.Event) error {
	s.Hub.Publish(ev.Type, ev.Payload)
	return nil
}
