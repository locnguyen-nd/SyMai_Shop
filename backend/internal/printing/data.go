package printing

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/symaishop/symaishop/internal/payment/vietqr"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// DB là phần chung của *pgxpool.Pool và pgx.Tx (để hook tự in chạy trong cùng transaction của đơn).
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Giá trị mặc định khi settings chưa khai báo (thông tin thương hiệu in trên hóa đơn).
const (
	DefaultShopName    = "Sỹ Mai Shop"
	DefaultShopPhone   = "0965789728"
	DefaultShopAddress = "Thị Tứ Thọ Thành - Yên Thành - Nghệ An"
	DefaultShopWebsite = "https://symaishop.com"
)

// LoadShop đọc thông tin cửa hàng từ settings (giá trị chuỗi JSON).
func LoadShop(ctx context.Context, q DB) (Shop, error) {
	rows, err := q.Query(ctx, `SELECT key, COALESCE(value #>> '{}', '') FROM settings
		WHERE key IN ('shop_name','shop_address','shop_phone','shop_zalo_url','shop_messenger_url','shop_website_url','receipt_logo')`)
	if err != nil {
		return Shop{}, err
	}
	defer rows.Close()
	var s Shop
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return Shop{}, err
		}
		switch k {
		case "shop_name":
			s.Name = v
		case "shop_address":
			s.Address = v
		case "shop_phone":
			s.Phone = v
		case "shop_zalo_url":
			s.ZaloURL = v
		case "shop_messenger_url":
			s.MessengerURL = v
		case "shop_website_url":
			s.Website = v
		case "receipt_logo":
			s.Logo = v
		}
	}
	if s.Name == "" {
		s.Name = DefaultShopName
	}
	if s.Phone == "" {
		s.Phone = DefaultShopPhone
	}
	if s.Address == "" {
		s.Address = DefaultShopAddress
	}
	if s.Website == "" {
		s.Website = DefaultShopWebsite
	}
	return s, rows.Err()
}

// LoadReceipt nạp đơn + dòng hàng + thanh toán + điểm/hạng khách. Không có đơn -> 404.
func LoadReceipt(ctx context.Context, q DB, orderID int64) (ReceiptData, error) {
	var d ReceiptData
	var custID *int64
	var name, phone, addr, note, cashier, tier *string
	var bal *int
	err := q.QueryRow(ctx, `
		SELECT o.code, o.created_at, u.full_name, o.customer_id, o.customer_name, o.customer_phone, o.shipping_address, o.note,
		       o.subtotal, o.discount_amount, o.shipping_fee, o.total, o.paid_amount,
		       o.points_redeemed, o.points_earned, c.points_balance, t.name
		  FROM orders o
		  LEFT JOIN users u ON u.id = o.created_by
		  LEFT JOIN customers c ON c.id = o.customer_id
		  LEFT JOIN member_tiers t ON t.id = c.tier_id
		 WHERE o.id = $1`, orderID).
		Scan(&d.Code, &d.CreatedAt, &cashier, &custID, &name, &phone, &addr, &note,
			&d.Subtotal, &d.Discount, &d.ShippingFee, &d.Total, &d.Paid,
			&d.PointsRedeemed, &d.PointsEarned, &bal, &tier)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, httpx.NotFound(fmt.Sprintf("order %d not found", orderID))
	}
	if err != nil {
		return d, err
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	d.Cashier, d.CustomerName, d.CustomerPhone, d.ShippingAddr, d.Note, d.TierName = str(cashier), str(name), str(phone), str(addr), str(note), str(tier)
	d.HasCustomer = custID != nil
	if bal != nil {
		d.PointsBalance = *bal
	}

	rows, err := q.Query(ctx, `SELECT product_name, unit_name, qty, unit_price, discount_amount, line_total, is_gift
		FROM order_items WHERE order_id = $1 ORDER BY id`, orderID)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var l ReceiptLine
		if err := rows.Scan(&l.Name, &l.UnitName, &l.Qty, &l.UnitPrice, &l.Discount, &l.LineTotal, &l.IsGift); err != nil {
			rows.Close()
			return d, err
		}
		d.Lines = append(d.Lines, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return d, err
	}

	// Hóa đơn điện tử hiện hành (đã xuất): lỗi/không có thì bỏ qua, không chặn in.
	var iser, ino, iurl *string
	if err := q.QueryRow(ctx, `SELECT series, invoice_no, lookup_url FROM einvoices
		WHERE order_id=$1 AND kind::text IN ('ISSUE','REPLACE') AND status::text='ISSUED' ORDER BY id DESC LIMIT 1`, orderID).Scan(&iser, &ino, &iurl); err == nil {
		d.InvoiceSeries, d.InvoiceNo, d.InvoiceURL = str(iser), str(ino), str(iurl)
	}

	prows, err := q.Query(ctx, `SELECT method::text, amount, cash_received, change_amount
		FROM payments WHERE order_id = $1 AND amount > 0 ORDER BY id`, orderID)
	if err != nil {
		return d, err
	}
	defer prows.Close()
	for prows.Next() {
		var p ReceiptPayment
		if err := prows.Scan(&p.Method, &p.Amount, &p.CashReceived, &p.Change); err != nil {
			return d, err
		}
		d.Payments = append(d.Payments, p)
	}
	if err := prows.Err(); err != nil {
		return d, err
	}
	prows.Close()
	d.loadPayQR(ctx, q)
	return d, nil
}

// loadPayQR dựng VietQR động cho phần còn phải trả (nội dung CK = mã đơn, đúng cú pháp đối soát). Thiếu cấu hình ngân hàng thì bỏ qua.
func (d *ReceiptData) loadPayQR(ctx context.Context, q DB) {
	owe := d.Total - d.Paid
	if owe < vietqr.MinAmount {
		return
	}
	rows, err := q.Query(ctx, `SELECT key, COALESCE(value #>> '{}', '') FROM settings WHERE key IN ($1,$2,$3)`, vietqr.KeyBIN, vietqr.KeyAccountNo, vietqr.KeyAccountName)
	if err != nil {
		return
	}
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			m[k] = v
		}
	}
	rows.Close()
	bin, no := m[vietqr.KeyBIN], m[vietqr.KeyAccountNo]
	if bin == "" || no == "" {
		return
	}
	payload, err := vietqr.Build(vietqr.Params{BankBIN: bin, AccountNo: no, Amount: owe, Purpose: d.Code})
	if err != nil {
		return
	}
	d.PayQR, d.PayAmount = payload, owe
	d.PayAccount = strings.TrimSpace("STK " + no + " " + m[vietqr.KeyAccountName])
}

// RenderOrderDoc nạp dữ liệu và vẽ chứng từ của đơn (RECEIPT hoặc PACKING_SLIP).
func RenderOrderDoc(ctx context.Context, q DB, doc string, orderID int64, paperMM int) (*image.Gray, error) {
	if DotsFor(paperMM) == 0 {
		return nil, httpx.Validation(httpx.FieldError{Field: "paper", Message: "must be 58 or 80"})
	}
	d, err := LoadReceipt(ctx, q, orderID)
	if err != nil {
		return nil, err
	}
	shop, err := LoadShop(ctx, q)
	if err != nil {
		return nil, err
	}
	switch doc {
	case "RECEIPT":
		return RenderReceipt(d, shop, paperMM)
	case "PACKING_SLIP":
		return RenderPackingSlip(d, shop, paperMM)
	}
	return nil, httpx.Validation(httpx.FieldError{Field: "doc_type", Message: "chưa hỗ trợ in loại chứng từ này"})
}
