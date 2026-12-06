package testutil

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
	"github.com/symaishop/symaishop/internal/platform/server"
)

// JWTSecret dùng cho test.
const JWTSecret = "test-secret-test-secret-test-secret-0123"

// App là ứng dụng đầy đủ trên DB test.
type App struct {
	Router chi.Router
	Pool   *pgxpool.Pool
	Tokens *auth.TokenManager
	Idem   *idempotency.Store
	URL    string
}

// NewApp dựng router thật trên DB test mới đã migrate.
func NewApp(t *testing.T) *App {
	t.Helper()
	pool, url := NewDB(t, true)
	tm, err := auth.NewTokenManager(JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	idem := idempotency.NewStore(pool)
	r := server.New(server.Deps{
		Pool: pool, Tokens: tm, Auth: auth.NewService(pool, tm, 24*time.Hour), Idempotency: idem,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), CookieSecure: true,
	})
	return &App{Router: r, Pool: pool, Tokens: tm, Idem: idem, URL: url}
}
