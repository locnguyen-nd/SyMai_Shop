package vietqr

import (
	"strconv"
	"strings"
	"testing"
)

// Vector CRC16/CCITT-FALSE độc lập (catalogue CRC RevEng + tính bằng bit-by-bit tại chỗ).
func TestCRC16IndependentVectors(t *testing.T) {
	bitwise := func(b []byte) uint16 {
		crc := uint16(0xFFFF)
		for _, c := range b {
			crc ^= uint16(c) << 8
			for i := 0; i < 8; i++ {
				if crc&0x8000 != 0 {
					crc = crc<<1 ^ 0x1021
				} else {
					crc <<= 1
				}
			}
		}
		return crc
	}
	known := map[string]uint16{"": 0xFFFF, "A": 0xB915, "123456789": 0x29B1}
	for in, want := range known {
		if got := CRC16([]byte(in)); got != want {
			t.Errorf("CRC16(%q)=%04X want %04X", in, got, want)
		}
	}
	for _, in := range []string{"00020101021238540010A000000727", "abc", strings.Repeat("x", 300)} {
		if got, want := CRC16([]byte(in)), bitwise([]byte(in)); got != want {
			t.Errorf("CRC16(%q)=%04X bitwise=%04X", in, got, want)
		}
	}
}

func TestBuildAmountTagAndCRCSuffix(t *testing.T) {
	for _, amt := range []int64{1, 999, 1234567890} {
		p, err := Build(Params{BankBIN: "970436", AccountNo: "0123456789", Amount: amt, Purpose: "SM2612060013"})
		if err != nil {
			t.Fatal(err)
		}
		s := strconv.FormatInt(amt, 10)
		if !strings.Contains(p, "54"+twoDigits(len(s))+s+"5802VN") {
			t.Errorf("amount tag wrong for %d: %s", amt, p)
		}
		if !strings.Contains(p, "6304") || strings.Index(p, "6304") != len(p)-8 {
			t.Errorf("CRC tag not at tail: %s", p)
		}
	}
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
