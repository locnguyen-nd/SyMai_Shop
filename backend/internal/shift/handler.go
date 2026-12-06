package shift

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
)

// Handler là HTTP handler cho /pos/shifts và /cash-entries.
type Handler struct{ Svc *Service }

// Mount gắn route; OWNER và STAFF được vào, quyền theo từng ca kiểm trong service.
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager, idem *idempotency.Store) {
	h := &Handler{Svc: svc}
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner, auth.RoleStaff))
		g.Post("/pos/shifts/open", httpx.Handle(h.Open))
		g.Get("/pos/shifts/current", httpx.Handle(h.Current))
		g.Get("/pos/shifts", httpx.Handle(h.List))
		g.Get("/pos/shifts/{id}", httpx.Handle(h.Report))
		g.Post("/pos/shifts/{id}/close", httpx.Handle(h.Close))
		g.Get("/cash-entries", httpx.Handle(h.ListEntries))
		g.With(perUserIdempotency(idem)).Post("/cash-entries", httpx.Handle(h.CreateEntry))
	})
}

func perUserIdempotency(idem *idempotency.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, _ := auth.FromContext(r.Context())
			idem.Middleware(fmt.Sprintf("cash.entry:%d", p.UserID))(next).ServeHTTP(w, r)
		})
	}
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

func (h *Handler) Open(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in OpenInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	s, err := h.Svc.Open(r.Context(), p, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, s)
	return nil
}

func (h *Handler) Current(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	s, err := h.Svc.Current(r.Context(), p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, s)
	return nil
}

func (h *Handler) Close(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in CloseInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	res, err := h.Svc.Close(r.Context(), p, id, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, res)
	return nil
}

func (h *Handler) Report(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	rep, err := h.Svc.Report(r.Context(), p, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, rep)
	return nil
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	limit := defaultLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			return fieldErr("limit", "out of range")
		}
		limit = n
	}
	var uid *int64
	if v := q.Get("user_id"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return fieldErr("user_id", "must be a positive integer")
		}
		uid = &n
	}
	onlyVar := q.Get("has_variance") == "true"
	items, err := h.Svc.List(r.Context(), p, uid, onlyVar, limit)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (h *Handler) CreateEntry(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in CashEntryInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	e, err := h.Svc.CreateEntry(r.Context(), p, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, e)
	return nil
}

func (h *Handler) ListEntries(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("shift_id"), 10, 64)
	if err != nil || id <= 0 {
		return fieldErr("shift_id", "required positive integer")
	}
	items, err := h.Svc.ListEntries(r.Context(), p, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}
