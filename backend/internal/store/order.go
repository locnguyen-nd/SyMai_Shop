package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/customer"
	"github.com/symaishop/symaishop/internal/inventory"
	"github.com/symaishop/symaishop/internal/loyalty/redeem"
	"github.com/symaishop/symaishop/internal/orderref"
	"github.com/symaishop/symaishop/internal/payment/vietqr"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	giftpromo "github.com/symaishop/symaishop/internal/promo"
)

// Mã lỗi.
const (
	CodeOutOfStock = "OUT_OF_STOCK"
	CodeCaptcha    = "CAPTCHA_FAILED"
)

// OrderItemInput là 1 dòng của StoreOrderInput.
type OrderItemInput struct {
	UnitID int64 `json:"unit_id"`
	Qty    int64 `json:"qty"`
}

// OrderInput là openapi StoreOrderInput. Không có trường phí ship (BR-25): gửi shipping_fee -> 422 (trường lạ).
type OrderInput struct {
	TurnstileToken string            `json:"turnstile_token"`
	Name           string            `json:"name"`
	Phone          string            `json:"phone"`
	Fulfillment    string            `json:"fulfillment"`
	Address        string            `json:"address"`
	PaymentMethod  string            `json:"payment_method"`
	Items          []OrderItemInput  `json:"items"`
	Note           string            `json:"note"`
	VoucherCode    string            `json:"voucher_code"`
	PointsRedeem   int64             `json:"points_redeem"`
	RedeemToken    string            `json:"redeem_token"`
	UTM            map[string]string `json:"utm"`
	// Einvoice: khách yêu cầu xuất hóa đơn (công ty/cá nhân có MST). Thiếu thông tin = "Bán cho người tiêu dùng".
	Einvoice *EinvoiceReq `json:"einvoice"`
}

// EinvoiceReq là yêu cầu xuất hóa đơn điện tử kèm đơn web.
type EinvoiceReq struct {
	Wanted    bool   `json:"wanted"`
	BuyerName string `json:"buyer_name"`
	TaxCode   string `json:"tax_code"`
	Address   string `json:"address"`
	Email     string `json:"email"`
}

var taxCodeRe = regexp.MustCompile(`^(\d{10}|\d{13})$`)

// OrderCreated là response 201.
type OrderCreated struct {
	Code          string           `json:"code"`
	Total         int64            `json:"total"`
	Status        string           `json:"status"`
	VietQR        *vietqr.Response `json:"vietqr"`
	ZaloLink      string           `json:"zalo_link,omitempty"`
	MessengerLink string           `json:"messenger_link,omitempty"`
}

type orderLine struct {
	idx   int
	in    OrderItemInput
	unit  unitRow
	pname string
	price int64
	promo *promo
}

var utmKeys = map[string]bool{"utm_source": true, "utm_medium": true, "utm_campaign": true, "utm_term": true, "utm_content": true, "ref": true}

func cleanUTM(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		if utmKeys[k] && v != "" {
			if len(v) > 100 {
				v = v[:100]
			}
			out[k] = v
		}
	}
	return out
}

func (s *Service) validateOrder(in *OrderInput) (string, []OrderItemInput, error) {
	var errs []httpx.FieldError
	bad := func(f, m string) { errs = append(errs, httpx.FieldError{Field: f, Message: m}) }
	in.Name, in.Address, in.Note = strings.TrimSpace(in.Name), strings.TrimSpace(in.Address), strings.TrimSpace(in.Note)
	if n := len([]rune(in.Name)); n < 1 || n > 100 {
		bad("name", "required, max 100 characters")
	}
	phone, ok := customer.NormalizePhone(in.Phone)
	if !ok {
		bad("phone", "invalid Vietnamese phone number")
	}
	switch in.Fulfillment {
	case "DELIVERY":
		if in.Address == "" {
			bad("address", "required when fulfillment is DELIVERY")
		}
	case "PICKUP":
	default:
		bad("fulfillment", "must be DELIVERY or PICKUP")
	}
	if e := in.Einvoice; e != nil && e.Wanted {
		if t := strings.TrimSpace(e.TaxCode); t != "" && !taxCodeRe.MatchString(t) {
			bad("einvoice.tax_code", "must be 10 or 13 digits")
		}
		if len([]rune(e.BuyerName)) > 200 || len([]rune(e.Address)) > 300 || len(e.Email) > 120 {
			bad("einvoice", "buyer info too long")
		}
	}
	if len([]rune(in.Address)) > 300 {
		bad("address", "max 300 characters")
	}
	if in.PaymentMethod != "COD" && in.PaymentMethod != "BANK_TRANSFER" {
		bad("payment_method", "must be COD or BANK_TRANSFER")
	}
	if len([]rune(in.Note)) > 500 {
		bad("note", "max 500 characters")
	}
	if in.VoucherCode != "" {
		if c, err := normalizeVoucherCode(in.VoucherCode); err != nil {
			var he *httpx.Error
			if errors.As(err, &he) && len(he.Errors) > 0 {
				bad("voucher_code", he.Errors[0].Message)
			} else {
				return "", nil, err
			}
		} else {
			in.VoucherCode = c
		}
	}
	if in.PointsRedeem < 0 || in.PointsRedeem > redeem.MaxPoints {
		bad("points_redeem", "must be between 0 and 10000000")
	} else if in.PointsRedeem > 0 {
		if cid, ok := s.VerifyRedeemToken(in.RedeemToken); !ok || cid <= 0 {
			bad("redeem_token", "required, valid and not expired when points_redeem is used")
		}
	}
	if len(in.Items) < 1 || len(in.Items) > 50 {
		bad("items", "1..50 items required")
	}
	merged := make([]OrderItemInput, 0, len(in.Items))
	pos := map[int64]int{}
	for i, it := range in.Items {
		f := fmt.Sprintf("items[%d]", i)
		if it.UnitID <= 0 {
			bad(f+".unit_id", "required")
		}
		if it.Qty < 1 || it.Qty > 99 {
			bad(f+".qty", "must be 1..99")
		}
		if j, dup := pos[it.UnitID]; dup {
			merged[j].Qty += it.Qty
			if merged[j].Qty > 99 {
				bad(f+".qty", "total per unit must be <= 99")
			}
			continue
		}
		pos[it.UnitID] = len(merged)
		merged = append(merged, it)
	}
	if len(errs) > 0 {
		return "", nil, httpx.Validation(errs...)
	}
	return phone, merged, nil
}

func (s *Service) verifyTurnstile(ctx context.Context, token, ip string) error {
	if s.cfg.TurnstileSecret == "" {
		if s.cfg.Production {
			return httpx.New(http.StatusServiceUnavailable, httpx.CodeInternal, "Chưa cấu hình xác thực chống bot", "turnstile secret is not configured")
		}
		return nil // dev/test: bỏ qua
	}
	if strings.TrimSpace(token) == "" {
		return fieldErr("turnstile_token", "required")
	}
	form := url.Values{"secret": {s.cfg.TurnstileSecret}, "response": {token}}
	if ip != "" {
		form.Set("remoteip", ip)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.TurnstileURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.cfg.HTTP.Do(req)
	if err != nil {
		return httpx.New(http.StatusServiceUnavailable, httpx.CodeInternal, "Không xác thực được chống bot", "turnstile unreachable")
	}
	defer resp.Body.Close()
	var out struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil || !out.Success {
		return httpx.New(http.StatusUnprocessableEntity, CodeCaptcha, "Xác thực chống bot thất bại", "turnstile verification failed")
	}
	return nil
}

func (s *Service) handleCreateOrder(w http.ResponseWriter, r *http.Request) error {
	var in OrderInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	phone, items, err := s.validateOrder(&in)
	if err != nil {
		return err
	}
	ip := clientIP(r)
	ctx := r.Context()
	if err := s.verifyTurnstile(ctx, in.TurnstileToken, ip); err != nil {
		return err
	}
	var bank *vietqr.BankInfo
	if b, err := vietqr.LoadBank(ctx, s.pool); err == nil {
		bank = &b
	} else if in.PaymentMethod == "BANK_TRANSFER" {
		return err // 503 BANK_NOT_CONFIGURED: không nhận đơn CK khi chưa có tài khoản
	}

	var created *OrderCreated
	var expires time.Time
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		c, exp, err := s.createTx(ctx, tx, &in, phone, items, ip)
		created, expires = c, exp
		return err
	})
	if err != nil {
		return err
	}
	if bank != nil {
		if qr, err := buildQR(*bank, created.Code, created.Total, expires); err == nil {
			created.VietQR = qr
		} else if in.PaymentMethod == "BANK_TRANSFER" {
			s.log.WarnContext(ctx, "store order: vietqr build failed", "order", created.Code, "err", err)
		}
	}
	created.ZaloLink = s.settingString(ctx, "shop_zalo_url")
	if m := s.settingString(ctx, "shop_messenger_url"); m != "" {
		created.MessengerLink = m + "?ref=order_" + created.Code
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusCreated, created)
	return nil
}

func buildQR(b vietqr.BankInfo, code string, amount int64, exp time.Time) (*vietqr.Response, error) {
	if amount < vietqr.MinAmount {
		return nil, errors.New("amount below QR minimum")
	}
	payload, err := vietqr.Build(vietqr.Params{BankBIN: b.BIN, AccountNo: b.AccountNo, Amount: amount, Purpose: code})
	if err != nil {
		return nil, err
	}
	img := "https://img.vietqr.io/image/" + b.BIN + "-" + b.AccountNo + "-compact2.png?amount=" + strconv.FormatInt(amount, 10) + "&addInfo=" + url.QueryEscape(code)
	return &vietqr.Response{Ref: code, ExpiresAt: exp.UTC(), Payload: payload, ImageURL: img, BankBIN: b.BIN, AccountNo: b.AccountNo,
		AccountName: b.AccountName, Amount: amount, Content: code}, nil
}

// createTx thứ tự khóa: advisory(phone, ip) -> product_stock (id tăng dần, gồm cả SP quà) -> promotion_items (id tăng dần)
// -> promotions (quà, id tăng dần) -> customers -> daily_counters. Đặt hàng web chỉ giữ chỗ (qty_reserved), không đổi qty_on_hand (AC6).
// zaloPaidWaitSeconds đọc cài đặt zalo_paid_wait_seconds (mặc định 30, 0..600).
func zaloPaidWaitSeconds(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) int {
	var raw []byte
	if err := q.QueryRow(ctx, `SELECT value FROM settings WHERE key='zalo_paid_wait_seconds'`).Scan(&raw); err != nil {
		return 30
	}
	var n float64
	if json.Unmarshal(raw, &n) != nil || n < 0 || n > 600 {
		return 30
	}
	return int(n)
}

func (s *Service) createTx(ctx context.Context, tx pgx.Tx, in *OrderInput, phone string, items []OrderItemInput, ip string) (*OrderCreated, time.Time, error) {
	now := s.now()
	// 0. rate limit chính xác theo SĐT (khóa advisory) và IP
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "store.phone:"+phone); err != nil {
		return nil, time.Time{}, err
	}
	var ipArg *string
	if ip != "" {
		ipArg = &ip
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "store.ip:"+ip); err != nil {
			return nil, time.Time{}, err
		}
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM orders WHERE channel='WEB' AND customer_phone=$1 AND created_at > $2`, phone, now.Add(-time.Hour)).Scan(&n); err != nil {
		return nil, time.Time{}, err
	}
	if n >= s.cfg.OrderLimitPhone {
		return nil, time.Time{}, tooMany("too many orders for this phone number, try again later")
	}
	if ipArg != nil {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM orders WHERE channel='WEB' AND client_ip=$1::inet AND created_at > $2`, ip, now.Add(-time.Hour)).Scan(&n); err != nil {
			return nil, time.Time{}, err
		}
		if n >= s.cfg.OrderLimitIP {
			return nil, time.Time{}, tooMany("too many orders from this address, try again later")
		}
	}

	// 1. đơn vị bán
	uids := make([]int64, len(items))
	for i, it := range items {
		uids[i] = it.UnitID
	}
	rows, err := tx.Query(ctx,
		`SELECT u.id, u.product_id, u.name, u.factor, u.price, u.web_price, u.compare_at_price, p.name
		   FROM product_units u JOIN products p ON p.id = u.product_id
		  WHERE u.id = ANY($1) AND u.is_sellable AND u.is_web_visible AND p.is_active AND p.is_web_visible AND NOT p.is_gift_only`, uids)
	if err != nil {
		return nil, time.Time{}, err
	}
	units := map[int64]*orderLine{}
	for rows.Next() {
		var l orderLine
		var f int32
		if err := rows.Scan(&l.unit.id, &l.unit.productID, &l.unit.name, &f, &l.unit.price, &l.unit.webPrice, &l.unit.compareAt, &l.pname); err != nil {
			rows.Close()
			return nil, time.Time{}, err
		}
		l.unit.factor = int64(f)
		units[l.unit.id] = &l
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, time.Time{}, err
	}
	var errs []httpx.FieldError
	lines := make([]*orderLine, len(items))
	for i, it := range items {
		l, ok := units[it.UnitID]
		if !ok {
			errs = append(errs, httpx.FieldError{Field: fmt.Sprintf("items[%d].unit_id", i), Message: "product unit not available"})
			continue
		}
		cp := *l
		cp.idx, cp.in = i, it
		lines[i] = &cp
	}
	if len(errs) > 0 {
		return nil, time.Time{}, httpx.Validation(errs...)
	}

	// 2. khóa product_stock tăng dần, kiểm tồn khả dụng = lô còn hạn không khóa − đã giữ chỗ (BR-03)
	need := map[int64]int64{}
	var pids []int64
	for _, l := range lines {
		if _, ok := need[l.unit.productID]; !ok {
			pids = append(pids, l.unit.productID)
		}
		need[l.unit.productID] += l.in.Qty * l.unit.factor
	}
	// sản phẩm quà ứng viên (giá tạm tính không khóa) cũng phải khóa product_stock trước, đúng thứ tự id
	pre, err := loadPromos(ctx, tx, uids, false)
	if err != nil {
		return nil, time.Time{}, err
	}
	preCart := make([]giftpromo.CartLine, len(lines))
	for i, l := range lines {
		pr, _ := pickPrice(l.unit, pre[l.unit.id], l.in.Qty)
		preCart[i] = giftpromo.CartLine{UnitID: l.unit.id, Qty: l.in.Qty, UnitPrice: pr}
	}
	giftPids, err := giftpromo.GiftProductIDs(ctx, tx, "WEB", preCart)
	if err != nil {
		return nil, time.Time{}, err
	}
	locked := map[int64]bool{}
	for _, id := range pids {
		locked[id] = true
	}
	for _, id := range giftPids {
		if !locked[id] {
			locked[id] = true
			pids = append(pids, id)
		}
	}
	sort.Slice(pids, func(i, j int) bool { return pids[i] < pids[j] })
	if err := inventory.LockProducts(ctx, tx, pids); err != nil {
		return nil, time.Time{}, err
	}
	avail := map[int64]int64{}
	rows, err = tx.Query(ctx, stockSQL, pids)
	if err != nil {
		return nil, time.Time{}, err
	}
	for rows.Next() {
		var id, a int64
		var nearest *time.Time
		if err := rows.Scan(&id, &a, &nearest); err != nil {
			rows.Close()
			return nil, time.Time{}, err
		}
		avail[id] = a
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, time.Time{}, err
	}
	short := map[int64]bool{}
	for pid, nd := range need {
		if avail[pid] < nd {
			short[pid] = true
		}
	}
	if len(short) > 0 {
		var pl []map[string]any
		for _, l := range lines {
			if !short[l.unit.productID] {
				continue
			}
			a := max(avail[l.unit.productID], 0)
			reason := "INSUFFICIENT_STOCK"
			if a < l.unit.factor {
				reason = CodeOutOfStock
			}
			pl = append(pl, map[string]any{"line_index": l.idx, "unit_id": l.unit.id, "reason": reason,
				"requested_qty": l.in.Qty, "available_qty": a / l.unit.factor})
		}
		e := httpx.Conflict(CodeOutOfStock, "Hết hàng hoặc không đủ số lượng", "one or more items are out of stock")
		e.Meta = map[string]any{"lines": pl}
		return nil, time.Time{}, e
	}

	// 3. giá tính lại ở server (BR-10); khóa promotion_items; tăng sold_qty flash (BR-12)
	ps, err := loadPromos(ctx, tx, uids, true)
	if err != nil {
		return nil, time.Time{}, err
	}
	var subtotal int64
	for _, l := range lines {
		l.price, l.promo = pickPrice(l.unit, ps[l.unit.id], l.in.Qty)
		subtotal += l.price * l.in.Qty
		if l.promo != nil && l.promo.typ == "FLASH_SALE" {
			if _, err := tx.Exec(ctx, `UPDATE promotion_items SET sold_qty = sold_qty + $2 WHERE id = $1`, l.promo.itemID, l.in.Qty); err != nil {
				return nil, time.Time{}, err
			}
		}
	}

	// 3b. quà tặng (TASK-P-01): server tự tính, khóa promotions (id tăng dần) sau product_stock và promotion_items
	cart := make([]giftpromo.CartLine, len(lines))
	for i, l := range lines {
		cart[i] = giftpromo.CartLine{UnitID: l.unit.id, Qty: l.in.Qty, UnitPrice: l.price}
	}
	gres, err := giftpromo.Apply(ctx, tx, "WEB", cart, giftpromo.WithLock())
	if err != nil {
		return nil, time.Time{}, err
	}
	for _, g := range gres.Gifts {
		if !locked[g.ProductID] { // KM đổi giữa chừng so với lần dò: yêu cầu thử lại để giữ đúng thứ tự khóa
			return nil, time.Time{}, httpx.Conflict(httpx.CodeConflict, "Khuyến mãi vừa thay đổi", "gift promotions changed during checkout, retry")
		}
		need[g.ProductID] += g.Qty * g.Factor
	}
	if err := giftpromo.Record(ctx, tx, gres.Applied); err != nil {
		return nil, time.Time{}, err
	}

	// 4. khách theo SĐT chuẩn hóa
	var custID int64
	err = tx.QueryRow(ctx, `SELECT id FROM customers WHERE phone = $1`, phone).Scan(&custID)
	if errors.Is(err, pgx.ErrNoRows) {
		var addr *string
		if in.Address != "" {
			addr = &in.Address
		}
		err = tx.QueryRow(ctx,
			`INSERT INTO customers (phone, name, address) VALUES ($1,$2,$3)
			 ON CONFLICT (phone) DO UPDATE SET updated_at = now() RETURNING id`, phone, in.Name, addr).Scan(&custID)
	}
	if err != nil {
		return nil, time.Time{}, err
	}

	// 4b. đổi điểm (I-03): token phải thuộc đúng khách theo SĐT; khóa khách + kiểm số dư trước daily_counters
	var plan redeem.Plan
	if in.PointsRedeem > 0 {
		if tokCID, ok := s.VerifyRedeemToken(in.RedeemToken); !ok || tokCID != custID {
			return nil, time.Time{}, fieldErr("redeem_token", "does not match this phone number")
		}
		if !s.webRedeemEnabled(ctx, tx) {
			return nil, time.Time{}, fieldErr("points_redeem", "points redemption on web is disabled")
		}
		if plan, err = redeem.Quote(ctx, tx, in.PointsRedeem, subtotal); err != nil {
			return nil, time.Time{}, err
		}
		if plan.Discount >= subtotal {
			return nil, time.Time{}, fieldErr("points_redeem", "must leave an amount to pay")
		}
		if err := redeem.Reserve(ctx, tx, custID, plan); err != nil {
			return nil, time.Time{}, err
		}
	}
	// 4c. voucher (1 mã/đơn): kiểm lại + khóa dòng voucher trong TX (sau customers, trước daily_counters); SĐT đã bị khóa advisory nên đếm lượt/ngày không đua
	var vhit *voucherHit
	if in.VoucherCode != "" {
		if vhit, err = checkVoucher(ctx, tx, in.VoucherCode, phone, subtotal, now, true); err != nil {
			return nil, time.Time{}, err
		}
		if plan.Active() && plan.Discount >= subtotal-vhit.Discount {
			return nil, time.Time{}, fieldErr("points_redeem", "must leave an amount to pay")
		}
	}
	var vdisc int64
	if vhit != nil {
		vdisc = vhit.Discount
	}
	total := subtotal - vdisc - plan.Discount

	// 5. đơn + dòng (shipping_fee luôn 0: BR-25)
	code, err := orderref.NextCode(ctx, tx, orderref.Day(now))
	if err != nil {
		return nil, time.Time{}, err
	}
	var addr, note *string
	if in.Address != "" {
		addr = &in.Address
	}
	if in.Note != "" {
		note = &in.Note
	}
	var orderID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO orders (code, channel, status, payment_status, fulfillment, customer_id, customer_name, customer_phone, shipping_address,
		                     subtotal, discount_amount, shipping_fee, total, note, client_ip, created_at, updated_at)
		 VALUES ($1,'WEB','NEW','UNPAID',$2::fulfillment_type,$3,$4,$5,$6,$7,$11,0,$12,$8,$9::inet,$10,$10) RETURNING id`,
		code, in.Fulfillment, custID, in.Name, phone, addr, subtotal, note, ipArg, now, plan.Discount+vdisc, total).Scan(&orderID); err != nil {
		return nil, time.Time{}, err
	}
	if e := in.Einvoice; e != nil && e.Wanted {
		bj, _ := json.Marshal(map[string]string{"name": strings.TrimSpace(e.BuyerName), "tax_code": strings.TrimSpace(e.TaxCode),
			"address": strings.TrimSpace(e.Address), "email": strings.TrimSpace(e.Email)})
		if _, err := tx.Exec(ctx, `UPDATE orders SET einvoice_wanted=true, einvoice_buyer=$2 WHERE id=$1`, orderID, bj); err != nil {
			return nil, time.Time{}, err
		}
	}
	if vhit != nil {
		if err := recordVoucher(ctx, tx, vhit, orderID, phone); err != nil {
			return nil, time.Time{}, err
		}
	}
	if plan.Active() {
		if err := redeem.Record(ctx, tx, custID, orderID, plan, nil); err != nil {
			return nil, time.Time{}, err
		}
	}
	for _, l := range lines {
		var promoID *int64
		if l.promo != nil {
			promoID = &l.promo.promoID
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO order_items (order_id, product_id, unit_id, product_name, unit_name, factor, qty, unit_price, discount_amount, line_total, promotion_id)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,0,$9,$10)`,
			orderID, l.unit.productID, l.unit.id, l.pname, l.unit.name, l.unit.factor, l.in.Qty, l.price, l.price*l.in.Qty, promoID); err != nil {
			return nil, time.Time{}, err
		}
	}

	for _, g := range gres.Gifts {
		if _, err := tx.Exec(ctx,
			`INSERT INTO order_items (order_id, product_id, unit_id, product_name, unit_name, factor, qty, unit_price, discount_amount, line_total, promotion_id, is_gift)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,0,0,0,$8,true)`,
			orderID, g.ProductID, g.UnitID, g.ProductName, g.UnitName, g.Factor, g.Qty, g.PromotionID); err != nil {
			return nil, time.Time{}, err
		}
	}

	// 6. reservation (không đổi qty_on_hand)
	hours := auth.SettingInt(ctx, tx, "reservation_hours")
	if hours <= 0 {
		hours = 24
	}
	expires := now.Add(time.Duration(hours) * time.Hour)
	for _, pid := range pids {
		if need[pid] <= 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO stock_reservations (order_id, product_id, base_qty, expires_at) VALUES ($1,$2,$3,$4)`, orderID, pid, need[pid], expires); err != nil {
			return nil, time.Time{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE product_stock SET qty_reserved = qty_reserved + $2, updated_at = now() WHERE product_id = $1`, pid, need[pid]); err != nil {
			return nil, time.Time{}, err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, to_status, note) VALUES ($1,'NEW','web order')`, orderID); err != nil {
		return nil, time.Time{}, err
	}

	// 7. outbox order.created: 1 dòng mỗi kênh (I-02 xử lý/fan-out sau). Payload không chứa SĐT/địa chỉ.
	payload, _ := json.Marshal(map[string]any{"order_id": orderID, "code": code, "total": total, "item_count": len(lines) + len(gres.Gifts),
		"fulfillment": in.Fulfillment, "payment_method": in.PaymentMethod, "utm": cleanUTM(in.UTM)})
	// Đơn CK: hoãn tin Zalo/WebPush vài chục giây để nếu tiền về kịp thì chỉ gửi 1 tin "ĐƠN MỚI – ĐÃ THANH TOÁN" (SSE/chuông POS vẫn tức thì).
	delay := 0
	if in.PaymentMethod == "BANK_TRANSFER" {
		delay = zaloPaidWaitSeconds(ctx, tx)
	}
	for _, ch := range []string{"zalo_bot", "webpush", "sse"} {
		d := 0
		if ch != "sse" {
			d = delay
		}
		if _, err := tx.Exec(ctx, `INSERT INTO outbox_events (event_type, channel, payload, next_attempt_at) VALUES ('order.created',$1,$2::jsonb, now() + ($3::int * interval '1 second'))`, ch, payload, d); err != nil {
			return nil, time.Time{}, err
		}
	}
	return &OrderCreated{Code: code, Total: total, Status: "NEW"}, expires, nil
}

// webRedeemEnabled đọc cờ feature_flags.web_redeem trong TX (chưa đặt = tắt).
func (s *Service) webRedeemEnabled(ctx context.Context, tx pgx.Tx) bool {
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT value FROM settings WHERE key = 'feature_flags'`).Scan(&raw); err != nil {
		return false
	}
	var m map[string]bool
	return json.Unmarshal(raw, &m) == nil && m["web_redeem"]
}

// ---- tra cứu đơn ----

var last4Re = regexp.MustCompile(`^[0-9]{4}$`)

const (
	lookupWindow  = 15 * time.Minute
	lookupMaxIP   = 10
	lookupMaxCode = 5
)

func (s *Service) handleLookup(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	code := strings.ToUpper(strings.TrimSpace(q.Get("code")))
	last4 := q.Get("phone_last4")
	var errs []httpx.FieldError
	if code == "" || len(code) > 30 {
		errs = append(errs, httpx.FieldError{Field: "code", Message: "required"})
	}
	if !last4Re.MatchString(last4) {
		errs = append(errs, httpx.FieldError{Field: "phone_last4", Message: "must be 4 digits"})
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	now := s.now()
	ipKey, codeKey := "ip:"+clientIP(r), "code:"+code
	if s.lookupLim.blocked(ipKey, lookupMaxIP, lookupWindow, now) || s.lookupLim.blocked(codeKey, lookupMaxCode, lookupWindow, now) {
		return tooMany("too many failed lookups, try again later")
	}
	ctx := r.Context()
	var (
		id                   int64
		status, pay, ful     string
		total, paid          int64
		createdAt, updatedAt time.Time
	)
	err := s.pool.QueryRow(ctx,
		`SELECT id, status::text, payment_status::text, fulfillment::text, total, paid_amount, created_at, updated_at
		   FROM orders WHERE code = $1 AND channel = 'WEB' AND right(customer_phone, 4) = $2`, code, last4).
		Scan(&id, &status, &pay, &ful, &total, &paid, &createdAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		s.lookupLim.add(ipKey, lookupWindow, now)
		s.lookupLim.add(codeKey, lookupWindow, now)
		return httpx.NotFound("order not found")
	}
	if err != nil {
		return err
	}
	rows, err := s.pool.Query(ctx, `SELECT product_name, unit_name, qty, unit_price, line_total, is_gift FROM order_items WHERE order_id = $1 ORDER BY id`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	type item struct {
		ProductName string `json:"product_name"`
		UnitName    string `json:"unit_name"`
		Qty         int64  `json:"qty"`
		UnitPrice   int64  `json:"unit_price"`
		LineTotal   int64  `json:"line_total"`
		IsGift      bool   `json:"is_gift"`
	}
	items := []item{}
	for rows.Next() {
		var it item
		var qty int32
		if err := rows.Scan(&it.ProductName, &it.UnitName, &qty, &it.UnitPrice, &it.LineTotal, &it.IsGift); err != nil {
			return err
		}
		it.Qty = int64(qty)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Hóa đơn điện tử hiện hành (nếu có): khách chỉ thấy số, ký hiệu, link tra cứu.
	var einv map[string]any
	var est, eser, eno, eurl *string
	var wanted bool
	_ = s.pool.QueryRow(ctx, `SELECT einvoice_wanted FROM orders WHERE id=$1`, id).Scan(&wanted)
	if err := s.pool.QueryRow(ctx,
		`SELECT status::text, series, invoice_no, lookup_url FROM einvoices
		  WHERE order_id=$1 AND kind::text IN ('ISSUE','REPLACE') AND status::text NOT IN ('CANCELLED','SKIPPED')
		  ORDER BY (status::text='ISSUED') DESC, id DESC LIMIT 1`, id).Scan(&est, &eser, &eno, &eurl); err == nil && est != nil {
		einv = map[string]any{"status": *est, "series": eser, "invoice_no": eno, "lookup_url": eurl}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"code": code, "status": status, "payment_status": pay, "fulfillment": ful, "total": total, "paid_amount": paid,
		"created_at": createdAt.UTC(), "updated_at": updatedAt.UTC(), "items": items,
		"einvoice_requested": wanted, "einvoice": einv,
	})
	return nil
}
