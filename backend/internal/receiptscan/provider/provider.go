// Package provider: đọc ảnh phiếu NCC bằng model AI, đổi provider không ảnh hưởng nghiệp vụ (B-23, AC1/AC3).
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

// ErrInvalidJSON: provider trả JSON hỏng/thiếu trường kể cả sau lần sửa lỗi (không retry nữa).
var ErrInvalidJSON = errors.New("invalid ocr json")

// Image là 1 ảnh phiếu đã tải về.
type Image struct {
	Data []byte
	MIME string
}

// Line là 1 dòng hàng đọc được từ phiếu. Tiền VND nguyên.
type Line struct {
	Name       string   `json:"name"`
	Barcode    string   `json:"barcode,omitempty"`
	Qty        float64  `json:"qty"`
	Unit       string   `json:"unit,omitempty"`
	UnitCost   int64    `json:"unit_cost"`
	LineTotal  int64    `json:"line_total,omitempty"` // thành tiền trên phiếu (nếu có) — dùng đối chiếu qty × unit_cost
	BatchCode  string   `json:"batch_code,omitempty"`
	ExpiryDate string   `json:"expiry_date,omitempty"` // YYYY-MM-DD
	Warnings   []string `json:"-"`
}

// ParsedReceipt là kết quả đọc phiếu.
type ParsedReceipt struct {
	Supplier string `json:"supplier,omitempty"`
	Lines    []Line `json:"lines"`
}

// Usage là số token (nếu provider trả).
type Usage struct{ In, Out int }

// Extractor đọc ảnh → ParsedReceipt.
type Extractor interface {
	Extract(ctx context.Context, images []Image) (ParsedReceipt, Usage, error)
	Name() string
	Model() string
}

// Caller là tầng gọi HTTP của từng provider: gửi prompt + ảnh, trả văn bản JSON thô.
type Caller interface {
	Call(ctx context.Context, prompt string, images []Image) (text string, u Usage, err error)
	Name() string
	Model() string
}

// Prompt chỉ chứa yêu cầu đọc phiếu — không kèm dữ liệu khách hay giá bán của shop (AC3).
const Prompt = `Đọc ảnh phiếu/hóa đơn nhà cung cấp và trả về DUY NHẤT một JSON, không kèm chữ nào khác, theo dạng:
{"supplier":"tên nhà cung cấp hoặc rỗng","lines":[{"name":"tên hàng","barcode":"mã vạch nếu có","qty":số lượng,"unit":"đơn vị tính","unit_cost":đơn giá nhập (số nguyên đồng VND),"line_total":thành tiền của dòng (số nguyên đồng VND),"batch_code":"số lô nếu có","expiry_date":"YYYY-MM-DD nếu có"}]}
Quy tắc: tiền là số nguyên VND (bỏ dấu chấm/phẩy ngăn cách); không bịa dòng; trường không thấy trên phiếu để rỗng hoặc 0.
Đọc đúng cột: qty = cột SỐ LƯỢNG, unit_cost = cột ĐƠN GIÁ, line_total = cột THÀNH TIỀN; đừng lẫn các cột. Số lượng in dạng "2,000" hoặc "2.000" (3 số 0 sau dấu) nghĩa là 2 chứ không phải 2000; số lượng thường là số nhỏ. Nên có qty × unit_cost ≈ line_total, nếu lệch hãy đọc lại các cột.`

const repairPrompt = Prompt + "\nLần trước bạn trả JSON không hợp lệ. Chỉ trả đúng JSON theo dạng trên, không markdown, không giải thích."

// Wrap biến Caller thành Extractor: ép JSON theo schema, hỏng/thiếu trường → thử lại đúng 1 lần với prompt sửa lỗi.
func Wrap(c Caller) Extractor { return &wrapped{c: c} }

type wrapped struct{ c Caller }

func (w *wrapped) Name() string  { return w.c.Name() }
func (w *wrapped) Model() string { return w.c.Model() }

func (w *wrapped) Extract(ctx context.Context, images []Image) (ParsedReceipt, Usage, error) {
	var total Usage
	var lastErr error
	for _, p := range []string{Prompt, repairPrompt} {
		text, u, err := w.c.Call(ctx, p, images)
		total.In += u.In
		total.Out += u.Out
		if err != nil {
			return ParsedReceipt{}, total, err // lỗi mạng/HTTP: để worker retry theo lịch
		}
		pr, err := Parse(text)
		if err == nil {
			return pr, total, nil
		}
		lastErr = err

	}
	return ParsedReceipt{}, total, fmt.Errorf("%w: %v", ErrInvalidJSON, lastErr)
}

// Parse bóc JSON (chấp nhận bọc ```), kiểm tra schema, chuẩn hóa dòng.
func Parse(text string) (ParsedReceipt, error) {
	s := strings.TrimSpace(text)
	if i := strings.Index(s, "{"); i >= 0 {
		if j := strings.LastIndex(s, "}"); j > i {
			s = s[i : j+1]
		}
	}
	var raw struct {
		Supplier string `json:"supplier"`
		Lines    []struct {
			Name       string          `json:"name"`
			Barcode    json.RawMessage `json:"barcode"`
			Qty        json.RawMessage `json:"qty"`
			Unit       string          `json:"unit"`
			UnitCost   json.RawMessage `json:"unit_cost"`
			LineTotal  json.RawMessage `json:"line_total"`
			BatchCode  string          `json:"batch_code"`
			ExpiryDate string          `json:"expiry_date"`
		} `json:"lines"`
	}
	dec := json.NewDecoder(strings.NewReader(s))
	if err := dec.Decode(&raw); err != nil {
		return ParsedReceipt{}, err
	}
	if raw.Lines == nil {
		return ParsedReceipt{}, errors.New("missing lines")
	}
	out := ParsedReceipt{Supplier: strings.TrimSpace(raw.Supplier)}
	for i, l := range raw.Lines {
		name := strings.TrimSpace(l.Name)
		if name == "" {
			return ParsedReceipt{}, fmt.Errorf("lines[%d].name empty", i)
		}
		qty, ok := num(l.Qty)
		if !ok || qty <= 0 {
			return ParsedReceipt{}, fmt.Errorf("lines[%d].qty invalid", i)
		}
		cost, ok := num(l.UnitCost)
		if !ok || cost < 0 {
			return ParsedReceipt{}, fmt.Errorf("lines[%d].unit_cost invalid", i)
		}
		total, ok := num(l.LineTotal)
		if !ok || total < 0 {
			total = 0 // thành tiền chỉ để đối chiếu: đọc hỏng thì bỏ qua, không làm hỏng cả phiếu
		}
		exp := strings.TrimSpace(l.ExpiryDate)
		if exp != "" {
			if _, err := time.Parse("2006-01-02", exp); err != nil {
				exp = "" // HSD đọc sai định dạng: bỏ, người dùng nhập tay
			}
		}
		bc := ""
		if len(l.Barcode) > 0 && string(l.Barcode) != "null" {
			bc = strings.Trim(strings.TrimSpace(string(l.Barcode)), `"`)
		}
		line := Line{
			Name: name, Barcode: bc, Qty: qty, Unit: strings.TrimSpace(l.Unit),
			UnitCost: int64(cost + 0.5), LineTotal: int64(total + 0.5), BatchCode: strings.TrimSpace(l.BatchCode), ExpiryDate: exp,
		}
		Reconcile(&line)
		out.Lines = append(out.Lines, line)
	}
	return out, nil
}

// Mã cảnh báo số liệu bất thường (lưu vào receipt_scan_lines.warnings).
const (
	WarnQtyScaled     = "QTY_SCALED"     // đã tự chia 1000: model đọc "2,000" thành 2000
	WarnQtySuspect    = "QTY_SUSPECT"    // số lượng nguyên, chia hết 1000, không có thành tiền để đối chiếu
	WarnTotalMismatch = "TOTAL_MISMATCH" // qty × đơn giá lệch thành tiền trên phiếu
)

// Reconcile đối chiếu qty × unit_cost với thành tiền: sửa lỗi nhân 1000 do dấu phân cách thập phân,
// ngoài ra chỉ gắn cảnh báo (không tự đổi số liệu khác).
func Reconcile(l *Line) {
	near := func(a, b float64) bool { return math.Abs(a-b) <= math.Max(1, 0.02*math.Abs(b)) }
	cost := float64(l.UnitCost)
	if l.LineTotal > 0 && l.UnitCost > 0 {
		total := float64(l.LineTotal)
		switch {
		case near(l.Qty*cost, total):
		case l.Qty >= 1000 && near(l.Qty/1000*cost, total):
			l.Qty /= 1000
			l.Warnings = append(l.Warnings, WarnQtyScaled)
		default:
			l.Warnings = append(l.Warnings, WarnTotalMismatch)
		}
		return
	}
	if l.Qty >= 1000 && math.Mod(l.Qty, 1000) == 0 {
		l.Warnings = append(l.Warnings, WarnQtySuspect)
	}
}

// num nhận số hoặc chuỗi số ("1.200.000" không hợp lệ: spec yêu cầu số nguyên không phân cách).
func num(r json.RawMessage) (float64, bool) {
	if len(r) == 0 {
		return 0, true
	}
	var f float64
	if json.Unmarshal(r, &f) == nil {
		return f, true
	}
	var s string
	if json.Unmarshal(r, &s) == nil {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, true
		}
		if json.Unmarshal([]byte(s), &f) == nil {
			return f, true
		}
	}
	return 0, false
}

// Config là cấu hình chọn provider (đọc từ settings).
type Config struct {
	Provider string
	Model    string
	BaseURL  string
	APIKey   string
	Client   *http.Client
}

// DefaultModel theo provider (AC2).
func DefaultModel(p string) string {
	switch p {
	case "anthropic":
		return "claude-haiku-5-5"
	default:
		return "gemini-3.1-flash-lite"
	}
}

// New dựng Extractor theo cấu hình.
func New(c Config) (Extractor, error) {
	if c.APIKey == "" {
		return nil, errors.New("ocr_api_key chưa cấu hình")
	}
	if c.Provider == "" {
		c.Provider = "gemini"
	}
	if c.Model == "" {
		c.Model = DefaultModel(c.Provider)
	}
	if c.Client == nil {
		c.Client = &http.Client{Timeout: 60 * time.Second}
	}
	switch c.Provider {
	case "gemini":
		return Wrap(&gemini{c}), nil
	case "anthropic":
		return Wrap(&anthropic{c}), nil
	case "openai_compat":
		if c.BaseURL == "" {
			return nil, errors.New("ocr_base_url bắt buộc với openai_compat")
		}
		return Wrap(&openAI{c}), nil
	}
	return nil, fmt.Errorf("ocr_provider không hợp lệ: %s", c.Provider)
}

// doJSON gửi POST JSON, trả body; lỗi HTTP không kèm body (tránh lộ khóa/ảnh trong log).
func doJSON(ctx context.Context, cl *http.Client, url string, headers map[string]string, body any) ([]byte, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, errors.New("ocr request failed") // err có thể chứa URL kèm khóa
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("ocr http %d", resp.StatusCode)
	}
	return data, nil
}
