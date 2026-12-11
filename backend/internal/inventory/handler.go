package inventory

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
)

// Handler là HTTP handler cho /inventory.
type Handler struct {
	Svc  *Service
	Idem *idempotency.Store // nil = không bắt Idempotency-Key ở apply kiểm kho (chỉ dùng trong test)
}

// Mount gắn route vào router /v1 (đã bọc Authenticate bên trong).
func (h *Handler) Mount(r chi.Router, tm *auth.TokenManager) {
	r.Route("/inventory", func(inv chi.Router) {
		inv.Use(auth.Authenticate(tm))
		inv.Get("/batches", httpx.Handle(h.ListBatches))
		inv.Get("/alerts", httpx.Handle(h.Alerts))
		inv.Group(func(w chi.Router) {
			w.Use(auth.RequireRole(auth.RoleOwner, auth.RoleStaff))
			w.Get("/receipts/{id}", httpx.Handle(h.GetReceipt))
			w.Post("/receipts", httpx.Handle(h.CreateReceipt))
			w.Post("/receipts/{id}/complete", httpx.Handle(h.CompleteReceipt))
			w.Post("/adjustments", httpx.Handle(h.CreateAdjustment))
		})
		inv.With(auth.RequireRole(auth.RoleOwner)).
			Post("/adjustments/{id}/complete", httpx.Handle(h.CompleteAdjustment))
		h.mountStocktakes(inv)
	})
	h.mountSupplierReturns(r, tm)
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

// checkPastFlag: chỉ OWNER được dùng allow_past_expiry.
func checkPastFlag(p auth.Principal, allow bool) error {
	if allow && !canSeeCost(p.Role) {
		return httpx.Forbidden("allow_past_expiry requires OWNER")
	}
	return nil
}

func (h *Handler) CreateReceipt(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in ReceiptInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := checkPastFlag(p, in.AllowPastExpiry); err != nil {
		return err
	}
	rc, err := h.Svc.CreateReceipt(r.Context(), p, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, rc)
	return nil
}

func (h *Handler) CompleteReceipt(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		AllowPastExpiry bool `json:"allow_past_expiry"`
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, httpx.MaxBodyBytes))
	if err != nil {
		return httpx.Validation(httpx.FieldError{Field: "body", Message: "cannot read body"})
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			return httpx.Validation(httpx.FieldError{Field: "body", Message: "invalid JSON: " + err.Error()})
		}
	}
	if err := checkPastFlag(p, in.AllowPastExpiry); err != nil {
		return err
	}
	rc, err := h.Svc.CompleteReceipt(r.Context(), p, id, in.AllowPastExpiry)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, rc)
	return nil
}

func (h *Handler) CreateAdjustment(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in AdjustmentInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	a, err := h.Svc.CreateAdjustment(r.Context(), p, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, a)
	return nil
}

func (h *Handler) CompleteAdjustment(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	a, err := h.Svc.CompleteAdjustment(r.Context(), p, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, a)
	return nil
}

func (h *Handler) ListBatches(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	var f BatchFilter
	if v := q.Get("product_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			return fieldErr("product_id", "must be a positive integer")
		}
		f.ProductID = &id
	}
	if v := q.Get("expiry_before"); v != "" {
		s := v
		d, err := parseDate("expiry_before", &s)
		if err != nil {
			return err
		}
		f.ExpiryBefore = d
	}
	if v := q.Get("include_empty"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fieldErr("include_empty", "must be a boolean")
		}
		f.IncludeEmpty = b
	}
	pg, err := httpx.ParsePage(q, maxBatchRows, 200)
	if err != nil {
		return err
	}
	if pg.Paged {
		f.AfterID, f.Limit = pg.After, pg.Limit
	}
	items, err := h.Svc.ListBatches(r.Context(), p.Role, f)
	if err != nil {
		return err
	}
	var next *string
	if pg.Paged {
		var keep int
		keep, next = pg.Trim(len(items), func(i int) int64 { return items[i].ID })
		items = items[:keep]
	}
	httpx.WritePage(w, items, next)
	return nil
}

func (h *Handler) Alerts(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	a, err := h.Svc.GetAlerts(r.Context(), p.Role)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, a)
	return nil
}

// GetReceipt xử lý GET /inventory/receipts/{id} (OWNER/STAFF).
func (h *Handler) GetReceipt(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	rc, err := h.Svc.GetReceipt(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, rc)
	return nil
}
