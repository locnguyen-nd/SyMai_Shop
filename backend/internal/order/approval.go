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

// ActionBelowCost: bán dưới giá vốn lô FEFO (BR-18/O-04).
const ActionBelowCost = "BELOW_COST"

// ActionGiftRemove: bỏ hoặc đổi quà tặng tự chèn ở POS (TASK-P-01); token do PIN OWNER cấp.
const ActionGiftRemove = "GIFT_REMOVE"

const maxApprovalTokens = 5

// approvalSet gom các token client gửi; mỗi token chỉ được dùng cho đúng 1 action.
type approvalSet struct {
	tokens []string
	used   []bool
}

func newApprovalSet(in *PosOrderInput) *approvalSet {
	var t []string
	if in.ApprovalToken != "" {
		t = append(t, in.ApprovalToken)
	}
	for _, x := range in.ApprovalTokens {
		if x != "" {
			t = append(t, x)
		}
	}
	return &approvalSet{tokens: t, used: make([]bool, len(t))}
}

// take thử từng token chưa gán để duyệt action; ok=false nếu không token nào hợp lệ.
func (a *approvalSet) take(ctx context.Context, tx pgx.Tx, action string) (approver int64, ok bool, err error) {
	for i, tok := range a.tokens {
		if a.used[i] {
			continue
		}
		id, err := consumeApproval(ctx, tx, tok, action)
		if errors.Is(err, errApprovalInvalid) {
			continue
		}
		if err != nil {
			return 0, false, err
		}
		a.used[i] = true
		return id, true, nil
	}
	return 0, false, nil
}

// ApprovalTTL là thời gian sống của approval_token (openapi: 2 phút).
const ApprovalTTL = 2 * time.Minute

var errApprovalInvalid = errors.New("order: approval token invalid, expired or used")

func hashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

// IssueApproval sinh token duyệt 1 lần cho action do approverID (OWNER, người gọi đã kiểm PIN/quyền) cấp.
// Dành cho handler POST /auth/verify-pin; trả token thô (chỉ lưu hash).
func IssueApproval(ctx context.Context, q interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}, approverID int64, action string, now time.Time) (string, error) {
	tok, _, err := IssueApprovalFor(ctx, q, approverID, 0, action, "", now)
	return tok, err
}

// IssueApprovalFor như IssueApproval, kèm người xin duyệt (requesterID, 0 = không rõ) và lý do; trả cả hạn dùng.
func IssueApprovalFor(ctx context.Context, q interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}, approverID, requesterID int64, action, reason string, now time.Time) (string, time.Time, error) {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", time.Time{}, err
	}
	tok := base64.RawURLEncoding.EncodeToString(raw[:])
	exp := now.Add(ApprovalTTL)
	var req *int64
	if requesterID > 0 {
		req = &requesterID
	}
	var rs *string
	if reason != "" {
		rs = &reason
	}
	_, err := q.Exec(ctx,
		`INSERT INTO approval_tokens (token_hash, action, approver_id, expires_at, requested_by, reason) VALUES ($1,$2,$3,$4,$5,$6)`,
		hashToken(tok), action, approverID, exp, req, rs)
	return tok, exp, err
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
