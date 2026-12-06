package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// BcryptCost theo system-design mục 4.
const BcryptCost = 12

// User là thông tin trả về client (openapi User).
type User struct {
	ID             int64  `json:"id"`
	Username       string `json:"username"`
	FullName       string `json:"full_name"`
	Role           Role   `json:"role"`
	MaxDiscountPct int    `json:"max_discount_pct"`
}

// Service xử lý đăng nhập/refresh/logout dựa trên bảng users, sessions.
type Service struct {
	pool       *pgxpool.Pool
	tokens     *TokenManager
	refreshTTL time.Duration
}

// NewService tạo Service.
func NewService(pool *pgxpool.Pool, tokens *TokenManager, refreshTTL time.Duration) *Service {
	return &Service{pool: pool, tokens: tokens, refreshTTL: refreshTTL}
}

// LoginResult là kết quả đăng nhập/refresh.
type LoginResult struct {
	AccessToken   string
	ExpiresIn     int
	User          User
	RefreshCookie string // "<sessionID>.<secret>"; rỗng khi refresh (không xoay token)
	RefreshExpiry time.Time
}

var (
	dummyOnce sync.Once
	dummyHash []byte
)

// Giảm lộ thông tin qua thời gian: so sánh bcrypt giả khi không có user.
func burnPassword(pw string) {
	dummyOnce.Do(func() { dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password"), BcryptCost) })
	_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
}

// HashPassword băm mật khẩu bcrypt cost 12.
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), BcryptCost)
	return string(b), err
}

func hashRefresh(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

// Login xác thực username/password, tạo session và access token.
func (s *Service) Login(ctx context.Context, username, password, userAgent string, ip netip.Addr) (*LoginResult, error) {
	var errs []httpx.FieldError
	username = strings.TrimSpace(username)
	if username == "" {
		errs = append(errs, httpx.FieldError{Field: "username", Message: "required"})
	}
	if password == "" {
		errs = append(errs, httpx.FieldError{Field: "password", Message: "required"})
	}
	if len(errs) > 0 {
		return nil, httpx.Validation(errs...)
	}

	var u User
	var hash string
	var active bool
	err := s.pool.QueryRow(ctx,
		`SELECT id, username::text, full_name, role::text, max_discount_pct, password_hash, is_active
		   FROM users WHERE username = $1`, username).
		Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.MaxDiscountPct, &hash, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		burnPassword(password)
		return nil, badCredentials()
	}
	if err != nil {
		return nil, fmt.Errorf("query user: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || !active || !u.Role.Valid() {
		return nil, badCredentials()
	}

	return s.startSession(ctx, u, userAgent, ip)
}

// startSession tạo session + access token cho user đã xác thực (mật khẩu hoặc PIN).
func (s *Service) startSession(ctx context.Context, u User, userAgent string, ip netip.Addr) (*LoginResult, error) {
	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		return nil, err
	}
	secret := base64.RawURLEncoding.EncodeToString(secretBytes)
	sid := uuid.NewString()
	expires := time.Now().Add(s.refreshTTL)
	var ipArg *netip.Addr
	if ip.IsValid() {
		ipArg = &ip
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO sessions (id, user_id, refresh_hash, user_agent, ip, expires_at)
		 VALUES ($1,$2,$3,$4,$5,$6)`, sid, u.ID, hashRefresh(secret), truncate(userAgent, 300), ipArg, expires); err != nil {
		return nil, fmt.Errorf("insert session: %w", err)
	}
	access, _, err := s.tokens.Issue(u.ID, u.Role, sid)
	if err != nil {
		return nil, err
	}
	return &LoginResult{
		AccessToken:   access,
		ExpiresIn:     int(s.tokens.TTL().Seconds()),
		User:          u,
		RefreshCookie: sid + "." + secret,
		RefreshExpiry: expires,
	}, nil
}

// Refresh cấp access token mới nếu session còn hiệu lực; token refresh giữ nguyên (không xoay).
func (s *Service) Refresh(ctx context.Context, cookie string) (*LoginResult, error) {
	sid, secret, ok := strings.Cut(cookie, ".")
	if _, err := uuid.Parse(sid); !ok || err != nil || secret == "" {
		return nil, httpx.Unauthorized("invalid refresh token")
	}
	var u User
	var hash string
	var active bool
	err := s.pool.QueryRow(ctx,
		`SELECT u.id, u.username::text, u.full_name, u.role::text, u.max_discount_pct, u.is_active, s.refresh_hash
		   FROM sessions s JOIN users u ON u.id = s.user_id
		  WHERE s.id = $1 AND s.revoked_at IS NULL AND s.expires_at > now()`, sid).
		Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.MaxDiscountPct, &active, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.Unauthorized("invalid refresh token")
	}
	if err != nil {
		return nil, fmt.Errorf("query session: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(hash), []byte(hashRefresh(secret))) != 1 || !active || !u.Role.Valid() {
		return nil, httpx.Unauthorized("invalid refresh token")
	}
	access, _, err := s.tokens.Issue(u.ID, u.Role, sid)
	if err != nil {
		return nil, err
	}
	return &LoginResult{AccessToken: access, ExpiresIn: int(s.tokens.TTL().Seconds()), User: u}, nil
}

// Logout thu hồi session (idempotent).
func (s *Service) Logout(ctx context.Context, sessionID string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE sessions SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, sessionID)
	return err
}

// SeedOwner tạo user OWNER đầu tiên nếu username chưa tồn tại. Trả created=false nếu đã có.
func SeedOwner(ctx context.Context, pool *pgxpool.Pool, username, fullName, password string) (bool, error) {
	username = strings.TrimSpace(username)
	if username == "" || len(password) < 10 {
		return false, errors.New("username is required and password must be at least 10 characters")
	}
	if fullName == "" {
		fullName = username
	}
	hash, err := HashPassword(password)
	if err != nil {
		return false, err
	}
	tag, err := pool.Exec(ctx,
		`INSERT INTO users (username, full_name, password_hash, role, max_discount_pct)
		 VALUES ($1,$2,$3,'OWNER',100) ON CONFLICT (username) DO NOTHING`, username, fullName, hash)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func badCredentials() *httpx.Error { return httpx.Unauthorized("invalid username or password") }

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
