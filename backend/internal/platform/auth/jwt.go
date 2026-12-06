// Package auth: JWT access token, refresh session, RBAC.
package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Role khớp enum user_role trong schema.
type Role string

const (
	RoleOwner Role = "OWNER"
	RoleStaff Role = "STAFF"
)

// Valid báo role có thuộc 2 vai trò hiện hành không (token mang role cũ MANAGER/CASHIER/WAREHOUSE bị từ chối).
func (r Role) Valid() bool { return r == RoleOwner || r == RoleStaff }

// Claims là payload JWT access token.
type Claims struct {
	Role      Role   `json:"role"`
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

// UserID trả user id từ subject.
func (c *Claims) UserID() (int64, error) { return strconv.ParseInt(c.Subject, 10, 64) }

// TokenManager ký/kiểm tra JWT HS256.
type TokenManager struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewTokenManager tạo manager; secret >= 32 byte.
func NewTokenManager(secret string, ttl time.Duration) (*TokenManager, error) {
	if len(secret) < 32 {
		return nil, errors.New("jwt secret must be at least 32 bytes")
	}
	return &TokenManager{secret: []byte(secret), ttl: ttl, now: time.Now}, nil
}

// TTL trả thời hạn access token.
func (m *TokenManager) TTL() time.Duration { return m.ttl }

// Issue ký access token.
func (m *TokenManager) Issue(userID int64, role Role, sessionID string) (string, time.Time, error) {
	now := m.now()
	exp := now.Add(m.ttl)
	claims := Claims{
		Role:      role,
		SessionID: sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		return "", time.Time{}, err
	}
	return s, exp, nil
}

// Parse kiểm tra chữ ký (chỉ HS256), hạn dùng và trả claims.
func (m *TokenManager) Parse(token string) (*Claims, error) {
	var c Claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(m.now),
	)
	if err != nil {
		return nil, fmt.Errorf("parse token: %w", err)
	}
	if _, err := c.UserID(); err != nil || c.SessionID == "" || !c.Role.Valid() {
		return nil, errors.New("invalid token claims")
	}
	return &c, nil
}
