package customer

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
)

// Handler là HTTP handler cho /customers.
type Handler struct{ Svc *Service }

// Mount gắn route /customers vào router /v1. OWNER/STAFF được dùng.
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager, idem *idempotency.Store) {
	h := &Handler{Svc: svc}
	r.Route("/customers", func(c chi.Router) {
		c.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner, auth.RoleStaff))
		c.Get("/", httpx.Handle(h.List))
		c.Post("/", httpx.Handle(h.Create))
		c.Get("/lookup", httpx.Handle(h.Lookup))
		c.Get("/{id}", httpx.Handle(h.Get))
		c.Put("/{id}", httpx.Handle(h.Update))
		c.With(auth.RequireRole(auth.RoleOwner)).Delete("/{id}", httpx.Handle(h.Delete))
		c.Get("/{id}/history", httpx.Handle(h.History))
		c.Get("/{id}/debt", httpx.Handle(h.Debt))
		c.With(idem.Middleware("payment")).Post("/{id}/debt-payments", httpx.Handle(h.PayDebt))
	})
}

func principal(r *http.Request) (auth.Principal, error) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return p, httpx.Unauthorized("authentication required")
	}
	return p, nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.NotFound("invalid id")
	}
	return id, nil
}

func intParam(r *http.Request, name string, def, min, max int) (int, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < min || n > max {
		return 0, fieldErr(name, "out of range")
	}
	return n, nil
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	if len(q.Get("q")) > 100 {
		return fieldErr("q", "too long (max 100)")
	}
	hasDebt := false
	if v := q.Get("has_debt"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fieldErr("has_debt", "must be a boolean")
		}
		hasDebt = b
	}
	limit, err := intParam(r, "limit", defaultPageSize, 1, maxPageSize)
	if err != nil {
		return err
	}
	offset, err := intParam(r, "offset", 0, 0, 1_000_000)
	if err != nil {
		return err
	}
	var after int64
	if v := q.Get("cursor"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return fieldErr("cursor", "invalid cursor")
		}
		after = n
	}
	items, next, err := h.Svc.ListPage(r.Context(), q.Get("q"), hasDebt, limit, offset, after)
	if err != nil {
		return err
	}
	var nc *string
	if next > 0 {
		s := strconv.FormatInt(next, 10)
		nc = &s
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nc})
	return nil
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	c, err := h.Svc.Create(r.Context(), p, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
	return nil
}

func (h *Handler) Debt(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	limit, err := intParam(r, "limit", defaultPageSize, 1, maxPageSize)
	if err != nil {
		return err
	}
	var before *int64
	if v := r.URL.Query().Get("before_id"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return fieldErr("before_id", "must be a positive integer")
		}
		before = &n
	}
	d, err := h.Svc.Debt(r.Context(), id, limit, before)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, d)
	return nil
}

func (h *Handler) PayDebt(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in DebtPaymentInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	res, err := h.Svc.PayDebt(r.Context(), p, id, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
	return nil
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := h.Svc.Deactivate(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	c, err := h.Svc.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, c)
	return nil
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	c, err := h.Svc.Update(r.Context(), p, id, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, c)
	return nil
}
