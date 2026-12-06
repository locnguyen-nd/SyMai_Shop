package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// CodeLocked là mã lỗi 423 khi PIN bị khóa (openapi /auth/pin).
const CodeLocked = "LOCKED"

var pinRe = regexp.MustCompile(`^[0-9]{4,6}$`)

// Các hành động duyệt hợp lệ của /auth/verify-pin.
var approvalActions = map[string]struct{}{
	"DISCOUNT_OVER_LIMIT": {}, "DEBT_OVER_LIMIT": {}, "CANCEL_PAID_ORDER": {},
	"BELOW_COST": {},
}

// IssueApprovalFunc phát approval_token (order.IssueApproval); nối ở server để tránh import vòng.
type IssueApprovalFunc func(ctx context.Context, approverID int64, action string, now time.Time) (string, error)

func pinErr(msg string) *httpx.Error {
	return httpx.Validation(httpx.FieldError{Field: "pin", Message: msg})
}

func hashDeviceToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

func locked(until time.Time) *httpx.Error {
	e := httpx.New(423, CodeLocked, "PIN đang bị khóa", "too many wrong PIN attempts")
	e.Meta = map[string]any{"locked_until": until.UTC().Format(time.RFC3339)}
	return e
}

// ---------------------------------------------------------------- thiết bị tin cậy

// Device là thiết bị tin cậy (không bao giờ trả token).
type Device struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	LastUsedAt *time.Time `json:"last_used_at"`
	IsActive   bool       `json:"is_active"`
	CreatedAt  time.Time  `json:"created_at"`
}

// RegisterDevice đăng ký thiết bị; trả device_token thô đúng 1 lần (chỉ lưu sha256).
func (s *Service) RegisterDevice(ctx context.Context, ownerID int64, name string) (int64, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return 0, "", httpx.Validation(httpx.FieldError{Field: "name", Message: "required, max 100 chars"})
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return 0, "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(raw[:])
	var id int64
	if err := s.pool.QueryRow(ctx,
		`INSERT INTO user_devices (name, token_hash, registered_by) VALUES ($1,$2,$3) RETURNING id`,
		name, hashDeviceToken(tok), ownerID).Scan(&id); err != nil {
		return 0, "", err
	}
	return id, tok, nil
}

// ListDevices liệt kê thiết bị tin cậy.
func (s *Service) ListDevices(ctx context.Context) ([]Device, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, last_used_at, is_active, created_at FROM user_devices ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.Name, &d.LastUsedAt, &d.IsActive, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// RevokeDevice thu hồi thiết bị (idempotent); 404 nếu id không tồn tại.
func (s *Service) RevokeDevice(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE user_devices SET is_active=false WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("device not found")
	}
	return nil
}

// checkDevice xác thực device_token; sai/thiếu/đã thu hồi -> 403.
func (s *Service) checkDevice(ctx context.Context, token string) error {
	if token == "" {
		return httpx.Forbidden("trusted device token required")
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE user_devices SET last_used_at=now() WHERE token_hash=$1 AND is_active`, hashDeviceToken(token))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.Forbidden("trusted device token invalid or revoked")
	}
	return nil
}

// StaffEntry là một dòng trên màn chọn tên.
type StaffEntry struct {
	ID       int64  `json:"id"`
	FullName string `json:"full_name"`
}

// StaffList trả nhân viên đang hoạt động đã có PIN; chỉ khi thiết bị hợp lệ.
func (s *Service) StaffList(ctx context.Context, deviceToken string) ([]StaffEntry, error) {
	if err := s.checkDevice(ctx, deviceToken); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, full_name FROM users WHERE is_active AND role='STAFF' AND pin_hash IS NOT NULL ORDER BY full_name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StaffEntry{}
	for rows.Next() {
		var e StaffEntry
		if err := rows.Scan(&e.ID, &e.FullName); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- PIN

// SetPIN đặt PIN cho targetID. OWNER đặt cho bất kỳ ai; người dùng tự đổi cần mật khẩu hiện tại.
func (s *Service) SetPIN(ctx context.Context, actor Principal, targetID int64, pin, password string) error {
	if !pinRe.MatchString(pin) {
		return pinErr("must be 4-6 digits")
	}
	if actor.Role != RoleOwner {
		if actor.UserID != targetID {
			return httpx.Forbidden("cannot set another user's PIN")
		}
		var hash string
		if err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1 AND is_active`, targetID).Scan(&hash); err != nil {
			return httpx.Forbidden("user not active")
		}
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
			return httpx.Validation(httpx.FieldError{Field: "password", Message: "incorrect password"})
		}
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pin), BcryptCost)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE users SET pin_hash=$2, pin_failed_count=0, pin_locked_until=NULL, updated_at=now() WHERE id=$1 AND is_active`,
		targetID, string(h))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("user not found")
	}
	return nil
}

// recordPinFailure tăng đếm sai của userID (trong tx đã khóa dòng); đủ ngưỡng -> khóa. Trả thời điểm hết khóa nếu vừa khóa.
func (s *Service) recordPinFailure(ctx context.Context, tx pgx.Tx, userID int64, failed int) (*time.Time, error) {
	maxAttempts := SettingInt(ctx, tx, KeyPinMaxAttempts)
	lockMin := SettingInt(ctx, tx, KeyPinLockMinutes)
	failed++
	if int64(failed) >= maxAttempts {
		until := time.Now().Add(time.Duration(lockMin) * time.Minute)
		_, err := tx.Exec(ctx, `UPDATE users SET pin_failed_count=0, pin_locked_until=$2 WHERE id=$1`, userID, until)
		return &until, err
	}
	_, err := tx.Exec(ctx, `UPDATE users SET pin_failed_count=$2 WHERE id=$1`, userID, failed)
	return nil, err
}

// LoginPIN đăng nhập nhanh cho STAFF trên thiết bị tin cậy. Sai PIN tăng đếm; đủ ngưỡng -> 423.
func (s *Service) LoginPIN(ctx context.Context, userID int64, pin, deviceToken, userAgent string, ip netip.Addr) (*LoginResult, error) {
	if !pinRe.MatchString(pin) {
		return nil, pinErr("must be 4-6 digits")
	}
	if err := s.checkDevice(ctx, deviceToken); err != nil {
		return nil, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	var u User
	var hash *string
	var active bool
	var failed int
	var lockedUntil *time.Time
	err = tx.QueryRow(ctx,
		`SELECT id, username::text, full_name, role::text, max_discount_pct, is_active, pin_hash, pin_failed_count, pin_locked_until
		   FROM users WHERE id=$1 FOR UPDATE`, userID).
		Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.MaxDiscountPct, &active, &hash, &failed, &lockedUntil)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!active || hash == nil || u.Role != RoleStaff)) {
		burnPassword(pin)
		return nil, badCredentials()
	}
	if err != nil {
		return nil, fmt.Errorf("query user: %w", err)
	}
	if lockedUntil != nil && lockedUntil.After(time.Now()) {
		return nil, locked(*lockedUntil)
	}
	if bcrypt.CompareHashAndPassword([]byte(*hash), []byte(pin)) != nil {
		until, err := s.recordPinFailure(ctx, tx, u.ID, failed)
		if err != nil {
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		if until != nil {
			return nil, locked(*until)
		}
		return nil, badCredentials()
	}
	if failed != 0 || lockedUntil != nil {
		if _, err := tx.Exec(ctx, `UPDATE users SET pin_failed_count=0, pin_locked_until=NULL WHERE id=$1`, u.ID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.startSession(ctx, u, userAgent, ip)
}

// VerifyOwnerPIN kiểm PIN OWNER cho thao tác vượt quyền và phát approval_token qua issue (order.IssueApproval).
// Bộ đếm sai/khóa tính trên người GỌI (caller), nên không ai khóa được OWNER bằng cách đoán PIN.
// PIN của STAFF không bao giờ cấp được token vì chỉ so với PIN của các OWNER đang hoạt động.
func (s *Service) VerifyOwnerPIN(ctx context.Context, callerID int64, pin, action string, issue IssueApprovalFunc) (string, error) {
	if !pinRe.MatchString(pin) {
		return "", pinErr("must be 4-6 digits")
	}
	if _, ok := approvalActions[action]; !ok {
		return "", httpx.Validation(httpx.FieldError{Field: "action", Message: "unsupported action"})
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	var failed int
	var lockedUntil *time.Time
	if err := tx.QueryRow(ctx,
		`SELECT pin_failed_count, pin_locked_until FROM users WHERE id=$1 AND is_active FOR UPDATE`, callerID).
		Scan(&failed, &lockedUntil); err != nil {
		return "", httpx.Forbidden("user not active")
	}
	if lockedUntil != nil && lockedUntil.After(time.Now()) {
		return "", locked(*lockedUntil)
	}
	rows, err := tx.Query(ctx, `SELECT id, pin_hash FROM users WHERE is_active AND role='OWNER' AND pin_hash IS NOT NULL ORDER BY id`)
	if err != nil {
		return "", err
	}
	var approver int64
	for rows.Next() {
		var id int64
		var h string
		if err := rows.Scan(&id, &h); err != nil {
			rows.Close()
			return "", err
		}
		if approver == 0 && bcrypt.CompareHashAndPassword([]byte(h), []byte(pin)) == nil {
			approver = id
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if approver == 0 {
		until, err := s.recordPinFailure(ctx, tx, callerID, failed)
		if err != nil {
			return "", err
		}
		if err := tx.Commit(ctx); err != nil {
			return "", err
		}
		if until != nil {
			return "", locked(*until)
		}
		return "", httpx.Forbidden("owner PIN incorrect")
	}
	if failed != 0 || lockedUntil != nil {
		if _, err := tx.Exec(ctx, `UPDATE users SET pin_failed_count=0, pin_locked_until=NULL WHERE id=$1`, callerID); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return issue(ctx, approver, action, time.Now())
}
