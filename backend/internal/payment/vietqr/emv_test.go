package vietqr

import (
	"fmt"
	"strings"
	"testing"
)

func TestCRC16CheckValue(t *testing.T) {
	if got := CRC16([]byte("123456789")); got != 0x29B1 {
		t.Fatalf("CRC16 check value = %04X, want 29B1", got)
	}
}

func TestBuildVector(t *testing.T) {
	// Vector tính độc lập (script Python CRC16/CCITT-FALSE).
	const want = "00020101021238540010A00000072701240006970436011001234567890208QRIBFTTA53037045405500005802VN62160812SM261206001363046526"
	got, err := Build(Params{BankBIN: "970436", AccountNo: "0123456789", Amount: 50000, Purpose: "SM2612060013"})
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("payload\n got %s\nwant %s", got, want)
	}
	// CRC tự nhất quán: 4 ký tự cuối = CRC16 của phần còn lại (gồm "6304").
	body := got[:len(got)-4]
	if fmt.Sprintf("%04X", CRC16([]byte(body))) != got[len(got)-4:] {
		t.Fatal("CRC suffix does not match CRC of body")
	}
	for _, s := range []string{"000201", "010212", "0010A000000727", "0208QRIBFTTA", "5303704", "5802VN"} {
		if !strings.Contains(got, s) {
			t.Errorf("missing %s", s)
		}
	}
}

func TestBuildValidation(t *testing.T) {
	ok := Params{BankBIN: "970436", AccountNo: "0123456789", Amount: 1, Purpose: "SM2612060013"}
	cases := map[string]func(p *Params){
		"amount0":      func(p *Params) { p.Amount = 0 },
		"amountNeg":    func(p *Params) { p.Amount = -5 },
		"bin":          func(p *Params) { p.BankBIN = "97043" },
		"acc":          func(p *Params) { p.AccountNo = "12ab56" },
		"purposeLong":  func(p *Params) { p.Purpose = strings.Repeat("A", 26) },
		"purposeUTF":   func(p *Params) { p.Purpose = "Đơn" },
		"purposeEmpty": func(p *Params) { p.Purpose = "" },
	}
	for n, mod := range cases {
		p := ok
		mod(&p)
		if _, err := Build(p); err == nil {
			t.Errorf("%s: expected error", n)
		}
	}
}
