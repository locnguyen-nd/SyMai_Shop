package vietqr

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Khóa cấu hình trong bảng settings (value là JSON string).
const (
	KeyBIN         = "bank.bin"
	KeyAccountNo   = "bank.account_no"
	KeyAccountName = "bank.account_name"
)

// CodeBankNotConfigured là mã lỗi khi thiếu cấu hình ngân hàng.
const CodeBankNotConfigured = "BANK_NOT_CONFIGURED"

// BankInfo là thông tin tài khoản nhận tiền.
type BankInfo struct{ BIN, AccountNo, AccountName string }

// Handler phục vụ POST /pos/vietqr.
type Handler struct{ Pool *pgxpool.Pool }

// LoadBank đọc cấu hình bank.* từ settings; thiếu bin/account_no -> 503.
func LoadBank(ctx context.Context, pool *pgxpool.Pool) (BankInfo, error) {
	rows, err := pool.Query(ctx, `SELECT key, value FROM settings WHERE key IN ($1,$2,$3)`, KeyBIN, KeyAccountNo, KeyAccountName)
	if err != nil {
		return BankInfo{}, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k string
		var raw []byte
		if err := rows.Scan(&k, &raw); err != nil {
			return BankInfo{}, err
		}
		var s string
		if json.Unmarshal(raw, &s) == nil {
			m[k] = s
		}
	}
	if err := rows.Err(); err != nil {
		return BankInfo{}, err
	}
	b := BankInfo{BIN: m[KeyBIN], AccountNo: m[KeyAccountNo], AccountName: m[KeyAccountName]}
	if b.BIN == "" || b.AccountNo == "" {
		return b, httpx.New(http.StatusServiceUnavailable, CodeBankNotConfigured,
			"Chưa cấu hình ngân hàng", "settings bank.bin / bank.account_no are required")
	}
	return b, nil
}

type request struct {
	Amount int64  `json:"amount"`
	Ref    string `json:"ref"`
}

// Response theo schema VietQR trong openapi.
type Response struct {
	Payload     string `json:"payload"`
	ImageURL    string `json:"image_url"`
	BankBIN     string `json:"bank_bin"`
	AccountNo   string `json:"account_no"`
	AccountName string `json:"account_name"`
	Amount      int64  `json:"amount"`
	Content     string `json:"content"`
}

// Generate xử lý POST /pos/vietqr.
func (h *Handler) Generate(w http.ResponseWriter, r *http.Request) error {
	var in request
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	var errs []httpx.FieldError
	if in.Amount <= 0 {
		errs = append(errs, httpx.FieldError{Field: "amount", Message: "must be > 0"})
	}
	if err := ValidatePurpose(in.Ref); err != nil {
		errs = append(errs, httpx.FieldError{Field: "ref", Message: err.Error()})
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	b, err := LoadBank(r.Context(), h.Pool)
	if err != nil {
		return err
	}
	payload, err := Build(Params{BankBIN: b.BIN, AccountNo: b.AccountNo, Amount: in.Amount, Purpose: in.Ref})
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return err
		}
		// cấu hình bank.* sai định dạng
		return httpx.New(http.StatusServiceUnavailable, CodeBankNotConfigured, "Cấu hình ngân hàng không hợp lệ", err.Error())
	}
	img := "https://img.vietqr.io/image/" + b.BIN + "-" + b.AccountNo + "-compact2.png?amount=" +
		strconv.FormatInt(in.Amount, 10) + "&addInfo=" + url.QueryEscape(in.Ref)
	httpx.WriteJSON(w, http.StatusOK, Response{
		Payload: payload, ImageURL: img, BankBIN: b.BIN, AccountNo: b.AccountNo, AccountName: b.AccountName,
		Amount: in.Amount, Content: in.Ref,
	})
	return nil
}
