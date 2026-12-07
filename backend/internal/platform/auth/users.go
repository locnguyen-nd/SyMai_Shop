package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// CodeLastOwner: không được hạ/khóa OWNER cuối cùng.
const CodeLastOwner = "LAST_OWNER"

var usernameRe = regexp.MustCompile(`^[a-z0-9._-]{3,50}$`)

// UserOut là openapi User.
type UserOut struct {
	ID             int64      `json:"id"`
	Username       string     `json:"username"`
	FullName       string     `json:"full_name"`
	Phone          *string    `json:"phone"`
	Role           Role       `json:"role"`
	MaxDiscountPct int        `json:"max_discount_pct"`
	DefaultScreen  string     `json:"default_screen"`
	IsActive       bool       `json:"is_active"`
	HasPin         bool       `json:"has_pin"`
	PinLockedUntil *time.Time `json:"pin_locked_until"`
}

const userCols = `id, username::text, full_name, phone, role::text, max_discount_pct, default_screen, is_active, pin_hash IS NOT NULL,
	CASE WHEN pin_locked_until > now() THEN pin_locked_until END`

func scanUser(row pgx.Row) (*UserOut, error) {
	var u UserOut
	if err := row.Scan(&u.ID, &u.Username, &u.FullName, &u.Phone, &u.Role, &u.MaxDiscountPct, &u.DefaultScreen, &u.IsActive, &u.HasPin, &u.PinLockedUntil); err != nil {
		return nil, err
	}
	return &u, nil
}

// ListUsers trả mọi người dùng (OWNER, đã kiểm ở router).
func (s *Service) ListUsers(ctx context.Context) ([]UserOut, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+userCols+` FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserOut{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

// GetUser trả một người dùng; 404 nếu không có.
func (s *Service) GetUser(ctx context.Context, id int64) (*UserOut, error) {
	u, err := scanUser(s.pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("user not found")
	}
	return u, err
}

// UserInput là body POST/PATCH /users. Con trỏ để phân biệt "không gửi" với giá trị rỗng/0/false.
type UserInput struct {
	Username       *string `json:"username"`
	FullName       *string `json:"full_name"`
	Phone          *string `json:"phone"`
	Role           *string `json:"role"`
	Password       *string `json:"password"`
	Pin            *string `json:"pin"`
	MaxDiscountPct *int    `json:"max_discount_pct"`
	DefaultScreen  *string `json:"default_screen"`
	IsActive       *bool   `json:"is_active"`
}

func verr(field, msg string) *httpx.Error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

func validPassword(pw string) *httpx.Error {
	if len(pw) < 8 || len(pw) > 72 {
		return verr("password", "must be 8-72 characters")
	}
	return nil
}

func (in *UserInput) validateCommon(role Role) *httpx.Error {
	if in.FullName != nil {
		n := strings.TrimSpace(*in.FullName)
		if n == "" || len([]rune(n)) > 100 {
			return verr("full_name", "required, max 100 characters")
		}
		in.FullName = &n
	}
	if in.Phone != nil {
		p := strings.TrimSpace(*in.Phone)
		if len(p) > 20 {
			return verr("phone", "max 20 characters")
		}
		in.Phone = &p
	}
	if in.MaxDiscountPct != nil && (*in.MaxDiscountPct < 0 || *in.MaxDiscountPct > 100) {
		return verr("max_discount_pct", "must be between 0 and 100")
	}
	if in.DefaultScreen != nil {
		if _, ok := validScreens[*in.DefaultScreen]; !ok || (*in.DefaultScreen == "DASHBOARD" && role != RoleOwner) {
			return verr("default_screen", "invalid for this role")
		}
	}
	if in.Pin != nil && !pinRe.MatchString(*in.Pin) {
		return verr("pin", "must be 4-6 digits")
	}
	return nil
}

// CreateUser tạo người dùng (OWNER). Trùng username -> 409.
func (s *Service) CreateUser(ctx context.Context, actorID int64, in UserInput) (*UserOut, error) {
	if in.Username == nil || !usernameRe.MatchString(strings.ToLower(strings.TrimSpace(*in.Username))) {
		return nil, verr("username", "3-50 chars of a-z 0-9 . _ -")
	}
	if in.FullName == nil {
		return nil, verr("full_name", "required")
	}
	if in.Role == nil || !Role(*in.Role).Valid() {
		return nil, verr("role", "must be OWNER or STAFF")
	}
	if in.Password == nil {
		return nil, verr("password", "required")
	}
	if e := validPassword(*in.Password); e != nil {
		return nil, e
	}
	if in.IsActive != nil && !*in.IsActive {
		return nil, verr("is_active", "new users are active")
	}
	role := Role(*in.Role)
	if e := in.validateCommon(role); e != nil {
		return nil, e
	}
	username := strings.ToLower(strings.TrimSpace(*in.Username))
	ph, err := bcrypt.GenerateFromPassword([]byte(*in.Password), BcryptCost)
	if err != nil {
		return nil, err
	}
	var pinHash *string
	if in.Pin != nil {
		h, err := bcrypt.GenerateFromPassword([]byte(*in.Pin), BcryptCost)
		if err != nil {
			return nil, err
		}
		hs := string(h)
		pinHash = &hs
	}
	maxDisc := 0
	if in.MaxDiscountPct != nil {
		maxDisc = *in.MaxDiscountPct
	}
	screen := "HOME"
	if in.DefaultScreen != nil {
		screen = *in.DefaultScreen
	}
	var phone *string
	if in.Phone != nil && *in.Phone != "" {
		phone = in.Phone
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	u, err := scanUser(tx.QueryRow(ctx,
		`INSERT INTO users (username, full_name, phone, password_hash, pin_hash, role, max_discount_pct, default_screen)
		 VALUES ($1,$2,$3,$4,$5,$6::user_role,$7,$8) RETURNING `+userCols,
		username, *in.FullName, phone, string(ph), pinHash, string(role), maxDisc, screen))
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return nil, httpx.Conflict(httpx.CodeConflict, "Tên đăng nhập đã tồn tại", "username already exists")
		}
		return nil, err
	}
	after, _ := json.Marshal(map[string]any{"username": u.Username, "role": u.Role})
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after) VALUES ($1,'user.create','user',$2,$3)`,
		actorID, u.ID, after); err != nil {
		return nil, err
	}
	return u, tx.Commit(ctx)
}

// UpdateUser sửa vai trò, hạn mức, trạng thái... (OWNER). Hạ/khóa OWNER cuối cùng -> 409.
// Vô hiệu hóa hoặc đổi vai trò -> thu hồi mọi phiên đang mở của người đó.
func (s *Service) UpdateUser(ctx context.Context, actorID, id int64, in UserInput) (*UserOut, error) {
	if in.Username != nil || in.Password != nil || in.Pin != nil {
		return nil, verr("body", "username/password/pin cannot be changed here (use PUT /users/{id}/password or /pin)")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	// Khóa mọi OWNER đang hoạt động (id tăng dần) để hai request song song không cùng hạ OWNER cuối.
	rows, err := tx.Query(ctx, `SELECT id FROM users WHERE role='OWNER' AND is_active ORDER BY id FOR UPDATE`)
	if err != nil {
		return nil, err
	}
	activeOwners := map[int64]bool{}
	for rows.Next() {
		var oid int64
		if err := rows.Scan(&oid); err != nil {
			rows.Close()
			return nil, err
		}
		activeOwners[oid] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var curRole Role
	var curActive bool
	if err := tx.QueryRow(ctx, `SELECT role::text, is_active FROM users WHERE id=$1 FOR UPDATE`, id).Scan(&curRole, &curActive); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, httpx.NotFound("user not found")
		}
		return nil, err
	}
	newRole, newActive := curRole, curActive
	if in.Role != nil {
		if !Role(*in.Role).Valid() {
			return nil, verr("role", "must be OWNER or STAFF")
		}
		newRole = Role(*in.Role)
	}
	if in.IsActive != nil {
		newActive = *in.IsActive
	}
	if e := in.validateCommon(newRole); e != nil {
		return nil, e
	}
	if activeOwners[id] && !(newRole == RoleOwner && newActive) && len(activeOwners) == 1 {
		return nil, httpx.Conflict(CodeLastOwner, "Không thể hạ hoặc khóa OWNER cuối cùng", "at least one active OWNER is required")
	}
	var phone any
	if in.Phone != nil {
		if *in.Phone == "" {
			phone = ""
		} else {
			phone = *in.Phone
		}
	}
	u, err := scanUser(tx.QueryRow(ctx,
		`UPDATE users SET
		   full_name        = COALESCE($2, full_name),
		   phone            = CASE WHEN $3::text IS NULL THEN phone WHEN $3::text = '' THEN NULL ELSE $3::text END,
		   role             = $4::user_role,
		   max_discount_pct = COALESCE($5, max_discount_pct),
		   default_screen   = COALESCE($6, default_screen),
		   is_active        = $7,
		   updated_at       = now()
		 WHERE id=$1 RETURNING `+userCols,
		id, in.FullName, phone, string(newRole), in.MaxDiscountPct, in.DefaultScreen, newActive))
	if err != nil {
		return nil, err
	}
	if newRole != curRole || !newActive {
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, id); err != nil {
			return nil, err
		}
	}
	after, _ := json.Marshal(map[string]any{"role": u.Role, "is_active": u.IsActive, "max_discount_pct": u.MaxDiscountPct, "default_screen": u.DefaultScreen})
	before, _ := json.Marshal(map[string]any{"role": curRole, "is_active": curActive})
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id, before, after) VALUES ($1,'user.update','user',$2,$3,$4)`,
		actorID, id, before, after); err != nil {
		return nil, err
	}
	return u, tx.Commit(ctx)
}

// SetPassword: OWNER đặt lại cho bất kỳ ai (không cần mật khẩu cũ, trừ chính mình); người dùng tự đổi cần mật khẩu cũ.
// Đổi xong thu hồi các phiên khác của người đó (giữ phiên hiện tại khi tự đổi).
func (s *Service) SetPassword(ctx context.Context, actor Principal, targetID int64, newPassword, oldPassword string) error {
	if e := validPassword(newPassword); e != nil {
		return verr("new_password", "must be 8-72 characters")
	}
	self := actor.UserID == targetID
	if !self && actor.Role != RoleOwner {
		return httpx.Forbidden("cannot change another user's password")
	}
	var hash string
	if err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1 AND is_active`, targetID).Scan(&hash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("user not found")
		}
		return err
	}
	if self {
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(oldPassword)) != nil {
			return verr("old_password", "incorrect password")
		}
	}
	h, err := bcrypt.GenerateFromPassword([]byte(newPassword), BcryptCost)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, `UPDATE users SET password_hash=$2, updated_at=now() WHERE id=$1`, targetID, string(h)); err != nil {
		return err
	}
	keep := ""
	if self {
		keep = actor.SessionID
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL AND id::text <> $2`, targetID, keep); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id) VALUES ($1,'user.password','user',$2)`, actor.UserID, targetID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UnlockPIN xóa khóa PIN sớm (OWNER).
func (s *Service) UnlockPIN(ctx context.Context, actorID, targetID int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET pin_failed_count=0, pin_locked_until=NULL WHERE id=$1`, targetID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("user not found")
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id) VALUES ($1,'user.pin_unlock','user',$2)`, actorID, targetID)
	return err
}

// ---- HTTP

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) error {
	out, err := h.Svc.ListUsers(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (h *Handler) GetUser(w http.ResponseWriter, r *http.Request) error {
	id, err := idParam(r)
	if err != nil {
		return err
	}
	out, err := h.Svc.GetUser(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	var in UserInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := h.Svc.CreateUser(r.Context(), p.UserID, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (h *Handler) PatchUser(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	id, err := idParam(r)
	if err != nil {
		return err
	}
	var in UserInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := h.Svc.UpdateUser(r.Context(), p.UserID, id, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (h *Handler) SetUserPassword(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	id, err := idParam(r)
	if err != nil {
		return err
	}
	var in struct {
		NewPassword string `json:"new_password"`
		OldPassword string `json:"old_password"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := h.Svc.SetPassword(r.Context(), p, id, in.NewPassword, in.OldPassword); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) UnlockUserPIN(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	id, err := idParam(r)
	if err != nil {
		return err
	}
	if err := h.Svc.UnlockPIN(r.Context(), p.UserID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
