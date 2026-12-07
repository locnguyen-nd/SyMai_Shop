// Package orderref cấp trước mã đơn (BR-08) cho màn chờ VietQR: POST /pos/vietqr cấp ref, checkout dùng lại ref làm orders.code.
package orderref

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// TTL là thời gian sống của ref (spec: 30 phút).
const TTL = 30 * time.Minute

var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// Day trả ngày VN của now dưới dạng 00:00 UTC (khóa của daily_counters).
func Day(now time.Time) time.Time {
	n := now.In(vnZone)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// NextCode cấp mã đơn kế tiếp của ngày (SMyyMMddNNNN). Gọi cuối TX để giữ lock daily_counters ngắn nhất.
func NextCode(ctx context.Context, tx pgx.Tx, day time.Time) (string, error) {
	var seq int
	if err := tx.QueryRow(ctx,
		`INSERT INTO daily_counters (scope, day, value) VALUES ('order', $1, 1)
		 ON CONFLICT (scope, day) DO UPDATE SET value = daily_counters.value + 1 RETURNING value`, day).Scan(&seq); err != nil {
		return "", err
	}
	return fmt.Sprintf("SM%s%04d", day.Format("060102"), seq), nil
}

// ErrInvalid: ref không phải của người dùng, đã dùng hoặc hết hạn.
func errInvalid() *httpx.Error {
	return httpx.Conflict(httpx.CodeConflict, "Mã đơn (order_ref) không hợp lệ", "order_ref is unknown, expired, already used or issued to another user")
}

// Issue cấp ref mới cho userID với số tiền amount.
func Issue(ctx context.Context, pool *pgxpool.Pool, userID, amount int64, now time.Time) (string, time.Time, error) {
	var code string
	exp := now.Add(TTL)
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		c, err := NextCode(ctx, tx, Day(now))
		if err != nil {
			return err
		}
		code = c
		_, err = tx.Exec(ctx, `INSERT INTO order_refs (code, user_id, amount, expires_at) VALUES ($1,$2,$3,$4)`, c, userID, amount, exp)
		return err
	})
	return code, exp, err
}

// Reprice đổi số tiền của ref đang còn hiệu lực của chính userID (QR mới, ref giữ nguyên); sai -> 409.
func Reprice(ctx context.Context, pool *pgxpool.Pool, userID int64, code string, amount int64, now time.Time) (time.Time, error) {
	var exp time.Time
	err := pool.QueryRow(ctx,
		`UPDATE order_refs SET amount=$3 WHERE code=$1 AND user_id=$2 AND used_at IS NULL AND expires_at > $4 RETURNING expires_at`,
		code, userID, amount, now).Scan(&exp)
	if errors.Is(err, pgx.ErrNoRows) {
		return exp, errInvalid()
	}
	return exp, err
}

// Claim đánh dấu ref đã dùng (trong TX tạo đơn: rollback đơn thì ref còn dùng được); sai -> 409.
func Claim(ctx context.Context, tx pgx.Tx, userID int64, code string, now time.Time) error {
	tag, err := tx.Exec(ctx,
		`UPDATE order_refs SET used_at=$3 WHERE code=$1 AND user_id=$2 AND used_at IS NULL AND expires_at > $3`, code, userID, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errInvalid()
	}
	return nil
}

// Attach gắn ref với đơn vừa tạo và tự khớp giao dịch ngân hàng đã về trước (nội dung CK chứa ref) vào dòng
// thanh toán BANK_TRANSFER cùng số tiền của đơn (chưa gắn bank_txn_id). Giao dịch lệch tiền giữ nguyên ở hàng đợi "CK chưa gán".
func Attach(ctx context.Context, tx pgx.Tx, orderID int64, code string) (matched int, err error) {
	if _, err := tx.Exec(ctx, `UPDATE order_refs SET order_id=$2 WHERE code=$1`, code, orderID); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx,
		`SELECT id, provider, provider_txn_id, amount, raw FROM bank_transactions
		  WHERE matched_order_id IS NULL AND lower(raw->>'transferType') = 'in'
		    AND regexp_replace(upper(COALESCE(content,'')), '[^A-Z0-9]', '', 'g') LIKE '%' || $1 || '%'
		  ORDER BY id FOR UPDATE`, code)
	if err != nil {
		return 0, err
	}
	type bt struct {
		id              int64
		provider, txnID string
		amount          int64
		raw             []byte
	}
	var list []bt
	for rows.Next() {
		var b bt
		if err := rows.Scan(&b.id, &b.provider, &b.txnID, &b.amount, &b.raw); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, b := range list {
		var payID int64
		err := tx.QueryRow(ctx,
			`UPDATE payments SET bank_txn_id=$2, bank_payload=$3
			  WHERE id = (SELECT id FROM payments WHERE order_id=$1 AND method='BANK_TRANSFER' AND bank_txn_id IS NULL AND amount=$4
			               ORDER BY id LIMIT 1 FOR UPDATE)
			  RETURNING id`, orderID, b.provider+":"+b.txnID, b.raw, b.amount).Scan(&payID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return matched, err
		}
		if _, err := tx.Exec(ctx, `UPDATE bank_transactions SET matched_order_id=$2, payment_id=$3 WHERE id=$1`, b.id, orderID, payID); err != nil {
			return matched, err
		}
		matched++
	}
	return matched, nil
}
