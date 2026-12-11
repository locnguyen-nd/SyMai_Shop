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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/campaign"
	"github.com/symaishop/symaishop/internal/cash"
	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/customer"
	"github.com/symaishop/symaishop/internal/einvoice"
	"github.com/symaishop/symaishop/internal/inventory"
	"github.com/symaishop/symaishop/internal/label"
	"github.com/symaishop/symaishop/internal/loyalty"
	"github.com/symaishop/symaishop/internal/marketing"
	"github.com/symaishop/symaishop/internal/notify"
	"github.com/symaishop/symaishop/internal/order"
	"github.com/symaishop/symaishop/internal/payment/bank"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
	"github.com/symaishop/symaishop/internal/printing"
	"github.com/symaishop/symaishop/internal/promo"
	"github.com/symaishop/symaishop/internal/purchasing"
	"github.com/symaishop/symaishop/internal/receiptscan"
	"github.com/symaishop/symaishop/internal/report"
	"github.com/symaishop/symaishop/internal/shift"
	"github.com/symaishop/symaishop/internal/store"
	"github.com/symaishop/symaishop/internal/supplier"
)

// Deps là phụ thuộc của router.
type Deps struct {
	Pool         *pgxpool.Pool
	Tokens       *auth.TokenManager
	Auth         *auth.Service
	Idempotency  *idempotency.Store
	Log          *slog.Logger
	CookieSecure bool
	Store        *store.Service  // nil -> dựng mặc định từ biến môi trường
	Notify       *notify.Service // nil -> dựng mặc định (I-02); main dùng chung với dispatcher
}

// New dựng router. Module nghiệp vụ sau này gắn thêm route vào /v1 qua Router.Route/Mount.
func New(d Deps) *chi.Mux {
	if d.Store == nil {
		d.Store = store.NewService(d.Pool, d.Log, store.ConfigFromEnv(os.Getenv))
	}
	if d.Notify == nil {
		d.Notify = notify.NewService(d.Pool, d.Log, notify.ConfigFromEnv(os.Getenv))
	}
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, httpx.Recoverer(d.Log), httpx.AccessLog(d.Log))
	r.Use(httpx.CORS(httpx.CORSOrigins(os.Getenv))) // POS cross-origin có credentials; /v1/store/* giữ CORS riêng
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

	ah := &auth.Handler{Svc: d.Auth, CookieSecure: d.CookieSecure,
		Issue: func(ctx context.Context, approverID, requesterID int64, action, reason string, now time.Time) (string, time.Time, error) {
			return order.IssueApprovalFor(ctx, d.Pool, approverID, requesterID, action, reason, now)
		}}
	authn := auth.Authenticate(d.Tokens)
	ownerOnly := auth.RequireRole(auth.RoleOwner)
	r.Route("/v1", func(v1 chi.Router) {
		v1.Route("/auth", func(a chi.Router) {
			a.Post("/login", httpx.Handle(ah.Login))
			a.Post("/refresh", httpx.Handle(ah.Refresh))
			a.Post("/pin", httpx.Handle(ah.LoginPIN))
			a.Get("/pin/staff-list", httpx.Handle(ah.StaffList))
			a.Group(func(p chi.Router) {
				p.Use(authn)
				p.Post("/logout", httpx.Handle(ah.Logout))
				p.Get("/me", httpx.Handle(ah.Me))
				p.Post("/verify-pin", httpx.Handle(ah.VerifyPIN))
				p.With(ownerOnly).Get("/devices", httpx.Handle(ah.ListDevices))
				p.With(ownerOnly).Post("/devices", httpx.Handle(ah.RegisterDevice))
				p.With(ownerOnly).Delete("/devices/{id}", httpx.Handle(ah.RevokeDevice))
			})
		})
		v1.Get("/settings/public", httpx.Handle(ah.PublicSettings))
		v1.Group(func(g chi.Router) {
			g.Use(authn)
			g.Put("/users/{id}/pin", httpx.Handle(ah.SetUserPIN))
			g.Get("/me/preferences", httpx.Handle(ah.GetPreferences))
			g.Patch("/me/preferences", httpx.Handle(ah.PatchPreferences))
			g.Get("/me/home", httpx.Handle(ah.Home))
			g.Put("/users/{id}/password", httpx.Handle(ah.SetUserPassword))
			g.Group(func(o chi.Router) {
				o.Use(ownerOnly)
				o.Get("/settings", httpx.Handle(ah.ListSettings))
				o.Patch("/settings", httpx.Handle(ah.PatchSettings))
				o.Get("/settings/{key}", httpx.Handle(ah.GetSetting))
				o.Put("/settings/{key}", httpx.Handle(ah.PutSetting))
				o.Get("/users", httpx.Handle(ah.ListUsers))
				o.Post("/users", httpx.Handle(ah.CreateUser))
				o.Get("/users/{id}", httpx.Handle(ah.GetUser))
				o.Patch("/users/{id}", httpx.Handle(ah.PatchUser))
				o.Post("/users/{id}/pin/unlock", httpx.Handle(ah.UnlockUserPIN))
			})
		})
		catalog.Mount(v1, d.Pool, d.Tokens, catalog.R2FromEnv(os.Getenv))
		catalog.MountLookup(v1, d.Pool, d.Tokens, catalog.R2FromEnv(os.Getenv))
		(&inventory.Handler{Svc: inventory.NewService(d.Pool), Idem: d.Idempotency}).Mount(v1, d.Tokens)
		bank.Mount(v1, d.Pool, d.Tokens, d.Log, os.Getenv)
		customer.Mount(v1, customer.NewService(d.Pool), d.Tokens, d.Idempotency)
		orderSvc := order.NewService(d.Pool)
		orderSvc.Packing = order.PackingPrinterFunc(func(ctx context.Context, tx pgx.Tx, orderID int64) error {
			_, err := printing.AutoPrintPacking(ctx, tx, orderID)
			return err
		})
		einvSvc := einvoice.NewService(d.Pool, d.Log)
		orderSvc.AfterComplete = append(orderSvc.AfterComplete, loyalty.EarnHook(time.Now), einvSvc.CompleteHook())
		orderSvc.AfterReturn = append(orderSvc.AfterReturn, loyalty.ReverseHook(), einvSvc.ReturnHook())
		orderSvc.AfterCancel = append(orderSvc.AfterCancel, loyalty.CancelHook())
		order.Mount(v1, orderSvc, d.Tokens, d.Idempotency)
		einvoice.Mount(v1, einvSvc, d.Tokens)
		shift.Mount(v1, shift.NewService(d.Pool), d.Tokens, d.Idempotency)
		report.Mount(v1, report.NewService(d.Pool), d.Tokens)
		supplier.Mount(v1, supplier.NewService(d.Pool), d.Tokens, d.Idempotency)
		cash.Mount(v1, cash.NewService(d.Pool), d.Tokens, d.Idempotency)
		purchasing.Mount(v1, purchasing.NewService(d.Pool), d.Tokens)
		receiptscan.Mount(v1, receiptscan.NewService(d.Pool, receiptscan.R2Fetcher{Cfg: catalog.R2FromEnv(os.Getenv)}), d.Tokens, d.Idempotency)
		label.Mount(v1, label.NewService(d.Pool), d.Tokens)
		loyalty.Mount(v1, loyalty.NewService(d.Pool), d.Tokens)
		marketing.Mount(v1, marketing.NewService(d.Pool), d.Tokens)
		inventory.MountSuggestions(v1, inventory.NewSuggester(d.Pool), d.Tokens)
		printing.Mount(v1, printing.NewService(d.Pool), d.Tokens)
		promo.Mount(v1, promo.NewService(d.Pool), d.Tokens) // TASK-P-01: /pos/quote, /admin/gift-promotions
		store.Mount(v1, d.Store, d.Idempotency)
		notify.Mount(v1, d.Notify, d.Tokens)
		campaign.Mount(v1, campaign.NewService(d.Pool, d.Log, campaign.ConfigFromEnv(os.Getenv), d.Store), d.Tokens, d.Idempotency)
	})
	return r
}
