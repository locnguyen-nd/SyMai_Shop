// Package config nạp cấu hình từ biến môi trường.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// Config là cấu hình runtime của ứng dụng.
type Config struct {
	Env          string
	HTTPAddr     string
	DatabaseURL  string
	JWTSecret    string
	AccessTTL    time.Duration
	RefreshTTL   time.Duration
	CookieSecure bool
	LogLevel     slog.Level
}

// Load đọc cấu hình; getenv thường là os.Getenv.
func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Env:          def(getenv("APP_ENV"), "dev"),
		HTTPAddr:     def(getenv("HTTP_ADDR"), ":8080"),
		DatabaseURL:  getenv("DATABASE_URL"),
		JWTSecret:    getenv("JWT_SECRET"),
		AccessTTL:    15 * time.Minute,
		RefreshTTL:   30 * 24 * time.Hour,
		CookieSecure: true,
	}
	if v := getenv("COOKIE_SECURE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return c, fmt.Errorf("COOKIE_SECURE: %w", err)
		}
		c.CookieSecure = b
	}
	if v := getenv("LOG_LEVEL"); v != "" {
		if err := c.LogLevel.UnmarshalText([]byte(strings.ToUpper(v))); err != nil {
			return c, fmt.Errorf("LOG_LEVEL: %w", err)
		}
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	return c, nil
}

// ValidateServe kiểm tra các biến bắt buộc riêng cho chế độ chạy HTTP.
func (c Config) ValidateServe() error {
	if len(c.JWTSecret) < 32 {
		return errors.New("JWT_SECRET must be at least 32 characters")
	}
	return nil
}

func def(v, d string) string {
	if v == "" {
		return d
	}
	return v
}
