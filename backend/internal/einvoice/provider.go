// Package einvoice: hóa đơn điện tử (B-31/B-34, docs/06-integrations/einvoice.md).
// Phát hành bất đồng bộ qua bảng einvoices + worker; nhà cung cấp đứng sau interface Provider.
package einvoice

import (
	"context"
	"errors"
	"fmt"
)

// Kind của một bản ghi hóa đơn.
const (
	KindIssue   = "ISSUE"
	KindReplace = "REPLACE"
	KindAdjust  = "ADJUST"
	KindCancel  = "CANCEL"
)

// Trạng thái einvoices.status.
const (
	StatusPending     = "PENDING"
	StatusSubmitted   = "SUBMITTED"
	StatusIssued      = "ISSUED"
	StatusFailed      = "FAILED"
	StatusNeedsAction = "NEEDS_ACTION"
	StatusCancelled   = "CANCELLED"
	StatusSkipped     = "SKIPPED"
)

// Buyer là người mua trên hóa đơn; rỗng = "Bán cho người tiêu dùng".
type Buyer struct {
	Name    string `json:"name,omitempty"`
	TaxCode string `json:"tax_code,omitempty"`
	Address string `json:"address,omitempty"`
	Email   string `json:"email,omitempty"`
	Phone   string `json:"phone,omitempty"`
}

// Empty cho biết khách không cung cấp thông tin gì.
func (b Buyer) Empty() bool {
	return b.Name == "" && b.TaxCode == "" && b.Address == "" && b.Email == ""
}

// Line là một dòng hóa đơn; số tiền là đồng (số nguyên).
type Line struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Unit      string `json:"unit"`
	Qty       int64  `json:"qty"`
	UnitPrice int64  `json:"unit_price"`
	Discount  int64  `json:"discount"` // giảm giá của cả dòng (đã gồm phần phân bổ giảm giá cấp đơn)
	Promo     bool   `json:"promo"`    // hàng khuyến mại/quà tặng giá 0
	Amount    int64  `json:"amount"`   // qty*unit_price - discount
}

// SubmitReq là yêu cầu gửi nhà cung cấp.
type SubmitReq struct {
	Kind          string
	Reference     string // idempotency key
	OriginalRef   string // REPLACE/ADJUST: reference_code của hóa đơn gốc
	AdjustType    string // ADJUST: decrease | increase | info
	Buyer         Buyer
	Lines         []Line
	Total         int64
	PaymentMethod string // TM | CK | TM/CK | KHAC
	Notes         string
}

// Handle là trạng thái theo dõi lưu vào einvoices.provider_state giữa các lần Check.
type Handle struct {
	Stage    string `json:"stage"` // create | issue | replace | adjust
	Tracking string `json:"tracking"`
}

// Result của Check.
type Result struct {
	Done      bool // đã có kết quả cuối (thành công hoặc thất bại)
	Failed    bool
	InvoiceNo string
	Series    string
	LookupURL string
	PDFURL    string
	XMLURL    string
	Code      string
	Message   string
}

// Provider là hợp đồng với nhà cung cấp HĐĐT.
type Provider interface {
	Name() string
	// Submit gửi yêu cầu; gọi lại cùng Reference là an toàn (nhà cung cấp trả trùng -> ErrDuplicate).
	Submit(ctx context.Context, req SubmitReq) (Handle, error)
	// Check hỏi kết quả theo handle; có thể đổi handle (ví dụ chuyển sang bước phát hành).
	Check(ctx context.Context, h *Handle, req SubmitReq) (Result, error)
	// Lookup tra theo reference_code (dùng khi mất handle sau ErrDuplicate hoặc mất kết nối).
	Lookup(ctx context.Context, reference string) (Result, error)
	// Quota trả số hóa đơn còn lại; -1 nếu không biết.
	Quota(ctx context.Context) (int64, error)
}

// ProviderError là lỗi có phân loại để worker quyết định retry hay dừng.
type ProviderError struct {
	Code      string
	Message   string
	Permanent bool // true: không retry (hết gói, chưa đăng ký, dữ liệu sai...)
}

func (e *ProviderError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

// ErrDuplicate: reference_code đã tồn tại ở nhà cung cấp (coi như đã gửi, chuyển sang Lookup/Check).
var ErrDuplicate = errors.New("einvoice: duplicate reference")

// Mã lỗi chung.
const (
	CodeQuota         = "QUOTA_EXHAUSTED"
	CodeNotRegistered = "NOT_REGISTERED"
	CodeInvalid       = "INVALID_REQUEST"
	CodeUnsupported   = "UNSUPPORTED"
	CodeAuth          = "AUTH_FAILED"
	CodeNetwork       = "NETWORK"
)
