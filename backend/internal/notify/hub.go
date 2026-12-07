package notify

import (
	"sync"
	"time"
)

// HubEvent là một sự kiện SSE đã đánh số.
type HubEvent struct {
	ID   int64
	Name string
	Data []byte
	At   time.Time
}

// Hub phát sự kiện SSE tới mọi client và giữ lại 5 phút để client nối lại theo Last-Event-ID.
type Hub struct {
	mu     sync.Mutex
	seq    int64
	buf    []HubEvent
	subs   map[chan HubEvent]struct{}
	Keep   time.Duration
	MaxBuf int
	Now    func() time.Time
}

// NewHub tạo Hub; id khởi đầu theo thời gian để không lùi sau khi restart.
func NewHub() *Hub {
	return &Hub{seq: time.Now().UnixMicro(), subs: map[chan HubEvent]struct{}{}, Keep: 5 * time.Minute, MaxBuf: 1000, Now: time.Now}
}

// Publish ghi event vào bộ đệm và phát cho các client đang nối.
func (h *Hub) Publish(name string, data []byte) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq++
	ev := HubEvent{ID: h.seq, Name: name, Data: data, At: h.Now()}
	h.buf = append(h.buf, ev)
	h.trim(ev.At)
	for ch := range h.subs {
		select {
		case ch <- ev:
		default: // client chậm: bỏ qua, nó sẽ nối lại và replay
		}
	}
	return ev.ID
}

func (h *Hub) trim(now time.Time) {
	i := 0
	for i < len(h.buf) && now.Sub(h.buf[i].At) > h.Keep {
		i++
	}
	if over := len(h.buf) - i - h.MaxBuf; over > 0 {
		i += over
	}
	if i > 0 {
		h.buf = append([]HubEvent(nil), h.buf[i:]...)
	}
}

// Subscribe đăng ký nhận; trả kênh, các event bị lỡ (id > last, trong cửa sổ Keep) và hàm hủy.
// Đăng ký và lấy backlog trong cùng khóa nên không mất/không trùng event.
func (h *Hub) Subscribe(last int64) (<-chan HubEvent, []HubEvent, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan HubEvent, 64)
	h.subs[ch] = struct{}{}
	var missed []HubEvent
	if last > 0 {
		now := h.Now()
		for _, e := range h.buf {
			if e.ID > last && now.Sub(e.At) <= h.Keep {
				missed = append(missed, e)
			}
		}
	}
	return ch, missed, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}
