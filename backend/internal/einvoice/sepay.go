package einvoice

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Base URL SePay eInvoice.
const (
	SePayProd    = "https://einvoice-api.sepay.vn"
	SePaySandbox = "https://einvoice-api-sandbox.sepay.vn"
)

// ConsumerName là tên người mua khi khách không lấy thông tin (NĐ 254/2026).
const ConsumerName = "Bán cho người tiêu dùng"

// SePay là driver SePay eInvoice (B-34). Token lấy bằng Basic client_id:client_secret, cache theo expires_in.
type SePay struct {
	BaseURL      string
	ClientID     string
	ClientSecret string
	AccountID    string // provider_account_id
	TemplateCode string // "2" = hóa đơn bán hàng
	Series       string // ví dụ C26TMM; hai số năm tự đổi theo năm hiện tại
	HTTP         *http.Client
	Now          func() time.Time

	mu    sync.Mutex
	token string
	exp   time.Time
}

func (p *SePay) Name() string { return "sepay" }

func (p *SePay) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *SePay) client() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

var vn = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// seriesNow thay hai chữ số năm của ký hiệu (C26xxx) bằng năm hiện tại giờ VN.
func (p *SePay) seriesNow() string {
	s := strings.TrimSpace(p.Series)
	yy := fmt.Sprintf("%02d", p.now().In(vn).Year()%100)
	if len(s) >= 3 && (s[0] == 'C' || s[0] == 'K') && s[1] >= '0' && s[1] <= '9' && s[2] >= '0' && s[2] <= '9' {
		return s[:1] + yy + s[3:]
	}
	return s
}

type apiEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (p *SePay) auth(ctx context.Context, force bool) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !force && p.token != "" && p.now().Before(p.exp) {
		return p.token, nil
	}
	if p.ClientID == "" || p.ClientSecret == "" {
		return "", &ProviderError{Code: CodeAuth, Message: "chưa cấu hình client_id/client_secret SePay", Permanent: true}
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/v1/token", nil)
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(p.ClientID+":"+p.ClientSecret)))
	resp, err := p.client().Do(req)
	if err != nil {
		return "", &ProviderError{Code: CodeNetwork, Message: err.Error()}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusBadRequest {
		return "", &ProviderError{Code: CodeAuth, Message: "SePay từ chối client_id/client_secret", Permanent: true}
	}
	if resp.StatusCode >= 300 {
		return "", &ProviderError{Code: CodeNetwork, Message: fmt.Sprintf("token HTTP %d", resp.StatusCode)}
	}
	var env struct {
		Data struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int    `json:"expires_in"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &env); err != nil || env.Data.AccessToken == "" {
		return "", &ProviderError{Code: CodeNetwork, Message: "phản hồi token không hợp lệ"}
	}
	p.token = env.Data.AccessToken
	ttl := time.Duration(env.Data.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}
	p.exp = p.now().Add(ttl - time.Minute)
	return p.token, nil
}

// do gọi API có Bearer; 401 thì làm mới token một lần.
func (p *SePay) do(ctx context.Context, method, path string, body any) (int, apiEnvelope, error) {
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	for attempt := 0; attempt < 2; attempt++ {
		tok, err := p.auth(ctx, attempt == 1)
		if err != nil {
			return 0, apiEnvelope{}, err
		}
		var rd io.Reader
		if payload != nil {
			rd = bytes.NewReader(payload)
		}
		req, _ := http.NewRequestWithContext(ctx, method, p.BaseURL+path, rd)
		req.Header.Set("Authorization", "Bearer "+tok)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := p.client().Do(req)
		if err != nil {
			return 0, apiEnvelope{}, &ProviderError{Code: CodeNetwork, Message: err.Error()}
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			continue
		}
		var env apiEnvelope
		_ = json.Unmarshal(b, &env)
		return resp.StatusCode, env, nil
	}
	return 0, apiEnvelope{}, &ProviderError{Code: CodeAuth, Message: "token bị từ chối", Permanent: true}
}

func (e apiEnvelope) errCode() (string, string) {
	if e.Error != nil {
		return e.Error.Code, e.Error.Message
	}
	return e.Code, e.Message
}

// classify đổi phản hồi lỗi HTTP thành ProviderError / ErrDuplicate.
func classify(status int, env apiEnvelope) error {
	code, msg := env.errCode()
	if msg == "" {
		msg = fmt.Sprintf("HTTP %d", status)
	}
	switch {
	case status == http.StatusConflict || code == "EINVOICE_DOCUMENT_EXISTED":
		return ErrDuplicate
	case strings.Contains(code, "QUOTA_HAS_BEEN_USERD_UP") || strings.Contains(code, "QUOTA"):
		return &ProviderError{Code: CodeQuota, Message: msg, Permanent: true}
	case strings.HasPrefix(code, "REGISTRATION_") || code == "INVOICE_DATE_BEFORE_TAX_APPROVAL":
		return &ProviderError{Code: CodeNotRegistered, Message: code + ": " + msg, Permanent: true}
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &ProviderError{Code: CodeAuth, Message: msg, Permanent: true}
	case status >= 400 && status < 500:
		if code == "" {
			code = CodeInvalid
		}
		return &ProviderError{Code: code, Message: msg, Permanent: true}
	default:
		return &ProviderError{Code: CodeNetwork, Message: msg}
	}
}

func buyerJSON(b Buyer) map[string]any {
	if b.Empty() {
		return map[string]any{"type": "personal", "name": ConsumerName}
	}
	m := map[string]any{"type": "personal", "name": b.Name}
	if b.TaxCode != "" {
		m["type"] = "company"
		m["tax_code"] = b.TaxCode
		m["legal_name"] = b.Name
	}
	if b.Name == "" {
		m["name"] = ConsumerName
	}
	if b.Address != "" {
		m["address"] = b.Address
	}
	if b.Email != "" {
		m["email"] = b.Email
	}
	if b.Phone != "" {
		m["phone"] = b.Phone
	}
	return m
}

func itemsJSON(lines []Line) []map[string]any {
	out := make([]map[string]any, 0, len(lines))
	for i, l := range lines {
		it := map[string]any{
			"line_number": i + 1, "line_type": 1,
			"item_code": l.Code, "item_name": l.Name, "unit": l.Unit,
			"quantity": l.Qty, "unit_price": l.UnitPrice,
		}
		if l.Promo {
			it["line_type"] = 2
			it["unit_price"] = 0
		}
		if l.Discount > 0 {
			it["discount_amount"] = l.Discount
		}
		out = append(out, it)
	}
	return out
}

func (p *SePay) body(r SubmitReq) map[string]any {
	m := map[string]any{
		"provider_account_id": p.AccountID,
		"is_draft":            false,
		"buyer":               buyerJSON(r.Buyer),
		"items":               itemsJSON(r.Lines),
		"reference_code":      r.Reference,
		"total_amount":        r.Total,
		"issued_date":         p.now().In(vn).Format("2006-01-02 15:04:05"),
	}
	if r.PaymentMethod != "" {
		m["payment_method"] = r.PaymentMethod
	}
	if r.Notes != "" {
		m["notes"] = r.Notes
	}
	return m
}

// Submit gửi yêu cầu tạo/phát hành (is_draft=false), thay thế hoặc điều chỉnh.
func (p *SePay) Submit(ctx context.Context, r SubmitReq) (Handle, error) {
	var path, stage string
	b := p.body(r)
	switch r.Kind {
	case KindIssue:
		path, stage = "/v1/invoices/create", "create"
		b["template_code"] = p.TemplateCode
		b["invoice_series"] = p.seriesNow()
		b["currency"] = "VND"
	case KindReplace:
		path, stage = "/v1/invoices/replace", "replace"
		b["original_invoice_reference_code"] = r.OriginalRef
		b["currency"] = "VND"
	case KindAdjust:
		path, stage = "/v1/invoices/adjust", "adjust"
		b["original_invoice_reference_code"] = r.OriginalRef
		at := r.AdjustType
		if at == "" {
			at = "decrease"
		}
		b["adjustment_type"] = at
	default:
		return Handle{}, &ProviderError{Code: CodeUnsupported, Message: "SePay không hỗ trợ " + r.Kind, Permanent: true}
	}
	status, env, err := p.do(ctx, http.MethodPost, path, b)
	if err != nil {
		return Handle{}, err
	}
	if status >= 300 {
		return Handle{}, classify(status, env)
	}
	var d struct {
		TrackingCode string `json:"tracking_code"`
	}
	if json.Unmarshal(env.Data, &d) != nil || d.TrackingCode == "" {
		return Handle{}, &ProviderError{Code: CodeNetwork, Message: "thiếu tracking_code trong phản hồi"}
	}
	return Handle{Stage: stage, Tracking: d.TrackingCode}, nil
}

type checkData struct {
	Reference string `json:"reference_code"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	Invoice   *struct {
		Reference string `json:"reference_code"`
		Number    any    `json:"invoice_number"`
		Series    string `json:"invoice_series"`
		PDF       string `json:"pdf_url"`
		XML       string `json:"xml_url"`
		Status    string `json:"status"`
	} `json:"invoice"`
}

func numStr(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatInt(int64(t), 10)
	}
	return ""
}

// Check hỏi kết quả; tạo xong mà còn là bản nháp thì tự gọi phát hành rồi chuyển handle sang bước issue.
func (p *SePay) Check(ctx context.Context, h *Handle, r SubmitReq) (Result, error) {
	status, env, err := p.do(ctx, http.MethodGet, "/v1/invoices/"+h.Stage+"/check/"+h.Tracking, nil)
	if err != nil {
		return Result{}, err
	}
	if status == http.StatusNotFound {
		return Result{Done: true, Failed: true, Code: CodeInvalid, Message: "SePay không thấy yêu cầu (tracking_code)"}, nil
	}
	if status >= 300 {
		e := classify(status, env)
		var pe *ProviderError
		if errors.As(e, &pe) && pe.Permanent {
			return Result{Done: true, Failed: true, Code: pe.Code, Message: pe.Message}, nil
		}
		return Result{}, e
	}
	var d checkData
	if err := json.Unmarshal(env.Data, &d); err != nil {
		return Result{}, &ProviderError{Code: CodeNetwork, Message: "phản hồi check không hợp lệ"}
	}
	switch strings.ToLower(d.Status) {
	case "pending", "processing", "":
		return Result{}, nil
	case "failed":
		return Result{Done: true, Failed: true, Code: "PROVIDER_FAILED", Message: d.Message}, nil
	}
	res := Result{Done: true}
	if d.Invoice != nil {
		res.InvoiceNo = numStr(d.Invoice.Number)
		res.Series = d.Invoice.Series
		res.PDFURL, res.XMLURL, res.LookupURL = d.Invoice.PDF, d.Invoice.XML, d.Invoice.PDF
		if res.InvoiceNo == "" && strings.EqualFold(d.Invoice.Status, "draft") && h.Stage == "create" {
			// còn là bản nháp -> phát hành
			st, e2, err := p.do(ctx, http.MethodPost, "/v1/invoices/issue", map[string]any{"reference_code": r.Reference})
			if err != nil {
				return Result{}, err
			}
			if st >= 300 {
				if ce := classify(st, e2); !errors.Is(ce, ErrDuplicate) {
					return Result{}, ce
				}
			}
			var t struct {
				TrackingCode string `json:"tracking_code"`
			}
			_ = json.Unmarshal(e2.Data, &t)
			if t.TrackingCode != "" {
				h.Stage, h.Tracking = "issue", t.TrackingCode
			}
			return Result{}, nil
		}
	}
	if res.InvoiceNo == "" {
		// Thành công nhưng chưa có số: hỏi tiếp lần sau
		return Result{}, nil
	}
	return res, nil
}

// Lookup tra chi tiết theo reference_code.
func (p *SePay) Lookup(ctx context.Context, ref string) (Result, error) {
	status, env, err := p.do(ctx, http.MethodGet, "/v1/invoices/"+ref, nil)
	if err != nil {
		return Result{}, err
	}
	if status == http.StatusNotFound {
		return Result{}, nil
	}
	if status >= 300 {
		return Result{}, classify(status, env)
	}
	var d struct {
		Number any    `json:"invoice_number"`
		Series string `json:"invoice_series"`
		PDF    string `json:"pdf_url"`
		XML    string `json:"xml_url"`
		Inv    *struct {
			Number any    `json:"invoice_number"`
			Series string `json:"invoice_series"`
			PDF    string `json:"pdf_url"`
			XML    string `json:"xml_url"`
		} `json:"invoice"`
	}
	if err := json.Unmarshal(env.Data, &d); err != nil {
		return Result{}, nil
	}
	no, series, pdf, xml := numStr(d.Number), d.Series, d.PDF, d.XML
	if d.Inv != nil {
		no, series, pdf, xml = numStr(d.Inv.Number), d.Inv.Series, d.Inv.PDF, d.Inv.XML
	}
	if no == "" {
		return Result{}, nil
	}
	return Result{Done: true, InvoiceNo: no, Series: series, PDFURL: pdf, XMLURL: xml, LookupURL: pdf}, nil
}

// Quota đọc hạn mức còn lại.
func (p *SePay) Quota(ctx context.Context) (int64, error) {
	status, env, err := p.do(ctx, http.MethodGet, "/v1/usage", nil)
	if err != nil {
		return -1, err
	}
	if status >= 300 {
		return -1, classify(status, env)
	}
	var d struct {
		Remaining any `json:"quota_remaining"`
	}
	_ = json.Unmarshal(env.Data, &d)
	n, err := strconv.ParseInt(numStr(d.Remaining), 10, 64)
	if err != nil {
		return -1, nil
	}
	return n, nil
}
