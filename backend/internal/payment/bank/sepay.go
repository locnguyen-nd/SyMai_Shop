package bank

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Secrets là cấu hình xác thực webhook của một nhà cung cấp.
type Secrets struct {
	APIKey     string // header "Authorization: Apikey <key>"
	HMACSecret string // header "X-Signature: sha256=<hex>" (HMAC-SHA256 trên raw body)
}

// Configured cho biết có ít nhất một cơ chế xác thực.
func (s Secrets) Configured() bool { return s.APIKey != "" || s.HMACSecret != "" }

// Verify kiểm tra request; mọi cơ chế đã cấu hình đều phải đạt.
func (s Secrets) Verify(h http.Header, body []byte) bool {
	if !s.Configured() {
		return false
	}
	if s.APIKey != "" {
		got := strings.TrimSpace(h.Get("Authorization"))
		const p = "apikey "
		if len(got) <= len(p) || !strings.EqualFold(got[:len(p)], p) {
			return false
		}
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got[len(p):])), []byte(s.APIKey)) != 1 {
			return false
		}
	}
	if s.HMACSecret != "" {
		sig := strings.TrimPrefix(strings.TrimSpace(h.Get("X-Signature")), "sha256=")
		want := hmac.New(sha256.New, []byte(s.HMACSecret))
		want.Write(body)
		gotB, err := hex.DecodeString(sig)
		if err != nil || !hmac.Equal(gotB, want.Sum(nil)) {
			return false
		}
	}
	return true
}

// Txn là giao dịch đã chuẩn hóa từ webhook.
type Txn struct {
	ProviderTxnID string
	Amount        int64
	Content       string
	Time          time.Time
	Incoming      bool
}

// flexString nhận JSON string hoặc number.
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*f = flexString(v)
		return nil
	}
	*f = flexString(s)
	return nil
}

type sepayPayload struct {
	ID              flexString `json:"id"`
	TransactionDate string     `json:"transactionDate"`
	Content         string     `json:"content"`
	TransferType    string     `json:"transferType"`
	TransferAmount  flexString `json:"transferAmount"`
}

var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// ParseSePay chuẩn hóa payload SePay. transactionDate là giờ VN "2006-01-02 15:04:05".
func ParseSePay(body []byte) (Txn, error) {
	var p sepayPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return Txn{}, errors.New("invalid JSON")
	}
	if p.ID == "" {
		return Txn{}, errors.New("id is required")
	}
	amt, err := strconv.ParseInt(strings.TrimSuffix(string(p.TransferAmount), ".0"), 10, 64)
	if err != nil || amt <= 0 {
		return Txn{}, errors.New("transferAmount must be a positive integer")
	}
	ts, err := time.ParseInLocation("2006-01-02 15:04:05", p.TransactionDate, vnZone)
	if err != nil {
		return Txn{}, errors.New("transactionDate must be 'YYYY-MM-DD HH:MM:SS'")
	}
	return Txn{
		ProviderTxnID: string(p.ID), Amount: amt, Content: p.Content, Time: ts,
		Incoming: strings.EqualFold(p.TransferType, "in"),
	}, nil
}
