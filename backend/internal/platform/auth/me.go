package auth

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

var validScreens = map[string]struct{}{
	"HOME": {}, "POS": {}, "RECEIVE": {}, "STOCKTAKE": {}, "WEB_ORDERS": {}, "DASHBOARD": {},
}

// Preferences là tùy chọn cá nhân (openapi Preferences).
type Preferences struct {
	DefaultScreen string `json:"default_screen"`
}

// GetPreferences đọc tùy chọn của user.
func (s *Service) GetPreferences(ctx context.Context, userID int64) (Preferences, error) {
	var p Preferences
	err := s.pool.QueryRow(ctx, `SELECT default_screen FROM users WHERE id=$1`, userID).Scan(&p.DefaultScreen)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, httpx.NotFound("user not found")
	}
	return p, err
}

// SetPreferences đổi màn hình mặc định; STAFF không được chọn DASHBOARD (màn của OWNER).
func (s *Service) SetPreferences(ctx context.Context, p Principal, in Preferences) (Preferences, error) {
	if _, ok := validScreens[in.DefaultScreen]; !ok || (in.DefaultScreen == "DASHBOARD" && p.Role != RoleOwner) {
		return in, httpx.Validation(httpx.FieldError{Field: "default_screen", Message: "invalid for this role"})
	}
	tag, err := s.pool.Exec(ctx, `UPDATE users SET default_screen=$2, updated_at=now() WHERE id=$1`, p.UserID, in.DefaultScreen)
	if err != nil {
		return in, err
	}
	if tag.RowsAffected() == 0 {
		return in, httpx.NotFound("user not found")
	}
	return in, nil
}

// Tile là một nút trên màn hình chính.
type Tile struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Badge int    `json:"badge"`
}

// Home là dữ liệu GET /me/home.
type Home struct {
	Tiles         []Tile `json:"tiles"`
	DefaultScreen string `json:"default_screen"`
}

// Home trả nút theo vai trò + số đếm (đơn web chờ, lô cận date, CK chưa gán).
func (s *Service) Home(ctx context.Context, p Principal) (*Home, error) {
	prefs, err := s.GetPreferences(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	var webPending, nearExpiry, unmatched int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM orders WHERE channel='WEB' AND status='NEW'`).Scan(&webPending); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM stock_batches WHERE qty_on_hand > 0 AND expiry_date IS NOT NULL AND expiry_date < CURRENT_DATE + 90`).Scan(&nearExpiry); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM bank_transactions WHERE matched_order_id IS NULL AND payment_id IS NULL`).Scan(&unmatched); err != nil {
		return nil, err
	}
	h := &Home{DefaultScreen: prefs.DefaultScreen, Tiles: []Tile{
		{Key: "POS", Label: "Bán hàng"},
		{Key: "RECEIVE", Label: "Nhập hàng"},
		{Key: "STOCKTAKE", Label: "Kiểm kho"},
		{Key: "WEB_ORDERS", Label: "Đơn web", Badge: webPending},
		{Key: "NEAR_EXPIRY", Label: "Lô cận date", Badge: nearExpiry},
		{Key: "BANK_UNMATCHED", Label: "CK chưa gán", Badge: unmatched},
	}}
	if p.Role == RoleOwner {
		var dead int // I-02 AC7: số thông báo gửi lỗi (DEAD)
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE status='DEAD'`).Scan(&dead); err != nil {
			return nil, err
		}
		h.Tiles = append(h.Tiles, Tile{Key: "OUTBOX_DEAD", Label: "Thông báo lỗi", Badge: dead},
			Tile{Key: "REPORTS", Label: "Báo cáo"},
			Tile{Key: "CASHBOOK", Label: "Sổ quỹ"},
			Tile{Key: "SETTINGS", Label: "Cài đặt"},
		)
	}
	return h, nil
}
