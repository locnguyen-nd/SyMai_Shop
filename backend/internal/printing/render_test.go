package printing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"github.com/jackc/pgx/v5"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "ghi lại golden file")

func fixture() (ReceiptData, Shop) {
	cash, change := int64(200000), int64(11500)
	return ReceiptData{
			Code: "SM2612070001", CreatedAt: time.Date(2026, 12, 7, 3, 30, 0, 0, time.UTC), Cashier: "Nguyễn Thị Hương",
			CustomerName: "Trần Thị Bích Ngọc", CustomerPhone: "0912345678",
			Lines: []ReceiptLine{
				{Name: "Sữa bột Dielac Alpha Gold 4 lon 900g hương vani", UnitName: "Lon", Qty: 2, UnitPrice: 285000, LineTotal: 570000},
				{Name: "Bỉm Huggies size M", UnitName: "Gói", Qty: 1, UnitPrice: 189000, Discount: 9000, LineTotal: 180000},
			},
			Subtotal: 759000, Discount: 20000, Total: 739000, Paid: 739000,
			Payments:       []ReceiptPayment{{Method: "CASH", Amount: 739000, CashReceived: &cash, Change: &change}},
			PointsRedeemed: 0, PointsEarned: 739, PointsBalance: 5200, HasCustomer: true, TierName: "Vàng",
		}, Shop{Name: "Sỹ Mai Shop", Address: "12 Nguyễn Huệ, Phường Bến Nghé, TP. Hồ Chí Minh", Phone: "0901 234 567",
			ZaloURL: "https://zalo.me/0901234567", MessengerURL: "https://m.me/symaishop"}
}

func TestDotsAndWidth(t *testing.T) {
	d, shop := fixture()
	for paper, w := range map[int]int{80: 576, 58: 384} {
		img, err := RenderReceipt(d, shop, paper)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != w {
			t.Errorf("paper %d: width %d want %d", paper, img.Bounds().Dx(), w)
		}
		if img.Bounds().Dy() < 400 {
			t.Errorf("paper %d: image too short %d", paper, img.Bounds().Dy())
		}
		esc := EscposRaster(img)
		if !bytes.HasPrefix(esc, []byte{0x1B, 0x40, 0x1D, 0x76, 0x30, 0x00, byte(w / 8), 0x00}) {
			t.Errorf("paper %d: bad ESC/POS header % x", paper, esc[:10])
		}
		if !bytes.HasSuffix(esc, []byte{0x1D, 0x56, 0x42, 0x00}) {
			t.Errorf("paper %d: missing cut", paper)
		}
	}
	if _, err := RenderReceipt(d, shop, 70); err == nil {
		t.Error("paper 70 must fail")
	}
}

// Golden: so byte ESC/POS (qua sha256 để file nhỏ) + PNG tham chiếu để mắt thường đối chiếu tiếng Việt.
func TestGoldenEscpos(t *testing.T) {
	d, shop := fixture()
	for _, paper := range []int{80, 58} {
		img, err := RenderReceipt(d, shop, paper)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(EscposRaster(img))
		got := hex.EncodeToString(sum[:])
		name := filepath.Join("testdata", "receipt_k"+map[int]string{80: "80", 58: "58"}[paper]+".sha256")
		if *update {
			if err := os.MkdirAll("testdata", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte(got+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			p, _ := EncodePNG(img)
			if err := os.WriteFile(strings.TrimSuffix(name, ".sha256")+".png", p, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("thiếu golden %s (chạy go test -run Golden -update): %v", name, err)
		}
		if strings.TrimSpace(string(want)) != got {
			t.Errorf("paper %d: ESC/POS thay đổi, sha256 %s != %s (xem testdata/*.png; -update nếu chủ ý)", paper, got, strings.TrimSpace(string(want)))
		}
	}
}

// Tiếng Việt đủ dấu: mọi glyph trong chuỗi mẫu phải có trong font (không rơi về ô vuông .notdef) và vẽ ra điểm đen.
func TestVietnameseGlyphs(t *testing.T) {
	if err := loadFonts(); err != nil {
		t.Fatal(err)
	}
	const sample = "ÀÁẢÃẠĂẰẮẲẴẶÂẦẤẨẪẬĐÈÉẺẼẸÊỀẾỂỄỆÌÍỈĨỊÒÓỎÕỌÔỒỐỔỖỘƠỜỚỞỠỢÙÚỦŨỤƯỪỨỬỮỰỲÝỶỸỴ" +
		"àáảãạăằắẳẵặâầấẩẫậđèéẻẽẹêềếểễệìíỉĩịòóỏõọôồốổỗộơờớởỡợùúủũụưừứửữựỳýỷỹỵ"
	for _, f := range []string{"reg", "bold"} {
		ft := fontReg
		if f == "bold" {
			ft = fontBold
		}
		for _, r := range sample {
			idx, err := ft.GlyphIndex(nil, r)
			if err != nil || idx == 0 {
				t.Errorf("font %s thiếu glyph %q", f, r)
			}
		}
	}
	d, shop := fixture()
	img, err := RenderReceipt(d, shop, 80)
	if err != nil {
		t.Fatal(err)
	}
	black := 0
	for _, p := range img.Pix {
		if p < 128 {
			black++
		}
	}
	if black < 5000 {
		t.Errorf("ảnh gần như trống (%d điểm đen)", black)
	}
}

func TestPNGPDFHTML(t *testing.T) {
	d, shop := fixture()
	img, _ := RenderReceipt(d, shop, 80)
	p, err := EncodePNG(img)
	if err != nil || !bytes.HasPrefix(p, []byte("\x89PNG")) {
		t.Fatal("png invalid", err)
	}
	pdf, err := EncodePDF(img)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) || !bytes.HasSuffix(pdf, []byte("%%EOF\n")) {
		t.Fatal("pdf invalid", err)
	}
	if !bytes.Contains(pdf, []byte("/Width 576")) {
		t.Error("pdf missing image width")
	}
	h := EncodeHTML(p, "Hóa đơn <x>", 80)
	if !bytes.Contains(h, []byte("data:image/png;base64,")) || bytes.Contains(h, []byte("<x>")) {
		t.Error("html invalid or not escaped")
	}
}

func TestPackingSlipAndSample(t *testing.T) {
	d, shop := fixture()
	d.ShippingAddr = "45 Lê Lợi, Quận 1"
	d.Paid = 0
	img, err := RenderPackingSlip(d, shop, 58)
	if err != nil || img.Bounds().Dx() != 384 {
		t.Fatal(err)
	}
	if _, err := RenderReceipt(SampleReceipt(time.Now()), Shop{}, 80); err != nil {
		t.Fatal(err)
	}
}

func TestMoneyAndWrap(t *testing.T) {
	for in, want := range map[int64]string{0: "0đ", 999: "999đ", 1000: "1.000đ", 1234567: "1.234.567đ", -15000: "-15.000đ"} {
		if got := Money(in); got != want {
			t.Errorf("Money(%d)=%s want %s", in, got, want)
		}
	}
	f, err := makeFaces(576)
	if err != nil {
		t.Fatal(err)
	}
	for _, ln := range wrap(f.body, strings.Repeat("Sữa", 60)+" ngắn gọn thôi", 300) {
		if textW(f.body, ln) > 300 {
			t.Errorf("dòng vượt độ rộng: %q", ln)
		}
	}
}

// TASK-P-01: dòng quà in ở mục "QUÀ TẶNG" (giá 0), ảnh cao hơn bản không quà; phiếu đóng gói đánh dấu quà.
func TestReceiptGiftSection(t *testing.T) {
	d, shop := fixture()
	base, err := RenderReceipt(d, shop, 80)
	if err != nil {
		t.Fatal(err)
	}
	d.Lines = append(d.Lines, ReceiptLine{Name: "Khăn xô sơ sinh", UnitName: "Cái", Qty: 2, IsGift: true})
	withGift, err := RenderReceipt(d, shop, 80)
	if err != nil {
		t.Fatal(err)
	}
	if withGift.Bounds().Dy() <= base.Bounds().Dy() {
		t.Fatalf("gift section must add height: %d <= %d", withGift.Bounds().Dy(), base.Bounds().Dy())
	}
	if _, err := RenderPackingSlip(d, shop, 58); err != nil {
		t.Fatal(err)
	}
}

// QR theo phương thức: còn nợ tiền CK -> VietQR thanh toán; đã trả -> QR website + Zalo. Đặt RECEIPT_DOC_DIR để xuất ảnh mẫu.
func TestReceiptQRModes(t *testing.T) {
	d, shop := fixture()
	shop.Website = DefaultShopWebsite
	paid, err := RenderReceipt(d, shop, 80)
	if err != nil {
		t.Fatal(err)
	}
	unpaid := d
	unpaid.Payments, unpaid.Paid = nil, 0
	unpaid.PayQR, unpaid.PayAmount, unpaid.PayAccount = "00020101021238570010A000000727", d.Total, "STK 0123456789 SY MAI"
	pay, err := RenderReceipt(unpaid, shop, 80)
	if err != nil {
		t.Fatal(err)
	}
	if pay.Bounds().Dy() == paid.Bounds().Dy() {
		t.Fatal("hai chế độ QR phải cho bố cục khác nhau")
	}
	if dir := os.Getenv("RECEIPT_DOC_DIR"); dir != "" {
		for name, dd := range map[string]ReceiptData{"cash": d, "transfer-unpaid": unpaid} {
			for _, paper := range []int{80, 58} {
				img, err := RenderReceipt(dd, shop, paper)
				if err != nil {
					t.Fatal(err)
				}
				p, _ := EncodePNG(img)
				_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("after-%s-k%d.png", name, paper)), p, 0o644)
			}
		}
	}
}

func TestLoadPayQRIgnoresMissingBank(t *testing.T) {
	d := ReceiptData{Code: "SM1", Total: 50000, Paid: 0}
	d.loadPayQR(context.Background(), emptyDB{})
	if d.PayQR != "" {
		t.Fatal("không có cấu hình ngân hàng thì không có QR")
	}
}

type emptyDB struct{ DB }

func (emptyDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("no db")
}
