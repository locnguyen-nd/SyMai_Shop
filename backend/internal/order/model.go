package order

// ItemInput là 1 dòng của PosOrderInput.
type ItemInput struct {
	UnitID         int64  `json:"unit_id"`
	Qty            int64  `json:"qty"`
	UnitPrice      *int64 `json:"unit_price"`
	DiscountAmount int64  `json:"discount_amount"`
}

// PaymentInput là 1 dòng thanh toán (CASH | BANK_TRANSFER | DEBT).
type PaymentInput struct {
	Method       string `json:"method"`
	Amount       int64  `json:"amount"`
	CashReceived *int64 `json:"cash_received"`
}

// PosOrderInput là body POST /pos/orders (openapi PosOrderInput).
type PosOrderInput struct {
	CustomerID    *int64         `json:"customer_id"`
	Items         []ItemInput    `json:"items"`
	OrderDiscount int64          `json:"order_discount"`
	Payments      []PaymentInput `json:"payments"`
	ApprovalToken string         `json:"approval_token"`
	// ApprovalTokens: nhiều token khi đơn cần nhiều duyệt (mỗi token dùng đúng 1 action).
	ApprovalTokens []string `json:"approval_tokens"`
	VoucherCode    string   `json:"voucher_code"`
	PointsRedeem   int64    `json:"points_redeem"`
	Note           string   `json:"note"`
	// GiftOverrides: bỏ/đổi quà tự chèn (TASK-P-01); mỗi mục cần approval_token action GIFT_REMOVE.
	GiftOverrides []GiftOverride `json:"gift_overrides"`
	// OrderRef: mã đơn đã cấp ở POST /pos/vietqr (BR-08); server dùng làm orders.code.
	OrderRef string `json:"order_ref"`
	// Einvoice: thu ngân chọn xuất hóa đơn điện tử và (tuỳ chọn) thông tin người mua (B-32).
	Einvoice *EinvoiceReq `json:"einvoice"`
}

// EinvoiceReq là yêu cầu xuất hóa đơn điện tử đi kèm đơn; thiếu thông tin người mua = "Bán cho người tiêu dùng".
type EinvoiceReq struct {
	Wanted  bool   `json:"wanted"`
	Name    string `json:"buyer_name"`
	TaxCode string `json:"tax_code"`
	Address string `json:"address"`
	Email   string `json:"email"`
}

// GiftOverride là một thao tác của thu ngân lên quà tự chèn: REMOVE (bỏ quà) hoặc SWAP (đổi sang quà khác cùng giá trị bán lẻ).
type GiftOverride struct {
	PromotionID   int64  `json:"promotion_id"`
	Action        string `json:"action"`
	UnitID        int64  `json:"unit_id"`
	Qty           int64  `json:"qty"` // SWAP: số lượng quà mới (bỏ trống = tự tính theo giá trị)
	ApprovalToken string `json:"approval_token"`
}

// BatchOut là lô đã xuất cho 1 dòng.
type BatchOut struct {
	BatchCode  string  `json:"batch_code"`
	ExpiryDate *string `json:"expiry_date"`
	BaseQty    int64   `json:"base_qty"`
}

// ItemOut là dòng đơn trong response.
type ItemOut struct {
	ID             int64      `json:"id"`
	ProductName    string     `json:"product_name"`
	UnitName       string     `json:"unit_name"`
	Qty            int64      `json:"qty"`
	UnitPrice      int64      `json:"unit_price"`
	DiscountAmount int64      `json:"discount_amount"`
	LineTotal      int64      `json:"line_total"`
	ReturnedQty    int64      `json:"returned_qty"`
	IsGift         bool       `json:"is_gift"`
	PromotionID    *int64     `json:"promotion_id,omitempty"`
	Batches        []BatchOut `json:"batches"`
}

// CustomerOut là snapshot khách trong response.
type CustomerOut struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Phone *string `json:"phone"`
}

// PaymentOut là dòng thanh toán trong response.
type PaymentOut struct {
	Method string `json:"method"`
	Amount int64  `json:"amount"`
}

// Order là response (openapi Order). cogs_amount chỉ để nội bộ nên không trả cho thu ngân.
type Order struct {
	ID              int64        `json:"id"`
	Code            string       `json:"code"`
	Channel         string       `json:"channel"`
	Status          string       `json:"status"`
	PaymentStatus   string       `json:"payment_status"`
	Fulfillment     string       `json:"fulfillment"`
	Customer        *CustomerOut `json:"customer"`
	ShippingAddress *string      `json:"shipping_address"`
	Items           []ItemOut    `json:"items"`
	Subtotal        int64        `json:"subtotal"`
	DiscountAmount  int64        `json:"discount_amount"`
	ShippingFee     int64        `json:"shipping_fee"`
	Total           int64        `json:"total"`
	PaidAmount      int64        `json:"paid_amount"`
	ChangeAmount    int64        `json:"change_amount"`
	VoucherDiscount int64        `json:"voucher_discount"`
	PointsRedeemed  int64        `json:"points_redeemed"`
	PointsDiscount  int64        `json:"points_discount"`
	PointsEarned    int64        `json:"points_earned"`
	Payments        []PaymentOut `json:"payments"`
	CreatedAt       string       `json:"created_at"`
	UpdatedAt       string       `json:"updated_at"`

	cogs int64
	// Einvoice là yêu cầu xuất hóa đơn từ đầu vào POS; chỉ dùng cho hook AfterComplete (không xuất ra JSON).
	Einvoice *EinvoiceReq `json:"-"`
}

// COGS là giá vốn thực tế của đơn (Σ base_qty × unit_cost lô), dùng cho hook/báo cáo nội bộ.
func (o *Order) COGS() int64 { return o.cogs }
