// Package vietqr sinh payload VietQR (EMVCo MPM, NAPAS 247) động.
package vietqr

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Params là dữ liệu đầu vào để sinh payload.
type Params struct {
	BankBIN   string // 6 chữ số
	AccountNo string // 6-19 ký tự chữ số
	Amount    int64  // VND, > 0
	Purpose   string // nội dung CK (mã đơn), ASCII, <= 25 ký tự
}

// MaxPurposeLen là độ dài tối đa của nội dung chuyển khoản trong QR.
const MaxPurposeLen = 25

// CRC16 tính CRC16/CCITT-FALSE (poly 0x1021, init 0xFFFF, không đảo bit, xorout 0).
func CRC16(data []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, b := range data {
		crc ^= uint16(b) << 8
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

func tlv(tag, val string) string { return fmt.Sprintf("%s%02d%s", tag, len(val), val) }

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// ValidatePurpose kiểm tra nội dung: ASCII in được, 1..25 ký tự.
func ValidatePurpose(s string) error {
	if s == "" || len(s) > MaxPurposeLen {
		return fmt.Errorf("content must be 1..%d characters", MaxPurposeLen)
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7E {
			return errors.New("content must be printable ASCII")
		}
	}
	return nil
}

// Build trả chuỗi EMVCo hoàn chỉnh (có CRC).
func Build(p Params) (string, error) {
	if len(p.BankBIN) != 6 || !isDigits(p.BankBIN) {
		return "", errors.New("bank BIN must be 6 digits")
	}
	if len(p.AccountNo) < 6 || len(p.AccountNo) > 19 || !isDigits(p.AccountNo) {
		return "", errors.New("account number must be 6-19 digits")
	}
	if p.Amount <= 0 || p.Amount > 9_999_999_999_999 {
		return "", errors.New("amount out of range")
	}
	if err := ValidatePurpose(p.Purpose); err != nil {
		return "", err
	}
	beneficiary := tlv("00", p.BankBIN) + tlv("01", p.AccountNo)
	merchant := tlv("00", "A000000727") + tlv("01", beneficiary) + tlv("02", "QRIBFTTA")

	var sb strings.Builder
	sb.WriteString(tlv("00", "01"))
	sb.WriteString(tlv("01", "12")) // dynamic
	sb.WriteString(tlv("38", merchant))
	sb.WriteString(tlv("53", "704"))
	sb.WriteString(tlv("54", strconv.FormatInt(p.Amount, 10)))
	sb.WriteString(tlv("58", "VN"))
	sb.WriteString(tlv("62", tlv("08", p.Purpose)))
	sb.WriteString("6304")
	crc := CRC16([]byte(sb.String()))
	return sb.String() + fmt.Sprintf("%04X", crc), nil
}
