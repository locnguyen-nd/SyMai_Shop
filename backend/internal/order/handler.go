package order

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
)

// Handler là HTTP handler cho /pos/orders.
type Handler struct{ Svc *Service }

// Mount gắn POST /pos/orders vào router /v1. OWNER/STAFF được bán.
// Idempotency scope 'pos.order' gắn theo user (scope = pos.order:<user_id>) để key của 2 thu ngân không bao giờ va nhau
// (finding review B-01 #4).
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager, idem *idempotency.Store) {
	h := &Handler{Svc: svc}
	MountTransition(r, h, tm)
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner, auth.RoleStaff), scopedIdempotency(idem, "order.return"))
		g.Post("/orders/{id}/returns", httpx.Handle(h.CreateReturn))
	})
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner, auth.RoleStaff))
		g.Get("/orders/{id}/returns", httpx.Handle(h.ListReturns))
	})
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner, auth.RoleStaff), perUserIdempotency(idem))
		g.Post("/pos/orders", httpx.Handle(h.Create))
	})
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner, auth.RoleStaff))
		g.Get("/orders", httpx.Handle(h.List))
		g.Get("/orders/lookup", httpx.Handle(h.Lookup))
		g.Get("/orders/{id}", httpx.Handle(h.Get))
	})
}

func perUserIdempotency(idem *idempotency.Store) func(http.Handler) http.Handler {
	return scopedIdempotency(idem, "pos.order")
}

func scopedIdempotency(idem *idempotency.Store, scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, _ := auth.FromContext(r.Context())
			idem.Middleware(fmt.Sprintf("%s:%d", scope, p.UserID))(next).ServeHTTP(w, r)
		})
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	var in PosOrderInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	o, err := h.Svc.CreatePosOrder(r.Context(), p, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, o)
	return nil
}
