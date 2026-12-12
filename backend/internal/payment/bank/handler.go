package bank

import (
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/payment/vietqr"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Handler gồm webhook và API quản lý CK chưa gán.
type Handler struct {
	Svc     *Service
	Secrets map[string]Secrets // theo provider
	Log     *slog.Logger
}

// SecretsFromEnv đọc SEPAY_API_KEY, SEPAY_HMAC_SECRET.
func SecretsFromEnv(getenv func(string) string) map[string]Secrets {
	return map[string]Secrets{"sepay": {APIKey: getenv("SEPAY_API_KEY"), HMACSecret: getenv("SEPAY_HMAC_SECRET")}}
}

// Mount gắn: POST /webhooks/bank/{provider}, POST /pos/vietqr, GET /bank-transactions/unmatched, POST /bank-transactions/{id}/assign.
func Mount(r chi.Router, pool *pgxpool.Pool, tm *auth.TokenManager, log *slog.Logger, getenv func(string) string) {
	h := &Handler{Svc: &Service{Pool: pool}, Secrets: SecretsFromEnv(getenv), Log: log}
	r.Post("/webhooks/bank/{provider}", httpx.Handle(h.Webhook))

	authn := auth.Authenticate(tm)
	r.With(authn, auth.RequireRole(auth.RoleOwner, auth.RoleStaff)).
		Post("/pos/vietqr", httpx.Handle((&vietqr.Handler{Pool: pool}).Generate))
	r.With(authn, auth.RequireRole(auth.RoleOwner, auth.RoleStaff)).
		Get("/pos/vietqr/{ref}/status", httpx.Handle((&vietqr.Handler{Pool: pool}).Status))
	r.Route("/bank-transactions", func(b chi.Router) {
		b.Use(authn, auth.RequireRole(auth.RoleOwner, auth.RoleStaff))
		b.Get("/unmatched", httpx.Handle(h.ListUnmatched))
		b.Post("/{id}/assign", httpx.Handle(h.Assign))
	})
}

// Webhook nhận giao dịch từ ngân hàng; luôn trả nhanh {"success":true} nếu hợp lệ.
func (h *Handler) Webhook(w http.ResponseWriter, r *http.Request) error {
	provider := strings.ToLower(chi.URLParam(r, "provider"))
	sec, ok := h.Secrets[provider]
	if !ok {
		return httpx.NotFound("unknown provider")
	}
	if !sec.Configured() {
		return httpx.New(http.StatusServiceUnavailable, "WEBHOOK_NOT_CONFIGURED", "Webhook chưa cấu hình", "")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, httpx.MaxBodyBytes))
	if err != nil {
		return httpx.Validation(httpx.FieldError{Field: "body", Message: "cannot read body"})
	}
	if !sec.Verify(r.Header, body) {
		return httpx.Unauthorized("invalid webhook credentials")
	}
	t, err := ParseSePay(body)
	if err != nil {
		return httpx.Validation(httpx.FieldError{Field: "body", Message: err.Error()})
	}
	res, err := h.Svc.Ingest(r.Context(), provider, t, body)
	if err != nil {
		return err
	}
	// Không log nội dung/số tài khoản ở mức info (chỉ id giao dịch + kết quả).
	h.Log.InfoContext(r.Context(), "bank webhook", "provider", provider, "txn_id", t.ProviderTxnID,
		"duplicate", res.Duplicate, "matched", res.Matched)
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"success": true})
	return nil
}

// ListUnmatched: GET /bank-transactions/unmatched?limit=&offset=.
func (h *Handler) ListUnmatched(w http.ResponseWriter, r *http.Request) error {
	limit, offset := 50, 0
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 200 {
		limit = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && v > 0 {
		offset = v
	}
	items, err := h.Svc.ListUnmatched(r.Context(), limit, offset)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// Assign: POST /bank-transactions/{id}/assign {"order_code":"SM..."}.
func (h *Handler) Assign(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return httpx.NotFound("invalid id")
	}
	var in struct {
		OrderCode string `json:"order_code"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	code := ExtractOrderCode(in.OrderCode)
	if code == "" || code != strings.ToUpper(strings.TrimSpace(in.OrderCode)) {
		return httpx.Validation(httpx.FieldError{Field: "order_code", Message: "must match SM + 10 digits"})
	}
	res, err := h.Svc.Assign(r.Context(), id, code, p.UserID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, res)
	return nil
}
