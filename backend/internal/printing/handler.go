package printing

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

type agentKey struct{}

// AgentAuth yêu cầu Bearer token của Print Agent; token này chỉ dùng được cho /agent/print/*.
func (s *Service) AgentAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		const prefix = "bearer "
		if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
			httpx.WriteProblem(w, httpx.Unauthorized("missing agent token"))
			return
		}
		id, err := s.AuthAgent(r.Context(), strings.TrimSpace(h[len(prefix):]))
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), agentKey{}, id)))
	})
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.NotFound("invalid id")
	}
	return id, nil
}

// Mount gắn /orders/{id}/receipt, /print/*, /agent/print/* vào /v1.
func Mount(r chi.Router, s *Service, tm *auth.TokenManager) {
	both := auth.RequireRole(auth.RoleOwner, auth.RoleStaff)
	owner := auth.RequireRole(auth.RoleOwner)
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm))
		g.With(both).Get("/orders/{id}/receipt", httpx.Handle(s.handleReceipt))
		g.With(both).Get("/orders/{id}/pay-qr", httpx.Handle(s.handlePayQR))
		g.With(both).Get("/print/printers", httpx.Handle(s.handleListPrinters))
		g.With(owner).Post("/print/printers", httpx.Handle(s.handleCreatePrinter))
		g.With(owner).Patch("/print/printers/{id}", httpx.Handle(s.handlePatchPrinter))
		g.With(owner).Delete("/print/printers/{id}", httpx.Handle(s.handleDeletePrinter))
		g.With(owner).Post("/print/printers/{id}/test", httpx.Handle(s.handleTestPrinter))
		g.With(owner).Post("/print/agents", httpx.Handle(s.handleCreateAgent))
		g.With(owner).Get("/print/agents", httpx.Handle(s.handleListAgents))
		g.With(both).Post("/print/jobs", httpx.Handle(s.handleCreateJob))
		g.With(both).Get("/print/jobs/{id}", httpx.Handle(s.handleGetJob))
		g.With(both).Post("/print/jobs/{id}/retry", httpx.Handle(s.handleRetryJob))
	})
	r.Group(func(g chi.Router) {
		g.Use(s.AgentAuth)
		g.Post("/agent/print/claim", httpx.Handle(s.handleClaim))
		g.Post("/agent/print/{id}/result", httpx.Handle(s.handleResult))
	})
}

// handlePayQR: GET /orders/{id}/pay-qr — VietQR động cho phần còn phải trả của đơn (nội dung CK = mã đơn).
// required=false khi đơn đã trả đủ / chưa cấu hình ngân hàng. Dùng cho bản in/xem trước ở trình duyệt.
func (s *Service) handlePayQR(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	d, err := LoadReceipt(r.Context(), s.pool, id)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	if d.PayQR == "" {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"required": false})
		return nil
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"required": true, "payload": d.PayQR, "amount": d.PayAmount, "content": d.Code, "account": d.PayAccount})
	return nil
}

func (s *Service) handleReceipt(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	paper := 80
	if v := r.URL.Query().Get("paper"); v != "" {
		if paper, err = strconv.Atoi(v); err != nil || DotsFor(paper) == 0 {
			return bad("paper", "must be 58 or 80")
		}
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "escpos"
	}
	switch format {
	case "escpos", "png", "pdf", "html":
	default:
		return bad("format", "must be escpos, png, pdf or html")
	}
	img, err := RenderOrderDoc(r.Context(), s.pool, "RECEIPT", id, paper)
	if err != nil {
		return err
	}
	var body []byte
	var ctype string
	switch format {
	case "escpos":
		body, ctype = EscposRaster(img), "application/octet-stream"
	case "png":
		body, err = EncodePNG(img)
		ctype = "image/png"
	case "pdf":
		body, err = EncodePDF(img)
		ctype = "application/pdf"
	case "html":
		var p []byte
		if p, err = EncodePNG(img); err == nil {
			body = EncodeHTML(p, "Hóa đơn", paper)
		}
		ctype = "text/html; charset=utf-8"
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
	return nil
}

func (s *Service) handleListPrinters(w http.ResponseWriter, r *http.Request) error {
	ps, err := s.ListPrinters(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, ps)
	return nil
}

func (s *Service) handleCreatePrinter(w http.ResponseWriter, r *http.Request) error {
	var in PrinterInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p, err := s.SavePrinter(r.Context(), 0, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, p)
	return nil
}

func (s *Service) handlePatchPrinter(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in PrinterInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p, err := s.SavePrinter(r.Context(), int(id), in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (s *Service) handleDeletePrinter(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.DisablePrinter(r.Context(), int(id)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handleTestPrinter(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	p, _ := auth.FromContext(r.Context())
	j, err := s.TestJob(r.Context(), int(id), p.UserID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusAccepted, j)
	return nil
}

func (s *Service) handleCreateAgent(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name string `json:"name"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	id, token, err := s.CreateAgent(r.Context(), in.Name)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "token": token})
	return nil
}

func (s *Service) handleListAgents(w http.ResponseWriter, r *http.Request) error {
	as, err := s.ListAgents(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, as)
	return nil
}

func (s *Service) handleCreateJob(w http.ResponseWriter, r *http.Request) error {
	key := r.Header.Get("Idempotency-Key")
	idem, err := uuid.Parse(key)
	if err != nil {
		msg := "header is required"
		if key != "" {
			msg = "must be a UUID"
		}
		return bad("Idempotency-Key", msg)
	}
	var in struct {
		PrinterID *int   `json:"printer_id"`
		DocType   string `json:"doc_type"`
		RefID     int64  `json:"ref_id"`
		Copies    int    `json:"copies"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p, _ := auth.FromContext(r.Context())
	j, err := s.CreateJob(r.Context(), CreateJobInput{PrinterID: in.PrinterID, DocType: in.DocType, RefID: in.RefID, Copies: in.Copies, IdemKey: idem, UserID: p.UserID})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusAccepted, j)
	return nil
}

func (s *Service) handleGetJob(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	j, err := s.GetJob(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, j)
	return nil
}

func (s *Service) handleRetryJob(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	j, err := s.RetryJob(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusAccepted, j)
	return nil
}

func (s *Service) handleClaim(w http.ResponseWriter, r *http.Request) error {
	agentID, _ := r.Context().Value(agentKey{}).(int)
	c, err := s.Claim(r.Context(), agentID)
	if err != nil {
		return err
	}
	if c == nil {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"job_id": c.JobID, "host": c.Host, "port": c.Port, "payload_b64": base64.StdEncoding.EncodeToString(c.Payload),
	})
	return nil
}

func (s *Service) handleResult(w http.ResponseWriter, r *http.Request) error {
	agentID, _ := r.Context().Value(agentKey{}).(int)
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		OK    *bool  `json:"ok"`
		Error string `json:"error"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.OK == nil {
		return bad("ok", "required")
	}
	if err := s.ReportResult(r.Context(), agentID, id, *in.OK, in.Error); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
