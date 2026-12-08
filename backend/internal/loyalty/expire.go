package loyalty

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Hết hạn điểm (I-06) theo FIFO: mọi khoản tiêu (REDEEM/REVERSE/ADJUST âm) coi như trừ vào các khoản earn cũ nhất trước.
// Với mỗi khách: expirable = max(0, Σ earn/opening có expires_at < hôm nay − Σ khoản tiêu) − Σ EXPIRE đã ghi (tính dương),
// giới hạn bởi số dư hiện tại. Tính lại từ sổ cái nên chạy lại nhiều lần không ghi thêm gì (idempotent).

const expirableSQL = `
SELECT GREATEST(0, COALESCE(SUM(points) FILTER (WHERE type IN ('EARN','OPENING') AND points > 0 AND expires_at < $2::date), 0)
                 - COALESCE(-SUM(points) FILTER (WHERE points < 0 AND type <> 'EXPIRE'), 0))
       + COALESCE(SUM(points) FILTER (WHERE type = 'EXPIRE'), 0)
  FROM loyalty_ledger WHERE customer_id = $1`

// ExpirePoints ghi EXPIRE cho các khoản điểm đã quá hạn tại ngày VN của now; trả số khách bị trừ và tổng điểm hết hạn.
// Mỗi khách một TX (khóa customers FOR UPDATE); lỗi của một khách không chặn khách khác (trả lỗi đầu tiên).
func (s *Service) ExpirePoints(ctx context.Context, now time.Time) (customers int, points int64, err error) {
	l := now.In(vnZone)
	today := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT customer_id FROM loyalty_ledger WHERE type IN ('EARN','OPENING') AND points > 0 AND expires_at < $1::date`, today)
	if err != nil {
		return 0, 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	var first error
	for _, id := range ids {
		n, err := s.expireOne(ctx, id, today)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		if n > 0 {
			customers++
			points += n
		}
	}
	return customers, points, first
}

func (s *Service) expireOne(ctx context.Context, customerID int64, today time.Time) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var bal int64
		if err := tx.QueryRow(ctx, `SELECT points_balance FROM customers WHERE id = $1 FOR UPDATE`, customerID).Scan(&bal); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, expirableSQL, customerID, today).Scan(&n); err != nil {
			return err
		}
		n = min(n, bal)
		if n <= 0 {
			n = 0
			return nil
		}
		if _, err := tx.Exec(ctx, `INSERT INTO loyalty_ledger (customer_id, type, points, note) VALUES ($1,'EXPIRE',$2,'points expired')`, customerID, -n); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE customers SET points_balance = points_balance - $2, updated_at = now() WHERE id = $1`, customerID, n)
		return err
	})
	return n, err
}

// RunDaily chạy ExpirePoints khi khởi động (bù) rồi mỗi ngày lúc 01:00 giờ VN tới khi ctx hủy.
func (s *Service) RunDaily(ctx context.Context, onErr func(error), onDone func(customers int, points int64)) {
	run := func() {
		c, p, err := s.ExpirePoints(ctx, s.Now())
		if err != nil && ctx.Err() == nil && onErr != nil {
			onErr(err)
		}
		if c > 0 && onDone != nil {
			onDone(c, p)
		}
	}
	run()
	for {
		n := s.Now().In(vnZone)
		next := time.Date(n.Year(), n.Month(), n.Day(), 1, 0, 0, 0, vnZone)
		if !next.After(n) {
			next = next.AddDate(0, 0, 1)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(next.Sub(n)):
			run()
		}
	}
}
