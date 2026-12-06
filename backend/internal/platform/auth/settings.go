package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Khóa ngưỡng nghiệp vụ (O-17) trong bảng settings; chỉ OWNER sửa, mọi thay đổi ghi audit_logs.
const (
	KeyStaffMaxDiscountPct = "staff_max_discount_pct"
	KeyReturnWindowDays    = "return_window_days"
	KeyPinMaxAttempts      = "pin_max_attempts"
	KeyPinLockMinutes      = "pin_lock_minutes"
)

type settingRule struct{ def, min, max int64 }

var settingRules = map[string]settingRule{
	KeyStaffMaxDiscountPct: {5, 0, 100},
	KeyReturnWindowDays:    {30, 0, 365},
	KeyPinMaxAttempts:      {5, 1, 20},
	KeyPinLockMinutes:      {15, 1, 1440},
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// SettingInt đọc ngưỡng số nguyên từ settings; thiếu/không hợp lệ -> giá trị mặc định của O-17.
func SettingInt(ctx context.Context, q rowQuerier, key string) int64 {
	rule, ok := settingRules[key]
	if !ok {
		return 0
	}
	var raw []byte
	if err := q.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return rule.def
	}
	var n int64
	if json.Unmarshal(raw, &n) != nil || n < rule.min || n > rule.max {
		return rule.def
	}
	return n
}

// ListSettings trả các ngưỡng O-17 hiện hành.
func (s *Service) ListSettings(ctx context.Context) map[string]int64 {
	out := make(map[string]int64, len(settingRules))
	for k := range settingRules {
		out[k] = SettingInt(ctx, s.pool, k)
	}
	return out
}

// UpdateSetting đặt ngưỡng (đã kiểm quyền OWNER ở router) và ghi audit_logs trong cùng transaction.
func (s *Service) UpdateSetting(ctx context.Context, actorID int64, key string, value int64, ip netip.Addr) error {
	rule, ok := settingRules[key]
	if !ok {
		return httpx.NotFound("unknown setting")
	}
	if value < rule.min || value > rule.max {
		return httpx.Validation(httpx.FieldError{Field: "value", Message: fmt.Sprintf("must be between %d and %d", rule.min, rule.max)})
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	var oldRaw []byte
	err = tx.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1 FOR UPDATE`, key).Scan(&oldRaw)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	newRaw, _ := json.Marshal(value)
	if _, err := tx.Exec(ctx,
		`INSERT INTO settings (key, value, updated_by, updated_at) VALUES ($1,$2,$3,now())
		 ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_by=EXCLUDED.updated_by, updated_at=now()`,
		key, newRaw, actorID); err != nil {
		return err
	}
	var before any
	if oldRaw != nil {
		before = jsonObj(key, oldRaw)
	}
	var ipArg *netip.Addr
	if ip.IsValid() {
		ipArg = &ip
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_logs (user_id, action, entity_type, before, after, ip)
		 VALUES ($1,'settings.update','settings', $2::jsonb, $3::jsonb, $4)`,
		actorID, before, jsonObj(key, newRaw), ipArg); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func jsonObj(key string, val []byte) []byte {
	b, _ := json.Marshal(map[string]json.RawMessage{key: val})
	return b
}
