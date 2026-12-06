package order

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Hành động cần duyệt (khớp openapi /auth/verify-pin).
const (
	ActionDiscountOverLimit = "DISCOUNT_OVER_LIMIT"
	ActionDebtOverLimit     = "DEBT_OVER_LIMIT"
)

// ApprovalTTL là thời gian sống của approval_token (openapi: 2 phút).
const ApprovalTTL = 2 * time.Minute

var errApprovalInvalid = errors.New("order: approval token invalid, expired or used")

func hashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

// IssueApproval sinh token duyệt 1 lần cho action do approverID (OWNER/MANAGER, người gọi đã kiểm PIN/quyền) cấp.
// Dành cho handler POST /auth/verify-pin; trả token thô (chỉ lưu hash).
func IssueApproval(ctx context.Context, q interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}, approverID int64, action string, now time.Time) (string, error) {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(raw[:])
	_, err := q.Exec(ctx,
		`INSERT INTO approval_tokens (token_hash, action, approver_id, expires_at) VALUES ($1,$2,$3,$4)`,
		hashToken(tok), action, approverID, now.Add(ApprovalTTL))
	return tok, err
}

// consumeApproval đánh dấu đã dùng token (nguyên tử, trong TX của đơn: rollback đơn thì token còn dùng được).
// Trả approver_id.
func consumeApproval(ctx context.Context, tx pgx.Tx, token, action string) (int64, error) {
	var approver int64
	err := tx.QueryRow(ctx,
		`UPDATE approval_tokens SET used_at = now()
		  WHERE token_hash = $1 AND action = $2 AND used_at IS NULL AND expires_at > now()
		  RETURNING approver_id`, hashToken(token), action).Scan(&approver)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errApprovalInvalid
	}
	return approver, err
}
