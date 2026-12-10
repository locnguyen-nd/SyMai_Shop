// Package redeem: đổi điểm loyalty khi đặt đơn (I-03, BR-14/15) — dùng chung cho /pos/orders và /store/orders.
// Tách khỏi package loyalty để order/store import được mà không vòng phụ thuộc (loyalty import order).
//
// Thứ tự dùng trong TX tạo đơn: Quote (không khóa, trước TX) -> Reserve (khóa customers FOR UPDATE + kiểm số dư,
// đặt SAU khóa product_stock và TRƯỚC daily_counters) -> Record (sau khi có orders.id).
package redeem

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Mã lỗi nghiệp vụ.
const CodeInsufficientPoints = "INSUFFICIENT_POINTS"

// MaxPoints chặn đầu vào phi lý (tránh tràn khi nhân).
const MaxPoints = 10_000_000

// Plan là kết quả Quote.
type Plan struct {
	Points   int64 // số điểm đổi
	Discount int64 // số tiền giảm (VND) = Points × loyalty_redeem_vnd_per_point
}

// Active cho biết có đổi điểm hay không.
func (p Plan) Active() bool { return p.Points > 0 }

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func fieldErr(msg string) *httpx.Error {
	return httpx.Validation(httpx.FieldError{Field: "points_redeem", Message: msg})
}

// Quote tính tiền giảm cho `points` điểm trên giá trị đơn `base` (đã trừ giảm giá dòng/đơn, trước đổi điểm).
// Tối đa loyalty_redeem_max_pct% của base. Không đụng số dư (xem Reserve).
func Quote(ctx context.Context, q rowQuerier, points, base int64) (Plan, error) {
	if points < 0 || points > MaxPoints {
		return Plan{}, fieldErr("must be between 0 and 10000000")
	}
	if points == 0 {
		return Plan{}, nil
	}
	per := auth.SettingInt(ctx, q, "loyalty_redeem_vnd_per_point")
	pct := auth.SettingInt(ctx, q, "loyalty_redeem_max_pct")
	if pct <= 0 {
		return Plan{}, fieldErr("points redemption is disabled")
	}
	disc := points * per
	if limit := base * pct / 100; disc > limit {
		return Plan{}, fieldErr("exceeds the maximum redeemable amount for this order")
	}
	return Plan{Points: points, Discount: disc}, nil
}

// Reserve khóa customers FOR UPDATE và kiểm số dư >= points (điểm âm bị chặn, I-05). 422 INSUFFICIENT_POINTS nếu thiếu.
func Reserve(ctx context.Context, tx pgx.Tx, customerID int64, p Plan) error {
	var bal int64
	err := tx.QueryRow(ctx, `SELECT points_balance FROM customers WHERE id = $1 FOR UPDATE`, customerID).Scan(&bal)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.Validation(httpx.FieldError{Field: "customer_id", Message: "customer not found"})
	}
	if err != nil {
		return err
	}
	if p.Points > bal {
		return httpx.New(422, CodeInsufficientPoints, "Không đủ điểm", "not enough loyalty points")
	}
	return nil
}

// Record ghi sổ REDEEM (idempotent theo order_id nhờ ux_loyalty_redeem_once), trừ points_balance, gắn orders.points_*.
// Phải gọi sau Reserve trong cùng TX (customers đã khóa).
func Record(ctx context.Context, tx pgx.Tx, customerID, orderID int64, p Plan, by *int64) error {
	ct, err := tx.Exec(ctx,
		`INSERT INTO loyalty_ledger (customer_id, type, points, order_id, note, created_by) VALUES ($1,'REDEEM',$2,$3,'redeem at checkout',$4)
		 ON CONFLICT (order_id) WHERE type = 'REDEEM' DO NOTHING`, customerID, -p.Points, orderID, by)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE customers SET points_balance = points_balance - $2, updated_at = now() WHERE id = $1`, customerID, p.Points); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE orders SET points_redeemed = $2, points_discount = $3 WHERE id = $1`, orderID, p.Points, p.Discount)
	return err
}

// Refund hoàn điểm đã đổi về mức `target` (tổng lũy kế cần hoàn; target >= redeemed => hoàn hết). Idempotent: chỉ ghi phần
// chênh so với tổng REFUND đã có. Trả số điểm hoàn lần này. Khóa customers FOR UPDATE.
func Refund(ctx context.Context, tx pgx.Tx, customerID, orderID int64, target func(redeemed int64) int64) (int64, error) {
	var redeemed int64
	if err := tx.QueryRow(ctx, `SELECT points_redeemed FROM orders WHERE id = $1`, orderID).Scan(&redeemed); err != nil {
		return 0, err
	}
	if redeemed <= 0 {
		return 0, nil
	}
	var bal int64
	if err := tx.QueryRow(ctx, `SELECT points_balance FROM customers WHERE id = $1 FOR UPDATE`, customerID).Scan(&bal); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	var done int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(points),0) FROM loyalty_ledger WHERE order_id = $1 AND type = 'REFUND'`, orderID).Scan(&done); err != nil {
		return 0, err
	}
	want := min(max(target(redeemed), 0), redeemed)
	delta := want - done
	if delta <= 0 {
		return 0, nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO loyalty_ledger (customer_id, type, points, order_id, note) VALUES ($1,'REFUND',$2,$3,'redeemed points refunded')`,
		customerID, delta, orderID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE customers SET points_balance = points_balance + $2, updated_at = now() WHERE id = $1`, customerID, delta); err != nil {
		return 0, err
	}
	return delta, nil
}
