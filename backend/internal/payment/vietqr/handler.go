package vietqr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/orderref"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Khóa cấu hình trong bảng settings (value là JSON string).
const (
	KeyBIN         = "bank.bin"
	KeyAccountNo   = "bank.account_no"
	KeyAccountName = "bank.account_name"
)

// MinAmount là số tiền QR tối thiểu (openapi /pos/vietqr); maxAmount chặn giá trị phi lý.
const (
	MinAmount = 1000
	maxAmount = 100_000_000_000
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
	Ref         string    `json:"ref"`
	ExpiresAt   time.Time `json:"expires_at"`
	Payload     string    `json:"payload"`
	ImageURL    string    `json:"image_url"`
	BankBIN     string    `json:"bank_bin"`
	AccountNo   string    `json:"account_no"`
	AccountName string    `json:"account_name"`
	Amount      int64     `json:"amount"`
	Content     string    `json:"content"`
}

// StatusResponse: GET /pos/vietqr/{ref}/status — tiền CK có nội dung chứa ref đã về chưa (màn chờ tiền về của POS poll 3s).
type StatusResponse struct {
	Ref      string `json:"ref"`
	Amount   int64  `json:"amount"`   // số tiền cần thu của ref (lần Reprice gần nhất)
	Received int64  `json:"received"` // tổng tiền vào ngân hàng có nội dung chứa ref (kể cả giao dịch chưa gán đơn)
	Paid     bool   `json:"paid"`     // received >= amount
}

// Status trả trạng thái nhận tiền của một ref do chính người dùng cấp. Đơn chỉ được tạo SAU khi bấm hoàn tất nên giao dịch
// về sớm nằm ở bank_transactions chưa gán; orderref.Attach sẽ ghép khi đơn được tạo.
func (h *Handler) Status(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	ref := strings.ToUpper(chi.URLParam(r, "ref"))
	if err := ValidatePurpose(ref); err != nil {
		return httpx.Validation(httpx.FieldError{Field: "ref", Message: err.Error()})
	}
	var amount int64
	err := h.Pool.QueryRow(r.Context(), `SELECT amount FROM order_refs WHERE code=$1 AND user_id=$2`, ref, p.UserID).Scan(&amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("ref not found")
	}
	if err != nil {
		return err
	}
	var received int64
	if err := h.Pool.QueryRow(r.Context(), `SELECT COALESCE(sum(amount),0)::bigint FROM bank_transactions
		WHERE lower(raw->>'transferType') = 'in'
		  AND regexp_replace(upper(COALESCE(content,'')), '[^A-Z0-9]', '', 'g') LIKE '%' || $1 || '%'`, ref).Scan(&received); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, StatusResponse{Ref: ref, Amount: amount, Received: received, Paid: amount > 0 && received >= amount})
	return nil
}

// Generate xử lý POST /pos/vietqr.
func (h *Handler) Generate(w http.ResponseWriter, r *http.Request) error {
	var in request
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	var errs []httpx.FieldError
	if in.Amount < MinAmount || in.Amount > maxAmount {
		errs = append(errs, httpx.FieldError{Field: "amount", Message: fmt.Sprintf("must be between %d and %d", MinAmount, int64(maxAmount))})
	}
	if in.Ref != "" {
		if err := ValidatePurpose(in.Ref); err != nil {
			errs = append(errs, httpx.FieldError{Field: "ref", Message: err.Error()})
		}
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	b, err := LoadBank(r.Context(), h.Pool)
	if err != nil {
		return err
	}
	now := time.Now()
	var exp time.Time
	if in.Ref == "" { // cấp mã đơn mới (BR-08)
		if in.Ref, exp, err = orderref.Issue(r.Context(), h.Pool, p.UserID, in.Amount, now); err != nil {
			return err
		}
	} else if exp, err = orderref.Reprice(r.Context(), h.Pool, p.UserID, in.Ref, in.Amount, now); err != nil {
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
		Ref: in.Ref, ExpiresAt: exp.UTC(), Payload: payload, ImageURL: img, BankBIN: b.BIN, AccountNo: b.AccountNo, AccountName: b.AccountName,
		Amount: in.Amount, Content: in.Ref,
	})
	return nil
}
