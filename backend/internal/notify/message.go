package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/outbox"
)

// MaxTextRunes là giới hạn độ dài tin (integrations.md mục 1).
const MaxTextRunes = 2000

// Message là nội dung đã soạn cho một event.
type Message struct {
	Title string // tiêu đề ngắn (Web Push)
	Text  string // nội dung đầy đủ (Zalo Bot)
	URL   string // đường dẫn mở khi bấm thông báo
	Paid  bool   // tin đơn mới của đơn web mà tiền đã về (đã gộp thông báo thanh toán)
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// FormatVND định dạng 1.040.000.
func FormatVND(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// FormatPhone nhóm 0912 345 678 (10 số), giữ nguyên nếu dạng khác.
func FormatPhone(p string) string {
	if len(p) == 10 {
		return p[:4] + " " + p[4:7] + " " + p[7:]
	}
	return p
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

var methodLabel = map[string]string{"COD": "COD (thu khi giao)", "BANK_TRANSFER": "Chuyển khoản", "CASH": "Tiền mặt"}

// Compose soạn tin cho event. Đọc DB để lấy chi tiết đơn (payload không chứa PII).
func Compose(ctx context.Context, q querier, posBaseURL string, ev outbox.Event) Message {
	var p map[string]any
	_ = json.Unmarshal(ev.Payload, &p)
	switch ev.Type {
	case "order.created":
		return composeOrderCreated(ctx, q, posBaseURL, p)
	case "payment.received":
		code := str(p["order_code"])
		amount := num(p["amount"])
		txt := fmt.Sprintf("💰 ĐÃ NHẬN CK %sđ – đơn %s", FormatVND(amount), code)
		if t := num(p["total"]); t > 0 {
			txt += fmt.Sprintf(" (đã trả %s/%sđ)", FormatVND(num(p["paid_amount"])), FormatVND(t))
		}
		txt += "\nXem: " + orderURL(posBaseURL, code)
		return Message{Title: "Đã nhận CK " + FormatVND(amount) + "đ", Text: truncateRunes(txt, MaxTextRunes), URL: "/orders/" + code}
	case "ocr.quota":
		txt := fmt.Sprintf("📷 Đọc phiếu NCC bằng AI đã dùng %s/%s ảnh hôm nay", numStr(p["used"]), numStr(p["limit"]))
		return Message{Title: "Hạn mức đọc phiếu", Text: txt, URL: "/inventory/receipts"}
	case "einvoice.failed":
		txt := fmt.Sprintf("⚠️ Hóa đơn điện tử %s chưa phát hành được (%s). Mở Admin > Hóa đơn điện tử để xử lý.", str(p["code"]), str(p["error"]))
		return Message{Title: "Hóa đơn điện tử lỗi", Text: txt, URL: "/einvoices"}
	case "einvoice.quota_low":
		txt := fmt.Sprintf("⚠️ Gói hóa đơn điện tử chỉ còn %s hóa đơn. Hãy mua thêm gói để không bị gián đoạn.", numStr(p["remaining"]))
		return Message{Title: "Sắp hết gói hóa đơn", Text: txt, URL: "/einvoices"}
	case "shift.closed":
		txt := fmt.Sprintf("🔒 Đã chốt ca #%s – tiền mặt %sđ, chênh lệch %sđ", numStr(p["shift_id"]), FormatVND(num(p["closing_cash"])), FormatVND(num(p["variance"])))
		return Message{Title: "Chốt ca", Text: txt, URL: "/shifts"}
	}
	txt := "🔔 " + ev.Type
	if c := str(p["code"]); c != "" {
		txt += " " + c
	}
	return Message{Title: ev.Type, Text: truncateRunes(txt, MaxTextRunes), URL: "/"}
}

func orderURL(base, code string) string {
	return strings.TrimRight(base, "/") + "/orders/" + code
}

func composeOrderCreated(ctx context.Context, q querier, base string, p map[string]any) Message {
	code := str(p["code"])
	id := int64(num(p["order_id"]))
	var (
		channel, payStatus, fulfillment string
		name, phone, addr               *string
		total                           int64
	)
	err := q.QueryRow(ctx, `SELECT code, channel::text, payment_status::text, fulfillment::text, customer_name, customer_phone, shipping_address, total
		FROM orders WHERE id=$1`, id).Scan(&code, &channel, &payStatus, &fulfillment, &name, &phone, &addr, &total)
	if err != nil { // không đọc được đơn: tin tối thiểu từ payload
		total = int64(num(p["total"]))
		txt := fmt.Sprintf("🛒 ĐƠN MỚI %s\nTổng: %sđ\nXem: %s", code, FormatVND(total), orderURL(base, code))
		return Message{Title: "Đơn mới " + code, Text: txt, URL: "/orders/" + code}
	}
	chLabel := "POS"
	if channel == "WEB" {
		chLabel = "Web"
	}
	var b strings.Builder
	paidWeb := channel == "WEB" && payStatus == "PAID"
	if paidWeb { // đơn web chuyển khoản mà tiền đã về kịp: gộp thành 1 tin
		fmt.Fprintf(&b, "🛒 ĐƠN MỚI – ĐÃ THANH TOÁN %s (%s)\n", code, chLabel)
	} else {
		fmt.Fprintf(&b, "🛒 ĐƠN MỚI %s (%s)\n", code, chLabel)
	}
	if name != nil || phone != nil {
		n, ph := deref(name), deref(phone)
		switch {
		case n != "" && ph != "":
			fmt.Fprintf(&b, "Khách: %s – %s\n", n, FormatPhone(ph))
		case n != "":
			fmt.Fprintf(&b, "Khách: %s\n", n)
		case ph != "":
			fmt.Fprintf(&b, "Khách: %s\n", FormatPhone(ph))
		}
	}
	switch {
	case deref(addr) != "":
		fmt.Fprintf(&b, "Giao: %s\n", deref(addr))
	case fulfillment == "PICKUP":
		b.WriteString("Nhận tại shop\n")
	}
	rows, err := q.Query(ctx, `SELECT product_name, unit_name, qty, line_total FROM order_items WHERE order_id=$1 ORDER BY id`, id)
	if err == nil {
		type line struct {
			name, unit string
			qty        int
			total      int64
		}
		var lines []line
		for rows.Next() {
			var l line
			if rows.Scan(&l.name, &l.unit, &l.qty, &l.total) == nil {
				lines = append(lines, l)
			}
		}
		rows.Close()
		const maxLines = 12
		for i, l := range lines {
			if i == maxLines {
				fmt.Fprintf(&b, "… và %d dòng nữa\n", len(lines)-maxLines)
				break
			}
			fmt.Fprintf(&b, "- %s (%s) x%d = %s\n", l.name, l.unit, l.qty, FormatVND(l.total))
		}
	}
	pm := str(p["payment_method"])
	status := "CHƯA nhận"
	if payStatus == "PAID" {
		status = "ĐÃ nhận"
	}
	if lbl, ok := methodLabel[pm]; ok {
		fmt.Fprintf(&b, "Tổng: %sđ – %s (%s)\n", FormatVND(total), lbl, status)
	} else {
		fmt.Fprintf(&b, "Tổng: %sđ (%s)\n", FormatVND(total), status)
	}
	fmt.Fprintf(&b, "Xem: %s", orderURL(base, code))
	title := "Đơn mới " + code
	if paidWeb {
		title = "Đơn mới – đã thanh toán " + code
	}
	return Message{Title: title, Text: truncateRunes(b.String(), MaxTextRunes), URL: "/orders/" + code, Paid: paidWeb}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) int64 {
	f, _ := v.(float64)
	return int64(f)
}

func numStr(v any) string { return strconv.FormatInt(num(v), 10) }
