package auth

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// RefreshCookieName là tên cookie refresh (openapi /auth/login).
const RefreshCookieName = "refresh_token"

// Handler là HTTP handler cho /auth.
type Handler struct {
	Svc          *Service
	CookieSecure bool
	Issue        IssueApprovalFunc // order.IssueApproval, nối ở server (tránh import vòng)
}

// Routes: public (login, refresh) và protected (logout, me) -- router tự gắn Authenticate cho protected.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	res, err := h.Svc.Login(r.Context(), in.Username, in.Password, r.UserAgent(), clientIP(r))
	if err != nil {
		return err
	}
	h.setCookie(w, res.RefreshCookie, res.RefreshExpiry)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token": res.AccessToken, "expires_in": res.ExpiresIn, "user": res.User,
	})
	return nil
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) error {
	c, err := r.Cookie(RefreshCookieName)
	if err != nil {
		return httpx.Unauthorized("missing refresh token")
	}
	res, err := h.Svc.Refresh(r.Context(), c.Value)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token": res.AccessToken, "expires_in": res.ExpiresIn, "user": res.User,
	})
	return nil
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	if err := h.Svc.Logout(r.Context(), p.SessionID); err != nil {
		return err
	}
	h.setCookie(w, "", time.Unix(0, 0))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user_id": p.UserID, "role": p.Role})
	return nil
}

func (h *Handler) setCookie(w http.ResponseWriter, value string, expires time.Time) {
	c := &http.Cookie{
		Name: RefreshCookieName, Value: value, Path: "/v1/auth",
		HttpOnly: true, Secure: h.CookieSecure, SameSite: http.SameSiteStrictMode,
		Expires: expires,
	}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

// clientIP lấy IP: RemoteAddr đã được middleware.RealIP xử lý (Caddy/Cloudflare đứng trước).
func clientIP(r *http.Request) netip.Addr {
	if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return ap.Addr().Unmap()
	}
	if a, err := netip.ParseAddr(r.RemoteAddr); err == nil {
		return a.Unmap()
	}
	return netip.Addr{}
}

// ---------------------------------------------------------------- B-18: PIN, thiết bị, me, settings

// DeviceTokenHeader là header chứa device_token của thiết bị tin cậy.
const DeviceTokenHeader = "X-Device-Token"

func idParam(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.NotFound("invalid id")
	}
	return id, nil
}

// LoginPIN: POST /auth/pin.
func (h *Handler) LoginPIN(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		UserID      int64  `json:"user_id"`
		Pin         string `json:"pin"`
		DeviceToken string `json:"device_token"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	res, err := h.Svc.LoginPIN(r.Context(), in.UserID, in.Pin, in.DeviceToken, r.UserAgent(), clientIP(r))
	if err != nil {
		return err
	}
	h.setCookie(w, res.RefreshCookie, res.RefreshExpiry)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token": res.AccessToken, "expires_in": res.ExpiresIn, "user": res.User,
	})
	return nil
}

// StaffList: GET /auth/pin/staff-list (header X-Device-Token).
func (h *Handler) StaffList(w http.ResponseWriter, r *http.Request) error {
	out, err := h.Svc.StaffList(r.Context(), r.Header.Get(DeviceTokenHeader))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// VerifyPIN: POST /auth/verify-pin.
func (h *Handler) VerifyPIN(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	var in struct {
		Pin    string `json:"pin"`
		Action string `json:"action"`
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if h.Issue == nil {
		return httpx.Internal()
	}
	res, err := h.Svc.VerifyOwnerPIN(r.Context(), p.UserID, in.Pin, in.Action, in.Reason, h.Issue)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, res)
	return nil
}

func (h *Handler) ListDevices(w http.ResponseWriter, r *http.Request) error {
	out, err := h.Svc.ListDevices(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (h *Handler) RegisterDevice(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	var in struct {
		Name string `json:"name"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	id, tok, err := h.Svc.RegisterDevice(r.Context(), p.UserID, in.Name)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "device_token": tok})
	return nil
}

func (h *Handler) RevokeDevice(w http.ResponseWriter, r *http.Request) error {
	id, err := idParam(r)
	if err != nil {
		return err
	}
	if err := h.Svc.RevokeDevice(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// SetUserPIN: PUT /users/{id}/pin.
func (h *Handler) SetUserPIN(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	id, err := idParam(r)
	if err != nil {
		return err
	}
	var in struct {
		Pin      string `json:"pin"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := h.Svc.SetPIN(r.Context(), p, id, in.Pin, in.Password); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) GetPreferences(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	out, err := h.Svc.GetPreferences(r.Context(), p.UserID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (h *Handler) PatchPreferences(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	var in Preferences
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := h.Svc.SetPreferences(r.Context(), p, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (h *Handler) Home(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	out, err := h.Svc.Home(r.Context(), p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// ListSettings: GET /settings (OWNER). Secret trả ***.
func (h *Handler) ListSettings(w http.ResponseWriter, r *http.Request) error {
	out, err := h.Svc.AllSettings(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// PatchSettings: PATCH /settings (OWNER), body là object các khóa cần đổi.
func (h *Handler) PatchSettings(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	var in map[string]json.RawMessage
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := h.Svc.PatchSettings(r.Context(), p.UserID, in, clientIP(r))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// GetSetting: GET /settings/{key} (OWNER).
func (h *Handler) GetSetting(w http.ResponseWriter, r *http.Request) error {
	out, err := h.Svc.GetSetting(r.Context(), chi.URLParam(r, "key"))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// PutSetting: PUT /settings/{key} (OWNER), body {"value": ...}.
func (h *Handler) PutSetting(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	var in struct {
		Value json.RawMessage `json:"value"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if len(in.Value) == 0 {
		return httpx.Validation(httpx.FieldError{Field: "value", Message: "required"})
	}
	out, err := h.Svc.PutSetting(r.Context(), p.UserID, chi.URLParam(r, "key"), in.Value, clientIP(r))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// PublicSettings: GET /settings/public (không cần đăng nhập, cache 60s).
func (h *Handler) PublicSettings(w http.ResponseWriter, r *http.Request) error {
	out, err := h.Svc.PublicSettings(r.Context())
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}
