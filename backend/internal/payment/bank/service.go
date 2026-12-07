// Package bank xử lý webhook ngân hàng (SePay), đối soát chuyển khoản và gán tay "CK chưa gán".
package bank

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Service đối soát giao dịch ngân hàng.
type Service struct{ Pool *pgxpool.Pool }

var orderCodeRe = regexp.MustCompile(`SM\d{10}`)

// ExtractOrderCode tìm mã đơn trong nội dung CK: chuẩn hóa hoa, bỏ ký tự không phải chữ/số
// (ngân hàng hay chèn dấu cách/gạch). Trả "" nếu không có.
func ExtractOrderCode(content string) string {
	var sb strings.Builder
	for _, r := range strings.ToUpper(content) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return orderCodeRe.FindString(sb.String())
}

// Result là kết quả xử lý một giao dịch.
type Result struct {
	Duplicate bool   `json:"duplicate"`
	Matched   bool   `json:"matched"`
	OrderCode string `json:"order_code,omitempty"`
	PaymentID int64  `json:"payment_id,omitempty"`
}

// Ingest ghi giao dịch idempotent và khớp đơn trong 1 TX.
func (s *Service) Ingest(ctx context.Context, provider string, t Txn, raw []byte) (Result, error) {
	var res Result
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var btID int64
		err := tx.QueryRow(ctx, `
			INSERT INTO bank_transactions (provider, provider_txn_id, amount, content, txn_time, raw)
			VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (provider, provider_txn_id) DO NOTHING
			RETURNING id`, provider, t.ProviderTxnID, t.Amount, t.Content, t.Time, raw).Scan(&btID)
		if errors.Is(err, pgx.ErrNoRows) {
			res.Duplicate = true
			return nil
		}
		if err != nil {
			return err
		}
		if !t.Incoming {
			return nil
		}
		code := ExtractOrderCode(t.Content)
		if code == "" {
			return nil
		}
		pid, ok, err := applyToOrder(ctx, tx, btID, provider, t.ProviderTxnID, t.Amount, code, raw, nil)
		if err != nil {
			return err
		}
		res.Matched, res.OrderCode, res.PaymentID = ok, code, pid
		if !ok {
			res.OrderCode = ""
		}
		return nil
	})
	return res, err
}

// applyToOrder khóa đơn, tạo payment, cập nhật đơn, gắn bank_transactions, ghi outbox.
// ok=false nếu đơn không tồn tại hoặc không nhận tiền được (hủy/trả hàng) -> giữ "chưa gán".
func applyToOrder(ctx context.Context, tx pgx.Tx, btID int64, provider, txnID string, amount int64, code string, raw []byte, userID *int64) (int64, bool, error) {
	var (
		orderID, total, paid int64
		customerID           *int64
		status, note         string
		noteP                *string
	)
	err := tx.QueryRow(ctx, `
		SELECT id, total, paid_amount, customer_id, status::text, note
		FROM orders WHERE code = $1 FOR UPDATE`, code).Scan(&orderID, &total, &paid, &customerID, &status, &noteP)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if status == "CANCELLED" || status == "RETURNED" {
		return 0, false, nil
	}
	if noteP != nil {
		note = *noteP
	}

	// POS: thu ngân đã ghi nhận CK (cùng số tiền) trước khi tiền về -> gắn giao dịch vào dòng đó, không cộng lần hai.
	var linked int64
	err = tx.QueryRow(ctx, `
		UPDATE payments SET bank_txn_id=$2, bank_payload=$3
		 WHERE id = (SELECT p.id FROM payments p JOIN orders o ON o.id = p.order_id
		              WHERE p.order_id=$1 AND o.channel='POS' AND p.method='BANK_TRANSFER' AND p.bank_txn_id IS NULL AND p.amount=$4
		              ORDER BY p.id LIMIT 1 FOR UPDATE)
		RETURNING id`, orderID, provider+":"+txnID, raw, amount).Scan(&linked)
	if err == nil {
		if _, err := tx.Exec(ctx, `UPDATE bank_transactions SET matched_order_id=$2, payment_id=$3 WHERE id=$1`, btID, orderID, linked); err != nil {
			return 0, false, err
		}
		return linked, true, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, err
	}

	newPaid := paid + amount
	payStatus := "PARTIAL"
	if newPaid >= total {
		payStatus = "PAID"
	}
	if newPaid > total {
		extra := fmt.Sprintf("[CK %s/%s thừa %d đ]", provider, txnID, newPaid-total)
		if note != "" {
			note += "\n"
		}
		note += extra
	}

	var payID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO payments (order_id, customer_id, method, amount, bank_txn_id, bank_payload, created_by)
		VALUES ($1,$2,'BANK_TRANSFER',$3,$4,$5,$6) RETURNING id`,
		orderID, customerID, amount, provider+":"+txnID, raw, userID).Scan(&payID); err != nil {
		return 0, false, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE orders SET paid_amount=$2, payment_status=$3::payment_status, note=NULLIF($4,''), updated_at=now()
		WHERE id=$1`, orderID, newPaid, payStatus, note); err != nil {
		return 0, false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE bank_transactions SET matched_order_id=$2, payment_id=$3 WHERE id=$1`,
		btID, orderID, payID); err != nil {
		return 0, false, err
	}
	ev, _ := json.Marshal(map[string]any{
		"order_id": orderID, "order_code": code, "payment_id": payID, "amount": amount,
		"paid_amount": newPaid, "total": total, "payment_status": payStatus, "provider": provider,
	})
	for _, ch := range []string{"sse", "zalo_bot", "webpush"} {
		if _, err := tx.Exec(ctx, `INSERT INTO outbox_events (event_type, channel, payload) VALUES ('payment.received',$1,$2)`, ch, ev); err != nil {
			return 0, false, err
		}
	}
	return payID, true, nil
}

// Unmatched là một "CK chưa gán".
type Unmatched struct {
	ID            int64     `json:"id"`
	Provider      string    `json:"provider"`
	ProviderTxnID string    `json:"provider_txn_id"`
	Amount        int64     `json:"amount"`
	Content       string    `json:"content"`
	TxnTime       time.Time `json:"txn_time"`
	CreatedAt     time.Time `json:"created_at"`
}

// ListUnmatched liệt kê CK vào chưa gán đơn (mới nhất trước).
func (s *Service) ListUnmatched(ctx context.Context, limit, offset int) ([]Unmatched, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, provider, provider_txn_id, amount, COALESCE(content,''), txn_time, created_at
		FROM bank_transactions
		WHERE matched_order_id IS NULL AND lower(raw->>'transferType') = 'in'
		ORDER BY created_at DESC, id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Unmatched{}
	for rows.Next() {
		var u Unmatched
		if err := rows.Scan(&u.ID, &u.Provider, &u.ProviderTxnID, &u.Amount, &u.Content, &u.TxnTime, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Assign gán tay giao dịch chưa gán vào đơn.
func (s *Service) Assign(ctx context.Context, btID int64, orderCode string, userID int64) (Result, error) {
	var res Result
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var (
			provider, txnID string
			amount          int64
			matched         *int64
			raw             []byte
		)
		err := tx.QueryRow(ctx, `
			SELECT provider, provider_txn_id, amount, matched_order_id, raw
			FROM bank_transactions WHERE id=$1 AND lower(raw->>'transferType')='in' FOR UPDATE`, btID).
			Scan(&provider, &txnID, &amount, &matched, &raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("bank transaction not found")
		}
		if err != nil {
			return err
		}
		if matched != nil {
			return httpx.Conflict(httpx.CodeConflict, "Giao dịch đã được gán", "bank transaction already assigned")
		}
		pid, ok, err := applyToOrder(ctx, tx, btID, provider, txnID, amount, orderCode, raw, &userID)
		if err != nil {
			return err
		}
		if !ok {
			return httpx.Validation(httpx.FieldError{Field: "order_code", Message: "order not found or cancelled/returned"})
		}
		res = Result{Matched: true, OrderCode: orderCode, PaymentID: pid}
		return nil
	})
	return res, err
}
