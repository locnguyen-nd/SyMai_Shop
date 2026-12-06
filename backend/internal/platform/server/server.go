// Package server dựng chi router: middleware chung, health, auth.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/customer"
	"github.com/symaishop/symaishop/internal/inventory"
	"github.com/symaishop/symaishop/internal/order"
	"github.com/symaishop/symaishop/internal/payment/bank"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
)

// Deps là phụ thuộc của router.
type Deps struct {
	Pool         *pgxpool.Pool
	Tokens       *auth.TokenManager
	Auth         *auth.Service
	Idempotency  *idempotency.Store
	Log          *slog.Logger
	CookieSecure bool
}

// New dựng router. Module nghiệp vụ sau này gắn thêm route vào /v1 qua Router.Route/Mount.
func New(d Deps) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, httpx.Recoverer(d.Log), httpx.AccessLog(d.Log))
	r.NotFound(httpx.NotFoundHandler)
	r.MethodNotAllowed(httpx.MethodNotAllowedHandler)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if err := d.Pool.Ping(ctx); err != nil {
			d.Log.WarnContext(req.Context(), "readyz: db ping failed", "err", err)
			httpx.WriteProblem(w, httpx.New(http.StatusServiceUnavailable, httpx.CodeInternal, "Chưa sẵn sàng", "database unavailable"))
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	ah := &auth.Handler{Svc: d.Auth, CookieSecure: d.CookieSecure}
	r.Route("/v1", func(v1 chi.Router) {
		v1.Route("/auth", func(a chi.Router) {
			a.Post("/login", httpx.Handle(ah.Login))
			a.Post("/refresh", httpx.Handle(ah.Refresh))
			a.Group(func(p chi.Router) {
				p.Use(auth.Authenticate(d.Tokens))
				p.Post("/logout", httpx.Handle(ah.Logout))
				p.Get("/me", httpx.Handle(ah.Me))
			})
		})
		catalog.Mount(v1, d.Pool, d.Tokens, catalog.R2FromEnv(os.Getenv))
		catalog.MountLookup(v1, d.Pool, d.Tokens, catalog.R2FromEnv(os.Getenv))
		(&inventory.Handler{Svc: inventory.NewService(d.Pool)}).Mount(v1, d.Tokens)
		bank.Mount(v1, d.Pool, d.Tokens, d.Log, os.Getenv)
		customer.Mount(v1, customer.NewService(d.Pool), d.Tokens, d.Idempotency)
		order.Mount(v1, order.NewService(d.Pool), d.Tokens, d.Idempotency)
	})
	return r
}
