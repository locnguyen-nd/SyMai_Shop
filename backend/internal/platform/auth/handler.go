package auth

import (
	"net/http"
	"net/netip"
	"time"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// RefreshCookieName là tên cookie refresh (openapi /auth/login).
const RefreshCookieName = "refresh_token"

// Handler là HTTP handler cho /auth.
type Handler struct {
	Svc          *Service
	CookieSecure bool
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
