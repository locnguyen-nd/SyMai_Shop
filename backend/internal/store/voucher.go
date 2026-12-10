package store

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/customer"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	giftpromo "github.com/symaishop/symaishop/internal/promo"
)

// Mã lỗi voucher (422). detail là câu tiếng Việt hiển thị thẳng cho khách.
const (
	CodeVoucherInvalid    = "VOUCHER_INVALID"
	CodeVoucherExpired    = "VOUCHER_EXPIRED"
	CodeVoucherMinOrder   = "VOUCHER_MIN_ORDER"
	CodeVoucherUsedUp     = "VOUCHER_USED_UP"
	CodeVoucherPhoneLimit = "VOUCHER_PHONE_LIMIT"
	CodeVoucherDailyLimit = "VOUCHER_DAILY_LIMIT"
)

// SettingVoucherMaxPerPhoneDay là khóa cài đặt: số mã khách được dùng mỗi ngày (giờ VN) theo SĐT; 0 = không giới hạn.
const SettingVoucherMaxPerPhoneDay = "voucher_max_per_phone_per_day"

var (
	vnLoc          = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)
	voucherCodeRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{3,30}$`)
	voucherSplitRe = regexp.MustCompile(`[\s,;]+`)
)

func voucherErr(code, msg string) *httpx.Error {
	return httpx.New(http.StatusUnprocessableEntity, code, "Mã giảm giá không dùng được", msg)
}

func fmtVND(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	return b.String() + "đ"
}

// normalizeVoucherCode chuẩn hóa mã (chữ hoa). Nhiều mã trong một chuỗi (cách nhau khoảng trắng, phẩy, chấm phẩy) -> 422.
func normalizeVoucherCode(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(voucherSplitRe.Split(raw, -1)) > 1 {
		return "", fieldErr("voucher_code", "only one voucher code per order")
	}
	if !voucherCodeRe.MatchString(raw) {
		return "", voucherErr(CodeVoucherInvalid, "Mã giảm giá không đúng định dạng")
	}
	return strings.ToUpper(raw), nil
}

// voucherHit là kết quả kiểm mã hợp lệ.
type voucherHit struct {
	ID       int64
	Code     string
	Discount int64
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// dayStartVN trả 00:00 (giờ VN) của ngày chứa t.
func dayStartVN(t time.Time) time.Time {
	l := t.In(vnLoc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, vnLoc)
}

// checkVoucher kiểm mã trên subtotal (giá web). lock=true khóa dòng voucher (FOR UPDATE) cho TX tạo đơn.
// phone rỗng (chỉ validate) = bỏ qua các kiểm theo SĐT.
func checkVoucher(ctx context.Context, q rowQuerier, code, phone string, subtotal int64, now time.Time, lock bool) (*voucherHit, error) {
	var (
		id, value, minOrder, used, perPhone int64
		maxDisc                             *int64
		limit                               *int32
		usedI, ppI                          int32
		kind                                string
		newOnly, webOK, active              bool
		starts, ends                        time.Time
		allowed                             *string
	)
	sql := `SELECT id, kind::text, value, max_discount, min_order, usage_limit, used_count, per_phone_limit, new_customer_only,
	               'WEB' = ANY(channels::text[]), starts_at, ends_at, is_active, allowed_phone
	          FROM vouchers WHERE code = $1`
	if lock {
		sql += ` FOR UPDATE`
	}
	err := q.QueryRow(ctx, sql, code).Scan(&id, &kind, &value, &maxDisc, &minOrder, &limit, &usedI, &ppI, &newOnly, &webOK, &starts, &ends, &active, &allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, voucherErr(CodeVoucherInvalid, "Mã giảm giá không tồn tại")
	}
	if err != nil {
		return nil, err
	}
	used, perPhone = int64(usedI), int64(ppI)
	if !active || !webOK {
		return nil, voucherErr(CodeVoucherInvalid, "Mã giảm giá không áp dụng cho đơn đặt trên web")
	}
	if allowed != nil {
		if phone == "" {
			return nil, voucherErr(CodeVoucherInvalid, "Nhập số điện thoại để dùng mã này")
		}
		if *allowed != phone {
			return nil, voucherErr(CodeVoucherInvalid, "Mã này không dành cho số điện thoại của bạn")
		}
	}
	if now.Before(starts) {
		return nil, voucherErr(CodeVoucherExpired, "Mã giảm giá chưa đến thời gian sử dụng")
	}
	if !now.Before(ends) {
		return nil, voucherErr(CodeVoucherExpired, "Mã giảm giá đã hết hạn")
	}
	if limit != nil && used >= int64(*limit) {
		return nil, voucherErr(CodeVoucherUsedUp, "Mã giảm giá đã hết lượt sử dụng")
	}
	if subtotal < minOrder {
		return nil, voucherErr(CodeVoucherMinOrder, fmt.Sprintf("Đơn hàng cần từ %s để dùng mã này, bạn cần mua thêm %s", fmtVND(minOrder), fmtVND(minOrder-subtotal)))
	}
	if phone != "" {
		var n int64
		if err := q.QueryRow(ctx, `SELECT count(*) FROM voucher_redemptions WHERE voucher_id = $1 AND phone = $2 AND released_at IS NULL`, id, phone).Scan(&n); err != nil {
			return nil, err
		}
		if n >= perPhone {
			return nil, voucherErr(CodeVoucherPhoneLimit, "Số điện thoại này đã dùng mã giảm giá này rồi")
		}
		if newOnly {
			var has bool
			if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orders WHERE customer_phone = $1 AND status <> 'CANCELLED')`, phone).Scan(&has); err != nil {
				return nil, err
			}
			if has {
				return nil, voucherErr(CodeVoucherInvalid, "Mã này chỉ dành cho khách mua lần đầu")
			}
		}
		if maxDay := auth.SettingInt(ctx, q, SettingVoucherMaxPerPhoneDay); maxDay > 0 {
			start := dayStartVN(now)
			if err := q.QueryRow(ctx,
				`SELECT count(*) FROM voucher_redemptions WHERE phone = $1 AND released_at IS NULL AND created_at >= $2 AND created_at < $3`,
				phone, start, start.Add(24*time.Hour)).Scan(&n); err != nil {
				return nil, err
			}
			if n >= maxDay {
				return nil, voucherErr(CodeVoucherDailyLimit, fmt.Sprintf("Mỗi số điện thoại chỉ dùng được %d mã giảm giá mỗi ngày. Hôm nay bạn đã dùng đủ, hẹn bạn ngày mai nhé", maxDay))
			}
		}
	}
	var disc int64
	switch kind {
	case "PERCENT":
		disc = subtotal * value / 100
		if maxDisc != nil && disc > *maxDisc {
			disc = *maxDisc
		}
	case "AMOUNT":
		disc = value
	default:
		return nil, voucherErr(CodeVoucherInvalid, "Mã giảm giá không áp dụng cho đơn đặt trên web")
	}
	if disc > subtotal {
		disc = subtotal
	}
	if disc <= 0 {
		return nil, voucherErr(CodeVoucherInvalid, "Mã giảm giá không áp dụng được cho giỏ hàng này")
	}
	return &voucherHit{ID: id, Code: code, Discount: disc}, nil
}

type voucherValidateIn struct {
	Code  string                  `json:"code"`
	Phone string                  `json:"phone"`
	Items []giftpromo.QuoteItemIn `json:"items"`
}

// handleVoucherValidate: POST /store/vouchers/validate. Không giữ lượt; tính giảm giá trên giá web hiện tại (như quote).
func (s *Service) handleVoucherValidate(w http.ResponseWriter, r *http.Request) error {
	if !s.quoteLim.hit("vch:"+clientIP(r), quoteMaxIP, quoteWindow, s.now()) {
		return tooMany("too many voucher checks, try again later")
	}
	var in voucherValidateIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	code, err := normalizeVoucherCode(in.Code)
	if err != nil {
		return err
	}
	var phone string
	if strings.TrimSpace(in.Phone) != "" {
		p, ok := customer.NormalizePhone(in.Phone)
		if !ok {
			return fieldErr("phone", "invalid Vietnamese phone number")
		}
		phone = p
	}
	items, err := giftpromo.ValidateQuoteIn(&giftpromo.QuoteIn{Items: in.Items})
	if err != nil {
		return err
	}
	ctx := r.Context()
	subtotal, err := s.webSubtotal(ctx, items)
	if err != nil {
		return err
	}
	hit, err := checkVoucher(ctx, s.pool, code, phone, subtotal, s.now(), false)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"code": hit.Code, "discount": hit.Discount, "subtotal": subtotal,
		"message": "Áp dụng mã " + hit.Code + ": giảm " + fmtVND(hit.Discount),
	})
	return nil
}

// webSubtotal tính tạm tính theo giá web hiện tại (không khóa), cùng cách với /store/cart/quote.
func (s *Service) webSubtotal(ctx context.Context, items []giftpromo.QuoteItemIn) (int64, error) {
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.UnitID
	}
	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.product_id, u.name, u.factor, u.price, u.web_price, u.compare_at_price
		   FROM product_units u JOIN products p ON p.id = u.product_id
		  WHERE u.id = ANY($1) AND u.is_sellable AND u.is_web_visible AND p.is_active AND p.is_web_visible AND NOT p.is_gift_only`, ids)
	if err != nil {
		return 0, err
	}
	units := map[int64]unitRow{}
	for rows.Next() {
		var u unitRow
		var f int32
		if err := rows.Scan(&u.id, &u.productID, &u.name, &f, &u.price, &u.webPrice, &u.compareAt); err != nil {
			rows.Close()
			return 0, err
		}
		u.factor = int64(f)
		units[u.id] = u
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	ps, err := loadPromos(ctx, s.pool, ids, false)
	if err != nil {
		return 0, err
	}
	var sum int64
	for i, it := range items {
		u, ok := units[it.UnitID]
		if !ok {
			return 0, fieldErr("items["+strconv.Itoa(i)+"].unit_id", "product unit not available")
		}
		price, _ := pickPrice(u, ps[u.id], it.Qty)
		sum += price * it.Qty
	}
	return sum, nil
}

// recordVoucher ghi lượt dùng + tăng used_count (voucher đã khóa FOR UPDATE trong checkVoucher). UNIQUE(voucher_id, order_id) chặn đếm đôi.
func recordVoucher(ctx context.Context, tx pgx.Tx, hit *voucherHit, orderID int64, phone string) error {
	tag, err := tx.Exec(ctx,
		`INSERT INTO voucher_redemptions (voucher_id, order_id, phone, amount) VALUES ($1,$2,$3,$4) ON CONFLICT (voucher_id, order_id) DO NOTHING`,
		hit.ID, orderID, phone, hit.Discount)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE vouchers SET used_count = used_count + 1 WHERE id = $1`, hit.ID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE orders SET voucher_id = $2, voucher_discount = $3 WHERE id = $1`, orderID, hit.ID, hit.Discount)
	return err
}
