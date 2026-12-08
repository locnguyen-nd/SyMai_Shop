package store

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/customer"
	"github.com/symaishop/symaishop/internal/loyalty"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const (
	loyaltyLookupMax    = 5 // lần / giờ / IP (A11)
	loyaltyLookupWindow = time.Hour
	redeemTokenTTL      = 15 * time.Minute
)

type loyaltyLookupIn struct {
	Phone          string `json:"phone"`
	OrderCode      string `json:"order_code"`
	TurnstileToken string `json:"turnstile_token"`
}

// redeemKey trả khóa ký redeem_token: STORE_REDEEM_SECRET nếu có, không thì khóa ngẫu nhiên theo tiến trình.
func (s *Service) redeemKey() []byte {
	s.redeemOnce.Do(func() {
		if s.cfg.RedeemSecret != "" {
			s.redeemSecret = []byte(s.cfg.RedeemSecret)
			return
		}
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		s.redeemSecret = b
	})
	return s.redeemSecret
}

func (s *Service) signRedeem(customerID int64, exp time.Time) string {
	p := strconv.FormatInt(customerID, 10) + "." + strconv.FormatInt(exp.Unix(), 10)
	m := hmac.New(sha256.New, s.redeemKey())
	m.Write([]byte(p))
	return base64.RawURLEncoding.EncodeToString([]byte(p)) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// VerifyRedeemToken kiểm chữ ký + hạn; trả customer_id. Dùng cho luồng đổi điểm khi đặt đơn web.
func (s *Service) VerifyRedeemToken(tok string) (int64, bool) {
	a, b, ok := strings.Cut(tok, ".")
	if !ok {
		return 0, false
	}
	p, err1 := base64.RawURLEncoding.DecodeString(a)
	sig, err2 := base64.RawURLEncoding.DecodeString(b)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	m := hmac.New(sha256.New, s.redeemKey())
	m.Write(p)
	if !hmac.Equal(m.Sum(nil), sig) {
		return 0, false
	}
	idS, expS, ok := strings.Cut(string(p), ".")
	if !ok {
		return 0, false
	}
	id, e1 := strconv.ParseInt(idS, 10, 64)
	exp, e2 := strconv.ParseInt(expS, 10, 64)
	if e1 != nil || e2 != nil || s.now().Unix() > exp {
		return 0, false
	}
	return id, true
}

// handleLoyaltyLookup: POST /store/loyalty/lookup — tra điểm bằng SĐT + mã một đơn của chính SĐT đó (A11).
// Giới hạn 5 lượt/giờ/IP (tính mọi lượt, kể cả thành công). Không lộ việc SĐT có tồn tại: sai cặp -> 404 chung.
func (s *Service) handleLoyaltyLookup(w http.ResponseWriter, r *http.Request) error {
	var in loyaltyLookupIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	phone, ok := customer.NormalizePhone(in.Phone)
	code := strings.ToUpper(strings.TrimSpace(in.OrderCode))
	var errs []httpx.FieldError
	if !ok {
		errs = append(errs, httpx.FieldError{Field: "phone", Message: "invalid Vietnamese phone number"})
	}
	if code == "" || len(code) > 30 {
		errs = append(errs, httpx.FieldError{Field: "order_code", Message: "required"})
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	ip := clientIP(r)
	now := s.now()
	if !s.lookupLim.hit("loyalty:"+ip, loyaltyLookupMax, loyaltyLookupWindow, now) {
		return tooMany("too many loyalty lookups, try again later")
	}
	if err := s.verifyTurnstile(r.Context(), in.TurnstileToken, ip); err != nil {
		return err
	}
	var cid int64
	err := s.pool.QueryRow(r.Context(),
		`SELECT c.id FROM orders o JOIN customers c ON c.id = o.customer_id
		  WHERE o.code = $1 AND c.phone = $2 AND o.status <> 'CANCELLED' LIMIT 1`, code, phone).Scan(&cid)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("no matching order for this phone number")
	}
	if err != nil {
		return err
	}
	acc, err := loyalty.LoadAccount(r.Context(), s.pool, cid, now)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(acc)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["redeem_token"] = s.signRedeem(cid, now.Add(redeemTokenTTL))
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, m)
	return nil
}
