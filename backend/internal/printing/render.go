// Package printing: render hóa đơn (ESC/POS raster, PNG, PDF, HTML), hàng đợi print_jobs và API in (B-17).
package printing

import (
	"bytes"
	"compress/zlib"
	_ "embed" // nhúng font
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/skip2/go-qrcode"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed fonts/Roboto-Regular.ttf
var fontRegularTTF []byte

//go:embed fonts/Roboto-Bold.ttf
var fontBoldTTF []byte

// Số chấm ngang theo khổ giấy ở 203 dpi.
const (
	dotsK80 = 576
	dotsK58 = 384
)

// DotsFor trả số chấm ngang theo khổ giấy (mm); 0 nếu khổ không hợp lệ.
func DotsFor(paperMM int) int {
	switch paperMM {
	case 80:
		return dotsK80
	case 58:
		return dotsK58
	}
	return 0
}

// vnZone: Việt Nam không có DST nên dùng múi cố định (không phụ thuộc tzdata của image tối giản).
var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// Shop là thông tin cửa hàng lấy từ settings (không hard-code).
type Shop struct {
	Name, Address, Phone, ZaloURL, MessengerURL string
	Website                                     string // dòng chữ website ở chân hóa đơn (không in QR thứ 2)
	Logo                                        string // "off" (mặc định) | "small": logo nhỏ ở đầu hóa đơn (setting receipt_logo)
}

// ReceiptLine là một dòng hàng.
type ReceiptLine struct {
	Name      string
	UnitName  string
	Qty       int
	UnitPrice int64
	Discount  int64
	LineTotal int64
	IsGift    bool // quà tặng (giá 0), in ở mục QUÀ TẶNG
}

// ReceiptPayment là một dòng thanh toán.
type ReceiptPayment struct {
	Method       string
	Amount       int64
	CashReceived *int64
	Change       *int64
}

// ReceiptData là dữ liệu đã nạp để render (thuần, dễ golden-test).
type ReceiptData struct {
	Code           string
	CreatedAt      time.Time
	Cashier        string
	CustomerName   string
	CustomerPhone  string
	ShippingAddr   string
	Note           string
	Lines          []ReceiptLine
	Subtotal       int64
	Discount       int64
	ShippingFee    int64
	Total          int64
	Paid           int64
	Payments       []ReceiptPayment
	PointsRedeemed int
	PointsEarned   int
	PointsBalance  int
	HasCustomer    bool
	TierName       string
	// Hóa đơn điện tử đã xuất (rỗng nếu chưa có): in số HĐ + QR tra cứu.
	InvoiceSeries, InvoiceNo, InvoiceURL string
	// Đơn còn nợ tiền (chuyển khoản chưa trả): VietQR động (payload EMV) cho phần còn lại, nội dung CK = mã đơn.
	PayQR, PayAccount string
	PayAmount         int64
}

var (
	fontsOnce sync.Once
	fontReg   *opentype.Font
	fontBold  *opentype.Font
	fontErr   error
)

func loadFonts() error {
	fontsOnce.Do(func() {
		fontReg, fontErr = opentype.Parse(fontRegularTTF)
		if fontErr != nil {
			return
		}
		fontBold, fontErr = opentype.Parse(fontBoldTTF)
	})
	return fontErr
}

func newFace(f *opentype.Font, px float64) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingFull})
}

type faces struct{ small, body, bold, title, big font.Face }

func makeFaces(width int) (*faces, error) {
	if err := loadFonts(); err != nil {
		return nil, err
	}
	// Cỡ chữ gọn (tiết kiệm giấy/mực) nhưng vẫn rõ trên máy in nhiệt 203dpi.
	body, title, big, small := 20.0, 24.0, 28.0, 17.0
	if width <= dotsK58 {
		body, title, big, small = 18.0, 21.0, 24.0, 15.0
	}
	var fs faces
	var err error
	mk := func(f *opentype.Font, px float64) font.Face {
		if err != nil {
			return nil
		}
		var fc font.Face
		fc, err = newFace(f, px)
		return fc
	}
	fs.small, fs.body = mk(fontReg, small), mk(fontReg, body)
	fs.bold, fs.title, fs.big = mk(fontBold, body), mk(fontBold, title), mk(fontBold, big)
	return &fs, err
}

// block là một khối bố cục có chiều cao xác định trước.
type block struct {
	h    int
	draw func(img *image.Gray, y int)
}

type layout struct {
	w      int
	blocks []block
}

func lineH(f font.Face) int { return f.Metrics().Height.Ceil() + 1 }

func textW(f font.Face, s string) int { return font.MeasureString(f, s).Ceil() }

func drawText(img *image.Gray, f font.Face, s string, x, top int) {
	d := font.Drawer{Dst: img, Src: image.Black, Face: f, Dot: fixed.P(x, top+f.Metrics().Ascent.Ceil()+1)}
	d.DrawString(s)
}

// wrap ngắt dòng theo từ, từ quá dài thì cắt theo rune.
func wrap(f font.Face, s string, maxW int) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		cur := ""
		flush := func() {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
		}
		for _, w := range words {
			for textW(f, w) > maxW { // từ dài hơn cả dòng
				flush()
				cut := 0
				for i, r := range w {
					if textW(f, w[:i+utf8.RuneLen(r)]) > maxW {
						break
					}
					cut = i + utf8.RuneLen(r)
				}
				if cut == 0 {
					cut = utf8.RuneLen([]rune(w)[0])
				}
				out = append(out, w[:cut])
				w = w[cut:]
			}
			switch {
			case cur == "":
				cur = w
			case textW(f, cur+" "+w) <= maxW:
				cur += " " + w
			default:
				flush()
				cur = w
			}
		}
		flush()
	}
	return out
}

func (l *layout) add(h int, d func(img *image.Gray, y int)) { l.blocks = append(l.blocks, block{h, d}) }

func (l *layout) space(h int) { l.add(h, func(*image.Gray, int) {}) }

func (l *layout) center(f font.Face, s string) {
	for _, ln := range wrap(f, s, l.w-8) {
		ln := ln
		l.add(lineH(f), func(img *image.Gray, y int) { drawText(img, f, ln, (l.w-textW(f, ln))/2, y) })
	}
}

func (l *layout) left(f font.Face, s string) {
	for _, ln := range wrap(f, s, l.w) {
		ln := ln
		l.add(lineH(f), func(img *image.Gray, y int) { drawText(img, f, ln, 0, y) })
	}
}

// row: trái (tự xuống dòng) + phải (căn phải, ở dòng đầu).
func (l *layout) row(fl, fr font.Face, left, right string) {
	rw := textW(fr, right)
	avail := l.w - rw - 12
	if avail < l.w/3 {
		avail = l.w / 3
	}
	lines := wrap(fl, left, avail)
	if len(lines) == 0 {
		lines = []string{""}
	}
	for i, ln := range lines {
		i, ln := i, ln
		l.add(max(lineH(fl), lineH(fr)), func(img *image.Gray, y int) {
			drawText(img, fl, ln, 0, y)
			if i == 0 {
				drawText(img, fr, right, l.w-rw, y)
			}
		})
	}
}

func (l *layout) sep() {
	l.add(7, func(img *image.Gray, y int) {
		for x := 0; x < l.w; x += 8 {
			for dx := 0; dx < 5 && x+dx < l.w; dx++ {
				img.SetGray(x+dx, y+3, color.Gray{0})
			}
		}
	})
}

// qrs vẽ các mã QR cạnh nhau, mỗi mã có nhãn bên dưới.
func (l *layout) qrs(f font.Face, items []qrItem) {
	if len(items) == 0 {
		return
	}
	size := l.w/len(items) - 24
	if size > 190 {
		size = 190
	}
	imgs := make([]image.Image, len(items))
	for i, it := range items {
		q, err := qrcode.New(it.url, qrcode.Medium)
		if err != nil {
			continue
		}
		q.DisableBorder = false
		imgs[i] = q.Image(size)
	}
	h := size + lineH(f) + 6
	l.add(h, func(img *image.Gray, y int) {
		slot := l.w / len(items)
		for i, it := range items {
			if imgs[i] == nil {
				continue
			}
			cx := slot*i + slot/2
			b := imgs[i].Bounds()
			draw.Draw(img, image.Rect(cx-b.Dx()/2, y, cx-b.Dx()/2+b.Dx(), y+b.Dy()), imgs[i], b.Min, draw.Src)
			drawText(img, f, it.label, cx-textW(f, it.label)/2, y+b.Dy()+2)
		}
	})
}

type qrItem struct{ label, url string }

// drawTextColor vẽ chữ bằng màu tùy chọn (chữ trắng trên nền đen).
func drawTextColor(img *image.Gray, f font.Face, s string, x, top int, src image.Image) {
	d := font.Drawer{Dst: img, Src: src, Face: f, Dot: fixed.P(x, top+f.Metrics().Ascent.Ceil()+1)}
	d.DrawString(s)
}

// banner: thanh nền đen chữ trắng, căn giữa (tiêu đề / nhấn mạnh; máy in nhiệt đen-trắng nên tương phản tối đa).
func (l *layout) banner(f font.Face, s string) {
	h := lineH(f) + 10
	l.add(h+4, func(img *image.Gray, y int) {
		draw.Draw(img, image.Rect(0, y+2, l.w, y+2+h), image.Black, image.Point{}, draw.Src)
		drawTextColor(img, f, s, (l.w-textW(f, s))/2, y+2+5, image.White)
	})
}

// bannerRow: thanh đen, nhãn bên trái, số tiền bên phải (dòng TỔNG nổi bật).
func (l *layout) bannerRow(fl, fr font.Face, left, right string) {
	h := max(lineH(fl), lineH(fr)) + 14
	l.add(h+4, func(img *image.Gray, y int) {
		draw.Draw(img, image.Rect(0, y+2, l.w, y+2+h), image.Black, image.Point{}, draw.Src)
		drawTextColor(img, fl, left, 10, y+2+7, image.White)
		drawTextColor(img, fr, right, l.w-textW(fr, right)-10, y+2+7, image.White)
	})
}

// row3: hàng 3 cột Đơn giá | SL | Thành tiền; original != "": vẽ giá gốc gạch ngang ngay trước thành tiền.
func (l *layout) row3(f, fb font.Face, price, qty, total string, original string) {
	h := max(lineH(f), lineH(fb))
	l.add(h, func(img *image.Gray, y int) {
		drawText(img, f, price, 0, y)
		drawText(img, f, qty, l.w*45/100, y)
		tw := textW(fb, total)
		drawText(img, fb, total, l.w-tw, y)
		if original != "" {
			ow := textW(f, original)
			ox := l.w - tw - ow - 8
			drawText(img, f, original, ox, y)
			my := y + f.Metrics().Ascent.Ceil()*2/3
			draw.Draw(img, image.Rect(ox, my, ox+ow, my+1), image.Black, image.Point{}, draw.Src)
		}
	})
}

// rule: đường kẻ đặc 3px (ngăn khối chính).
func (l *layout) rule() {
	l.add(12, func(img *image.Gray, y int) {
		draw.Draw(img, image.Rect(0, y+4, l.w, y+7), image.Black, image.Point{}, draw.Src)
	})
}

// logoSmall vẽ logo thu nhỏ (40% bề rộng giấy, tối đa 150px) căn giữa.
func (l *layout) logoSmall() {
	im := logoFor(l.w)
	if im == nil {
		return
	}
	size := min(l.w*40/100, 150)
	small := image.NewGray(image.Rect(0, 0, size, size))
	xdraw.ApproxBiLinear.Scale(small, small.Bounds(), im, im.Bounds(), xdraw.Src, nil)
	l.add(size+4, func(img *image.Gray, y int) {
		x := (l.w - size) / 2
		draw.Draw(img, image.Rect(x, y, x+size, y+size), small, image.Point{}, draw.Src)
	})
}

// qrOne vẽ một mã QR lớn căn giữa (VietQR thanh toán).
func (l *layout) qrOne(url string, size int) {
	q, err := qrcode.New(url, qrcode.Medium)
	if err != nil {
		return
	}
	im := q.Image(size)
	l.add(size+6, func(img *image.Gray, y int) {
		b := im.Bounds()
		x := (l.w - b.Dx()) / 2
		draw.Draw(img, image.Rect(x, y, x+b.Dx(), y+b.Dy()), im, b.Min, draw.Src)
	})
}

func (l *layout) render() *image.Gray {
	h := 0
	for _, b := range l.blocks {
		h += b.h
	}
	img := image.NewGray(image.Rect(0, 0, l.w, h))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	y := 0
	for _, b := range l.blocks {
		b.draw(img, y)
		y += b.h
	}
	return img
}

// Money định dạng VND: 1.234.567đ (số âm giữ dấu).
func Money(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := fmt.Sprintf("%d", v)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String() + "đ"
	}
	return b.String() + "đ"
}

func methodLabel(m string) string {
	switch m {
	case "CASH":
		return "Tiền mặt"
	case "BANK_TRANSFER":
		return "Chuyển khoản"
	case "DEBT":
		return "Ghi nợ"
	}
	return m
}

// RenderReceipt vẽ hóa đơn bán hàng thành ảnh xám đúng độ rộng khổ giấy.
func RenderReceipt(d ReceiptData, shop Shop, paperMM int) (*image.Gray, error) {
	w := DotsFor(paperMM)
	if w == 0 {
		return nil, fmt.Errorf("unsupported paper %d", paperMM)
	}
	f, err := makeFaces(w)
	if err != nil {
		return nil, err
	}
	l := &layout{w: w}
	l.space(2)
	if shop.Logo == "small" {
		l.logoSmall()
	}
	// Đầu hóa đơn gọn: tên shop, địa chỉ, SĐT (không khối đen, không logo lớn).
	if shop.Name != "" {
		l.center(f.title, strings.ToUpper(shop.Name))
	}
	if shop.Address != "" {
		l.center(f.small, shop.Address)
	}
	if shop.Phone != "" {
		l.center(f.small, "ĐT/Zalo: "+shop.Phone)
	}
	l.sep()
	l.center(f.bold, "HÓA ĐƠN BÁN HÀNG")
	l.row(f.bold, f.small, d.Code, d.CreatedAt.In(vnZone).Format("02/01/06 15:04"))
	who := ""
	if d.Cashier != "" {
		who = "TN: " + d.Cashier
	}
	if d.CustomerName != "" || d.CustomerPhone != "" {
		if who != "" {
			who += " · "
		}
		who += "KH: " + strings.TrimSpace(d.CustomerName+" "+d.CustomerPhone)
	}
	if who != "" {
		l.left(f.small, who)
	}
	l.sep()
	l.row3(f.small, f.small, "Đơn giá", "SL", "Thành tiền", "")
	var gifts []ReceiptLine
	for _, it := range d.Lines {
		if it.IsGift {
			gifts = append(gifts, it)
			continue
		}
		l.left(f.bold, it.Name)
		qty := fmt.Sprintf("%d", it.Qty)
		if it.UnitName != "" {
			qty += " " + it.UnitName
		}
		orig := ""
		if it.Discount > 0 {
			orig = Money(it.UnitPrice * int64(it.Qty))
		}
		l.row3(f.body, f.bold, Money(it.UnitPrice), qty, Money(it.LineTotal), orig)
	}
	if len(gifts) > 0 {
		l.sep()
		l.center(f.bold, "QUÀ TẶNG")
		for _, it := range gifts {
			unit := it.UnitName
			if unit != "" {
				unit = " " + unit
			}
			l.row(f.small, f.small, it.Name, fmt.Sprintf("%d%s", it.Qty, unit))
		}
	}
	l.sep()
	l.row(f.body, f.body, "Tiền hàng", Money(d.Subtotal))
	if d.Discount > 0 {
		l.row(f.body, f.body, "Giảm giá / voucher", "-"+Money(d.Discount))
	}
	if d.PointsRedeemed > 0 {
		l.row(f.small, f.small, "  (đã dùng điểm)", fmt.Sprintf("%d điểm", d.PointsRedeemed))
	}
	if d.ShippingFee > 0 {
		l.row(f.body, f.body, "Phí giao hàng", Money(d.ShippingFee))
	}
	// Tổng nổi bật bằng chữ đậm cỡ lớn (không dùng khối đen: tốn mực).
	l.row(f.big, f.big, "TỔNG CỘNG", Money(d.Total))
	for _, p := range d.Payments {
		l.row(f.body, f.body, methodLabel(p.Method), Money(p.Amount))
		if p.CashReceived != nil {
			l.row(f.small, f.small, "  Khách đưa", Money(*p.CashReceived))
		}
		if p.Change != nil && *p.Change > 0 {
			l.row(f.bold, f.bold, "  Tiền thừa", Money(*p.Change))
		}
	}
	owe := d.Total - d.Paid
	if owe > 0 {
		l.row(f.bold, f.bold, "CÒN PHẢI TRẢ", Money(owe))
	}
	if d.HasCustomer {
		tier := ""
		if d.TierName != "" {
			tier = " | " + d.TierName
		}
		l.center(f.small, fmt.Sprintf("Điểm: +%d | Tổng: %d%s", d.PointsEarned, d.PointsBalance, tier))
	}
	if d.Note != "" {
		l.left(f.small, "Ghi chú: "+d.Note)
	}
	if d.InvoiceNo != "" {
		l.center(f.bold, strings.TrimSpace("HĐĐT "+d.InvoiceSeries+" "+d.InvoiceNo))
	}
	l.sep()
	// CHỈ 1 QR theo phương thức: còn nợ CK -> VietQR; đã trả -> QR Zalo shop (không có thì QR website) + dòng chữ website.
	qrSize := min(w*38/100, 220)
	switch {
	case d.PayQR != "" && owe > 0:
		l.center(f.bold, "Quét mã để chuyển khoản "+Money(d.PayAmount))
		l.qrOne(d.PayQR, qrSize)
		l.center(f.small, "Nội dung: "+d.Code)
		if d.PayAccount != "" {
			l.center(f.small, d.PayAccount)
		}
	case d.InvoiceURL != "" && shop.ZaloURL == "" && shop.Website == "":
		l.qrOne(d.InvoiceURL, qrSize)
		l.center(f.small, "Quét để tra cứu hóa đơn")
	default:
		url, label := shop.ZaloURL, "Zalo shop"
		if url == "" {
			url, label = shop.Website, "website"
		}
		if url != "" {
			l.qrOne(url, qrSize)
			l.center(f.small, "Quét "+label+" để đặt hàng lần sau")
		}
	}
	if shop.Website != "" {
		l.center(f.small, strings.TrimPrefix(strings.TrimPrefix(shop.Website, "https://"), "http://"))
	}
	l.center(f.bold, "Cảm ơn quý khách!")
	l.space(4)
	return l.render(), nil
}

// RenderPackingSlip vẽ phiếu đóng gói (không giá) cho đơn web.
func RenderPackingSlip(d ReceiptData, shop Shop, paperMM int) (*image.Gray, error) {
	w := DotsFor(paperMM)
	if w == 0 {
		return nil, fmt.Errorf("unsupported paper %d", paperMM)
	}
	f, err := makeFaces(w)
	if err != nil {
		return nil, err
	}
	l := &layout{w: w}
	l.space(6)
	l.center(f.title, "PHIẾU ĐÓNG GÓI")
	if shop.Name != "" {
		l.center(f.small, shop.Name)
	}
	l.center(f.big, d.Code)
	l.center(f.small, d.CreatedAt.In(vnZone).Format("02/01/2006 15:04"))
	l.sep()
	if d.CustomerName != "" {
		l.left(f.bold, "Người nhận: "+d.CustomerName)
	}
	if d.CustomerPhone != "" {
		l.left(f.body, "ĐT: "+d.CustomerPhone)
	}
	if d.ShippingAddr != "" {
		l.left(f.body, "Địa chỉ: "+d.ShippingAddr)
	}
	l.sep()
	for _, it := range d.Lines {
		unit := it.UnitName
		name := it.Name
		if it.IsGift {
			name += " (quà tặng)"
		}
		l.row(f.bold, f.big, name, fmt.Sprintf("x%d", it.Qty))
		if unit != "" {
			l.left(f.small, "  Đơn vị: "+unit)
		}
	}
	l.sep()
	if owe := d.Total - d.Paid; owe > 0 {
		l.row(f.big, f.big, "Cần thu", Money(owe))
	} else {
		l.center(f.bold, "Đã thanh toán")
	}
	if d.Note != "" {
		l.left(f.small, "Ghi chú: "+d.Note)
	}
	l.space(8)
	return l.render(), nil
}

// SampleReceipt là dữ liệu mẫu cho trang in thử.
func SampleReceipt(now time.Time) ReceiptData {
	return ReceiptData{
		Code: "IN-THU", CreatedAt: now, Cashier: "In thử",
		Lines:    []ReceiptLine{{Name: "Sữa bột Việt Nam ươ ạ ế ỗ ữ", UnitName: "Hộp", Qty: 1, UnitPrice: 123000, LineTotal: 123000}},
		Subtotal: 123000, Total: 123000, Paid: 123000,
		Payments: []ReceiptPayment{{Method: "CASH", Amount: 123000}},
	}
}

// EscposRaster mã hóa ảnh thành lệnh ESC/POS raster (GS v 0), chia dải 256 hàng, kết thúc bằng cắt giấy.
// Chấm đen khi độ xám < 160. Độ rộng ảnh phải chia hết cho 8.
func EscposRaster(img *image.Gray) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	wb := (w + 7) / 8
	var out bytes.Buffer
	out.Write([]byte{0x1B, 0x40}) // ESC @ khởi tạo
	const band = 256
	for y0 := 0; y0 < h; y0 += band {
		rows := min(band, h-y0)
		out.Write([]byte{0x1D, 0x76, 0x30, 0x00, byte(wb), byte(wb >> 8), byte(rows), byte(rows >> 8)})
		for y := y0; y < y0+rows; y++ {
			for xb := 0; xb < wb; xb++ {
				var v byte
				for bit := 0; bit < 8; bit++ {
					x := xb*8 + bit
					if x < w && img.GrayAt(b.Min.X+x, b.Min.Y+y).Y < 160 {
						v |= 0x80 >> bit
					}
				}
				out.WriteByte(v)
			}
		}
	}
	out.Write([]byte{0x1B, 0x64, 0x04})       // ESC d 4: đẩy giấy 4 dòng
	out.Write([]byte{0x1D, 0x56, 0x42, 0x00}) // GS V 66 0: cắt một phần
	return out.Bytes()
}

// EncodePNG mã hóa PNG.
func EncodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// EncodePDF tạo PDF một trang chứa ảnh xám (khổ giấy = kích thước ảnh ở 203 dpi).
func EncodePDF(img *image.Gray) ([]byte, error) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var raw bytes.Buffer
	for y := 0; y < h; y++ {
		raw.Write(img.Pix[y*img.Stride : y*img.Stride+w])
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	if _, err := zw.Write(raw.Bytes()); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	pw, ph := float64(w)*72/203, float64(h)*72/203
	content := fmt.Sprintf("q %.2f 0 0 %.2f 0 0 cm /Im0 Do Q", pw, ph)

	var out bytes.Buffer
	offs := make([]int, 0, 6)
	obj := func(body string) {
		offs = append(offs, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offs), body)
	}
	out.WriteString("%PDF-1.4\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /XObject << /Im0 5 0 R >> >> /Contents 4 0 R >>", pw, ph))
	obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	offs = append(offs, out.Len())
	fmt.Fprintf(&out, "5 0 obj\n<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n", w, h, z.Len())
	out.Write(z.Bytes())
	out.WriteString("\nendstream\nendobj\n")
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	return out.Bytes(), nil
}

// EncodeHTML tạo trang HTML in được bằng window.print (ảnh PNG nhúng, khổ theo paperMM).
func EncodeHTML(pngBytes []byte, title string, paperMM int) []byte {
	return []byte(fmt.Sprintf(`<!doctype html><html lang="vi"><head><meta charset="utf-8"><title>%s</title>
<style>@page{size:%dmm auto;margin:0}html,body{margin:0;padding:0;background:#fff}img{display:block;width:%dmm;max-width:100%%}</style>
</head><body><img alt="%s" src="data:image/png;base64,%s"></body></html>`,
		html.EscapeString(title), paperMM, paperMM, html.EscapeString(title), base64.StdEncoding.EncodeToString(pngBytes)))
}
