package einvoice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Mount gắn API hóa đơn điện tử (docs/06-integrations/einvoice.md mục 8).
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm))
		g.Get("/orders/{id}/einvoice", httpx.Handle(svc.hGetOrder))
		g.Post("/orders/{id}/einvoice", httpx.Handle(svc.hRequest))
		g.Get("/einvoices/{id}/pdf", httpx.Handle(svc.hPDF))
		g.Group(func(o chi.Router) {
			o.Use(auth.RequireRole(auth.RoleOwner))
			o.Get("/einvoices", httpx.Handle(svc.hList))
			o.Post("/einvoices/{id}/retry", httpx.Handle(svc.hRetry))
			o.Post("/einvoices/{id}/replace", httpx.Handle(svc.hReplace))
			o.Post("/einvoices/test-connection", httpx.Handle(svc.hTest))
			o.Get("/reports/einvoice", httpx.Handle(svc.hReport))
		})
	})
}

// Einvoice là hóa đơn trả ra API.
type Einvoice struct {
	ID        int64      `json:"id"`
	OrderID   int64      `json:"order_id"`
	OrderCode string     `json:"order_code,omitempty"`
	Kind      string     `json:"kind"`
	Status    string     `json:"status"`
	Reference string     `json:"reference_code"`
	InvoiceNo *string    `json:"invoice_no"`
	Series    *string    `json:"series"`
	LookupURL *string    `json:"lookup_url"`
	PDFURL    *string    `json:"pdf_url,omitempty"`
	HasPDF    bool       `json:"pdf_available"`
	Total     int64      `json:"total_amount"`
	Buyer     Buyer      `json:"buyer"`
	LastError *string    `json:"last_error"`
	ErrorCode *string    `json:"last_error_code"`
	IssuedAt  *time.Time `json:"issued_at"`
	CreatedAt time.Time  `json:"created_at"`
}

const selCols = `e.id, e.order_id, o.code, e.kind::text, e.status::text, e.reference_code, e.invoice_no, e.series, e.lookup_url, e.pdf_url,
	e.total_amount, e.buyer, e.last_error, e.last_error_code, e.issued_at, e.created_at`

func scanInv(row pgx.Row) (*Einvoice, error) {
	var e Einvoice
	var buyer []byte
	if err := row.Scan(&e.ID, &e.OrderID, &e.OrderCode, &e.Kind, &e.Status, &e.Reference, &e.InvoiceNo, &e.Series, &e.LookupURL, &e.PDFURL,
		&e.Total, &buyer, &e.LastError, &e.ErrorCode, &e.IssuedAt, &e.CreatedAt); err != nil {
		return nil, err
	}
	_ = json.Unmarshal(buyer, &e.Buyer)
	e.HasPDF = e.PDFURL != nil && *e.PDFURL != ""
	return &e, nil
}

func idParam(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.NotFound("invalid id")
	}
	return id, nil
}

func conflict(code, title string) error { return httpx.Conflict(code, title, title) }

// GET /orders/{id}/einvoice: hóa đơn hiện hành + lịch sử thay thế/điều chỉnh của đơn.
func (s *Service) hGetOrder(w http.ResponseWriter, r *http.Request) error {
	id, err := idParam(r)
	if err != nil {
		return err
	}
	rows, err := s.pool.Query(r.Context(), `SELECT `+selCols+` FROM einvoices e JOIN orders o ON o.id=e.order_id WHERE e.order_id=$1 ORDER BY e.id`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var all []*Einvoice
	for rows.Next() {
		e, err := scanInv(rows)
		if err != nil {
			return err
		}
		all = append(all, e)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(all) == 0 {
		return httpx.NotFound("đơn chưa có hóa đơn điện tử")
	}
	cur := all[0]
	for _, e := range all { // hiện hành = bản ISSUED/REPLACE mới nhất đã phát hành, nếu không thì bản đầu
		if e.Status == StatusIssued && e.Kind != KindAdjust {
			cur = e
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"current": cur, "history": all})
	return nil
}

// POST /orders/{id}/einvoice: yêu cầu xuất (hoặc cập nhật người mua khi còn PENDING).
func (s *Service) hRequest(w http.ResponseWriter, r *http.Request) error {
	id, err := idParam(r)
	if err != nil {
		return err
	}
	var in struct {
		Buyer          *Buyer `json:"buyer"`
		SaveToCustomer bool   `json:"save_to_customer"`
	}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
	}
	p, _ := auth.FromContext(r.Context())
	ctx := r.Context()
	cfg, err := LoadConfig(ctx, s.pool)
	if err != nil {
		return err
	}
	if !cfg.Enabled || cfg.Mode == ModeOff {
		return conflict("EINVOICE_NOT_ENABLED", "Chưa bật xuất hóa đơn điện tử (Cài đặt)")
	}
	var status string
	var custID *int64
	if err := s.pool.QueryRow(ctx, `SELECT status::text, customer_id FROM orders WHERE id=$1`, id).Scan(&status, &custID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("order not found")
		}
		return err
	}
	if status != "COMPLETED" {
		return conflict("EINVOICE_ORDER_NOT_COMPLETED", "Chỉ xuất hóa đơn cho đơn đã hoàn tất")
	}
	var buyer *Buyer
	if in.Buyer != nil {
		b := cleanBuyer(*in.Buyer)
		if b.TaxCode != "" && !validTaxCode(b.TaxCode) {
			return httpx.Validation(httpx.FieldError{Field: "buyer.tax_code", Message: "mã số thuế phải gồm 10 hoặc 13 chữ số"})
		}
		buyer = &b
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	bj := []byte("null")
	if buyer != nil {
		bj, _ = json.Marshal(buyer)
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET einvoice_wanted=true, einvoice_buyer = CASE WHEN $2::jsonb = 'null'::jsonb THEN einvoice_buyer ELSE $2::jsonb END WHERE id=$1`, id, bj); err != nil {
		return err
	}
	var existing int64
	var st string
	err = tx.QueryRow(ctx, `SELECT id, status::text FROM einvoices WHERE order_id=$1 AND kind='ISSUE' AND status <> 'CANCELLED'`, id).Scan(&existing, &st)
	switch {
	case err == nil && st == StatusPending:
		if buyer != nil {
			if _, err := tx.Exec(ctx, `UPDATE einvoices SET buyer=$2, updated_at=now() WHERE id=$1`, existing, bj); err != nil {
				return err
			}
		}
	case err == nil:
		return conflict("EINVOICE_ALREADY_ISSUED", "Đơn đã có hóa đơn; dùng thay thế để sửa")
	case errors.Is(err, pgx.ErrNoRows):
		if _, err := s.enqueueIssue(ctx, tx, cfg, id, true, buyer, &p.UserID, true); err != nil {
			return err
		}
	default:
		return err
	}
	if in.SaveToCustomer && buyer != nil && custID != nil && buyer.TaxCode != "" {
		if _, err := tx.Exec(ctx, `UPDATE customers SET invoice_info=$2 WHERE id=$1`, *custID, bj); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.writeOrderInv(w, r, id, http.StatusAccepted)
}

func (s *Service) writeOrderInv(w http.ResponseWriter, r *http.Request, orderID int64, status int) error {
	e, err := scanInv(s.pool.QueryRow(r.Context(), `SELECT `+selCols+` FROM einvoices e JOIN orders o ON o.id=e.order_id
		WHERE e.order_id=$1 AND e.kind='ISSUE' ORDER BY e.id DESC LIMIT 1`, orderID))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, status, e)
	return nil
}

func validTaxCode(s string) bool {
	if len(s) != 10 && len(s) != 13 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// GET /einvoices/{id}/pdf: chuyển hướng tới PDF của nhà cung cấp (không lộ token).
func (s *Service) hPDF(w http.ResponseWriter, r *http.Request) error {
	id, err := idParam(r)
	if err != nil {
		return err
	}
	var url *string
	if err := s.pool.QueryRow(r.Context(), `SELECT pdf_url FROM einvoices WHERE id=$1`, id).Scan(&url); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("einvoice not found")
		}
		return err
	}
	if url == nil || *url == "" {
		return httpx.NotFound("hóa đơn chưa có PDF")
	}
	if r.URL.Query().Get("stream") != "1" {
		http.Redirect(w, r, *url, http.StatusFound)
		return nil
	}
	return streamPDF(r.Context(), w, *url)
}

const maxPDFBytes = 10 << 20

// streamPDF tải PDF từ URL đã lưu trong DB (không nhận URL từ client) rồi trả lại để app nhúng/chia sẻ
// (nhà cung cấp chặn iframe và CORS).
func streamPDF(ctx context.Context, w http.ResponseWriter, u string) error {
	if !strings.HasPrefix(u, "https://") {
		return httpx.NotFound("hóa đơn chưa có PDF hợp lệ")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return httpx.NotFound("không tải được PDF từ nhà cung cấp")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return httpx.NotFound("nhà cung cấp chưa trả PDF")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPDFBytes+1))
	if err != nil || len(b) > maxPDFBytes {
		return httpx.NotFound("PDF không hợp lệ")
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = w.Write(b)
	return nil
}

// GET /einvoices (OWNER): lọc status, from, to (YYYY-MM-DD), q (mã đơn/số HĐ); phân trang cursor theo id giảm dần.
func (s *Service) hList(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	limit := 50
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 && n <= 200 {
		limit = n
	}
	var before int64
	if v := q.Get("cursor"); v != "" {
		before, _ = strconv.ParseInt(v, 10, 64)
	}
	rows, err := s.pool.Query(r.Context(), `
		SELECT `+selCols+` FROM einvoices e JOIN orders o ON o.id=e.order_id
		 WHERE ($1='' OR e.status::text=$1)
		   AND ($2='' OR (e.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date >= $2::date)
		   AND ($3='' OR (e.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date <= $3::date)
		   AND ($4='' OR o.code ILIKE '%'||$4||'%' OR e.invoice_no = $4)
		   AND ($5 = 0 OR e.id < $5)
		 ORDER BY e.id DESC LIMIT $6`, strings.ToUpper(q.Get("status")), q.Get("from"), q.Get("to"), q.Get("q"), before, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []*Einvoice{}
	for rows.Next() {
		e, err := scanInv(rows)
		if err != nil {
			return err
		}
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		c := strconv.FormatInt(items[limit-1].ID, 10)
		next = &c
	}
	httpx.WritePage(w, items, next)
	return nil
}

// POST /einvoices/{id}/retry (OWNER).
func (s *Service) hRetry(w http.ResponseWriter, r *http.Request) error {
	id, err := idParam(r)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(r.Context(), `
		UPDATE einvoices SET status = CASE WHEN COALESCE(tracking_code,'')='' THEN 'PENDING'::einvoice_status ELSE 'SUBMITTED'::einvoice_status END,
		       attempts=0, next_attempt_at=now(), last_error=NULL, last_error_code=NULL, updated_at=now()
		 WHERE id=$1 AND status IN ('FAILED','NEEDS_ACTION')`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return conflict("EINVOICE_NOT_RETRYABLE", "Chỉ thử lại hóa đơn đang lỗi")
	}
	e, err := scanInv(s.pool.QueryRow(r.Context(), `SELECT `+selCols+` FROM einvoices e JOIN orders o ON o.id=e.order_id WHERE e.id=$1`, id))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusAccepted, e)
	return nil
}

// POST /einvoices/{id}/replace (OWNER): hóa đơn thay thế (sửa người mua/nội dung theo đơn hiện tại).
func (s *Service) hReplace(w http.ResponseWriter, r *http.Request) error {
	id, err := idParam(r)
	if err != nil {
		return err
	}
	var in struct {
		Buyer  *Buyer `json:"buyer"`
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Reason) == "" {
		return httpx.Validation(httpx.FieldError{Field: "reason", Message: "bắt buộc nhập lý do"})
	}
	var buyer *Buyer
	if in.Buyer != nil {
		b := cleanBuyer(*in.Buyer)
		if b.TaxCode != "" && !validTaxCode(b.TaxCode) {
			return httpx.Validation(httpx.FieldError{Field: "buyer.tax_code", Message: "mã số thuế phải gồm 10 hoặc 13 chữ số"})
		}
		buyer = &b
	}
	p, _ := auth.FromContext(r.Context())
	ctx := r.Context()
	var orderID int64
	var st, kind string
	if err := s.pool.QueryRow(ctx, `SELECT order_id, status::text, kind::text FROM einvoices WHERE id=$1`, id).Scan(&orderID, &st, &kind); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("einvoice not found")
		}
		return err
	}
	if st != StatusIssued || kind == KindAdjust {
		return conflict("EINVOICE_NOT_REPLACEABLE", "Chỉ thay thế hóa đơn đã phát hành")
	}
	cfg, err := LoadConfig(ctx, s.pool)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	nid, err := s.insertFollowUp(ctx, tx, cfg, orderID, nil, KindReplace, buyer, in.Reason, &p.UserID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after) VALUES ($1,'einvoice.replace','einvoice',$2,$3::jsonb)`,
		p.UserID, id, `{"reason":`+strconv.Quote(in.Reason)+`}`); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	e, err := scanInv(s.pool.QueryRow(ctx, `SELECT `+selCols+` FROM einvoices e JOIN orders o ON o.id=e.order_id WHERE e.id=$1`, nid))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusAccepted, e)
	return nil
}

// POST /einvoices/test-connection (OWNER): gọi nhà cung cấp lấy hạn mức để kiểm cấu hình/token.
func (s *Service) hTest(w http.ResponseWriter, r *http.Request) error {
	cfg, err := LoadConfig(r.Context(), s.pool)
	if err != nil {
		return err
	}
	out := map[string]any{"provider": cfg.ProviderName, "env": cfg.Env, "ok": false}
	q, err := s.Factory(cfg).Quota(r.Context())
	if err != nil {
		out["error"] = err.Error()
	} else {
		out["ok"] = true
		if q >= 0 {
			out["quota_remaining"] = q
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// GET /reports/einvoice (OWNER): đếm theo trạng thái, tổng tiền đã phát hành theo ngày (30 ngày) và hạn mức.
func (s *Service) hReport(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	counts := map[string]int64{}
	rows, err := s.pool.Query(ctx, `SELECT status::text, count(*) FROM einvoices GROUP BY 1`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var k string
		var n int64
		if err := rows.Scan(&k, &n); err != nil {
			rows.Close()
			return err
		}
		counts[k] = n
	}
	rows.Close()
	type day struct {
		Day    string `json:"day"`
		Count  int64  `json:"count"`
		Amount int64  `json:"amount"`
	}
	days := []day{}
	rows, err = s.pool.Query(ctx, `SELECT to_char((issued_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date,'YYYY-MM-DD'), count(*), COALESCE(sum(total_amount),0)
		FROM einvoices WHERE status='ISSUED' AND kind='ISSUE' AND issued_at >= now() - interval '30 days' GROUP BY 1 ORDER BY 1`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var d day
		if err := rows.Scan(&d.Day, &d.Count, &d.Amount); err != nil {
			rows.Close()
			return err
		}
		days = append(days, d)
	}
	rows.Close()
	cfg, _ := LoadConfig(ctx, s.pool)
	out := map[string]any{"by_status": counts, "issued_by_day": days, "mode": cfg.Mode, "enabled": cfg.Enabled}
	if cfg.Active() {
		if q, err := s.Factory(cfg).Quota(ctx); err == nil && q >= 0 {
			out["quota_remaining"] = q
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}
