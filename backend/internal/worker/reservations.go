// Package worker chứa các job nền chạy trong tiến trình API (không gọi HTTP ngoài).
package worker

import (
	"context"
	"time"
)

// ReservationExpirer hủy đơn NEW có giữ chỗ quá hạn (order.Service thỏa interface này).
type ReservationExpirer interface {
	ExpireReservations(ctx context.Context, now time.Time) (int, error)
}

// ExpireReservationsOnce chạy một lượt tại thời điểm now (đồng hồ truyền vào để test được).
func ExpireReservationsOnce(ctx context.Context, e ReservationExpirer, now func() time.Time, onErr func(error)) int {
	n, err := e.ExpireReservations(ctx, now())
	if err != nil && ctx.Err() == nil && onErr != nil {
		onErr(err)
	}
	return n
}

// RunReservationExpiry chạy lượt đầu ngay rồi lặp mỗi interval (AC5: 5 phút) tới khi ctx hủy.
func RunReservationExpiry(ctx context.Context, e ReservationExpirer, interval time.Duration, now func() time.Time, onErr func(error), onDone func(int)) {
	run := func() {
		if n := ExpireReservationsOnce(ctx, e, now, onErr); n > 0 && onDone != nil {
			onDone(n)
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}
