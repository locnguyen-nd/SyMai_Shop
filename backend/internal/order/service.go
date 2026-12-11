// Package order: bán tại quầy (POS) — validate giá, trừ kho FEFO, ghi đơn/thanh toán/công nợ/outbox trong 1 TX.
//
// Thứ tự khóa (mọi TX tạo đơn đều theo thứ tự này nên không deadlock):
//  1. product_stock theo product_id tăng dần;
//  2. stock_batches theo (product_id, expiry_date NULLS LAST, received_at, id) — trong inventory.DeductFEFO;
//  3. customers (FOR UPDATE, chỉ khi có DEBT) — trong customer.CheckDebtLimit;
//  4. daily_counters (cuối TX, giữ lock ngắn nhất có thể).
package order

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/customer"
	"github.com/symaishop/symaishop/internal/inventory"
	"github.com/symaishop/symaishop/internal/loyalty/redeem"
	"github.com/symaishop/symaishop/internal/orderref"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/promo"
)

// Mã lỗi nghiệp vụ (openapi Problem.code).
const (
	CodeInsufficientStock = "INSUFFICIENT_STOCK"
	CodePriceChanged      = "PRICE_CHANGED"
	CodeApprovalRequired  = "APPROVAL_REQUIRED"
	CodeDebtLimit         = customer.CodeDebtLimitExceeded
)

const (
	maxLines    = 100
	maxQty      = 100_000
	maxMoney    = 100_000_000_000 // 100 tỷ VND
	maxNote     = 500
	methodCash  = "CASH"
	methodBank  = "BANK_TRANSFER"
	methodDebt  = "DEBT"
	placeholder = "TMP"
)

var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

var refRe = regexp.MustCompile(`^SM[0-9]{10}$`)

// Hook chạy trong TX ngay trước commit của đơn POS COMPLETED (điểm móc cho B-14 tích điểm...).
// Lỗi từ hook làm rollback cả đơn.
type Hook func(ctx context.Context, tx pgx.Tx, o *Order) error

// CancelHook chạy trong TX hủy đơn; lỗi làm rollback việc hủy.
type CancelHook func(ctx context.Context, tx pgx.Tx, orderID int64, customerID *int64) error

// Service chứa nghiệp vụ đơn.
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
	// AfterComplete được gọi theo thứ tự đăng ký sau khi mọi bản ghi của đơn đã ghi.
	AfterComplete []Hook
	// AfterReturn chạy trong TX trả hàng (thu hồi điểm B-14); hiện rỗng.
	AfterReturn []ReturnHook
	// AfterCancel chạy trong TX hủy đơn web (NEW/CONFIRMED/hết hạn giữ chỗ): hoàn điểm đã đổi (I-05).
	AfterCancel []CancelHook
	// Packing in phiếu soạn hàng khi đơn WEB sang CONFIRMED (B-10 AC7); nil = không in.
	Packing PackingPrinter
}

// NewService tạo Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool, now: time.Now} }

func (s *Service) today() time.Time {
	n := s.now().In(vnZone)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func fieldErr(field, msg string) *httpx.Error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

func canBypass(r auth.Role) bool { return r == auth.RoleOwner }

type unitRow struct {
	ID        int64
	ProductID int64
	UnitName  string
	Factor    int64
	Price     int64
	Sellable  bool
	Product   string
	Active    bool
}

type line struct {
	in        ItemInput
	u         unitRow
	price     int64
	gross     int64
	lineTotal int64
	allocs    []inventory.Allocation
	cogs      int64
	itemID    int64

	belowCost bool

	// dòng quà tặng tự chèn (TASK-P-01): giá 0, bỏ qua kiểm tra dưới giá vốn và giảm giá
	isGift  bool
	promoID int64
}

type discountCheck struct {
	need   bool
	maxPct int64
}

// belowCostLine mô tả dòng bán dưới vốn (đơn giá thực < giá vốn lô × factor), đơn vị bán.
type belowCostLine struct {
	Index     int   `json:"item_index"`
	UnitID    int64 `json:"unit_id"`
	UnitPrice int64 `json:"unit_price"` // đơn giá thực sau giảm (làm tròn xuống)
	UnitCost  int64 `json:"unit_cost"`  // giá vốn lô cao nhất của dòng, theo đơn vị bán
}

type approvalAudit struct {
	action   string
	approver int64
	itemIdx  int // -1: cấp đơn
	v        belowCostLine
}

// findBelowCost: dòng có đơn giá thực < giá vốn của bất kỳ lô FEFO sẽ xuất. Giảm cấp đơn phân bổ theo tỉ lệ line_total.
// Dòng giá 0 (quà tặng, BR-13) không bị chặn.
func findBelowCost(lines []*line, orderDiscount, subtotal int64) []belowCostLine {
	var out []belowCostLine
	left := orderDiscount
	for i, l := range lines {
		share := int64(0)
		if orderDiscount > 0 && subtotal > 0 {
			if i == len(lines)-1 {
				share = left
			} else {
				hi, lo := bits.Mul64(uint64(orderDiscount), uint64(l.lineTotal))
				q, _ := bits.Div64(hi, lo, uint64(subtotal))
				share = int64(q)
			}
			left -= share
		}
		if l.price == 0 {
			continue
		}
		net := l.lineTotal - share
		if net < 0 {
			net = 0
		}
		var maxCost int64
		bad := false
		for _, a := range l.allocs {
			c := a.UnitCost * l.u.Factor
			if c > maxCost {
				maxCost = c
			}
			if net < l.in.Qty*c {
				bad = true
			}
		}
		if bad {
			out = append(out, belowCostLine{Index: i, UnitID: l.u.ID, UnitPrice: net / l.in.Qty, UnitCost: maxCost})
		}
	}
	return out
}

// validate kiểm tra hình dạng input (không đụng DB).
func validate(in *PosOrderInput) error {
	var errs []httpx.FieldError
	add := func(f, m string) { errs = append(errs, httpx.FieldError{Field: f, Message: m}) }
	if len(in.Items) == 0 || len(in.Items) > maxLines {
		add("items", fmt.Sprintf("must contain 1..%d lines", maxLines))
	}
	for i, it := range in.Items {
		p := fmt.Sprintf("items[%d].", i)
		if it.UnitID <= 0 {
			add(p+"unit_id", "required")
		}
		if it.Qty < 1 || it.Qty > maxQty {
			add(p+"qty", fmt.Sprintf("must be between 1 and %d", maxQty))
		}
		if it.UnitPrice != nil && (*it.UnitPrice < 0 || *it.UnitPrice > maxMoney) {
			add(p+"unit_price", "out of range")
		}
		if it.DiscountAmount < 0 || it.DiscountAmount > maxMoney {
			add(p+"discount_amount", "out of range")
		}
	}
	if in.OrderDiscount < 0 || in.OrderDiscount > maxMoney {
		add("order_discount", "out of range")
	}
	if len(in.Payments) == 0 || len(in.Payments) > 10 {
		add("payments", "must contain 1..10 lines")
	}
	for i, p := range in.Payments {
		f := fmt.Sprintf("payments[%d].", i)
		switch p.Method {
		case methodCash, methodBank, methodDebt:
		default:
			add(f+"method", "must be CASH, BANK_TRANSFER or DEBT")
		}
		if p.Amount <= 0 || p.Amount > maxMoney {
			add(f+"amount", "must be between 1 and 100000000000")
		}
		if p.CashReceived != nil {
			if p.Method != methodCash {
				add(f+"cash_received", "only allowed for CASH")
			} else if *p.CashReceived < p.Amount || *p.CashReceived > maxMoney {
				add(f+"cash_received", "must be >= amount")
			}
		}
	}
	if in.OrderRef != "" && !refRe.MatchString(in.OrderRef) {
		add("order_ref", "must look like SM + 10 digits")
	}
	if len(in.GiftOverrides) > 20 {
		add("gift_overrides", "at most 20 entries")
	}
	seenPromo := map[int64]bool{}
	for i, ov := range in.GiftOverrides {
		f := fmt.Sprintf("gift_overrides[%d].", i)
		if ov.PromotionID <= 0 || seenPromo[ov.PromotionID] {
			add(f+"promotion_id", "required and unique")
		}
		seenPromo[ov.PromotionID] = true
		switch ov.Action {
		case "REMOVE":
		case "SWAP":
			if ov.UnitID <= 0 {
				add(f+"unit_id", "required for SWAP")
			}
			if ov.Qty < 0 || ov.Qty > maxQty {
				add(f+"qty", "out of range")
			}
		default:
			add(f+"action", "must be REMOVE or SWAP")
		}
	}
	if len(in.ApprovalTokens) > maxApprovalTokens {
		add("approval_tokens", fmt.Sprintf("at most %d tokens", maxApprovalTokens))
	}
	if strings.TrimSpace(in.VoucherCode) != "" {
		add("voucher_code", "not supported yet")
	}
	if in.PointsRedeem < 0 || in.PointsRedeem > redeem.MaxPoints {
		add("points_redeem", "must be between 0 and 10000000")
	} else if in.PointsRedeem > 0 && in.CustomerID == nil {
		add("customer_id", "required when points_redeem is used")
	}
	if len([]rune(in.Note)) > maxNote {
		add("note", "max 500 characters")
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	return nil
}

func (s *Service) loadUnits(ctx context.Context, items []ItemInput) (map[int64]unitRow, error) {
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.UnitID)
	}
	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.product_id, u.name, u.factor, u.price, u.is_sellable AND NOT p.is_gift_only, p.name, p.is_active
		   FROM product_units u JOIN products p ON p.id = u.product_id WHERE u.id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]unitRow{}
	for rows.Next() {
		var r unitRow
		if err := rows.Scan(&r.ID, &r.ProductID, &r.UnitName, &r.Factor, &r.Price, &r.Sellable, &r.Product, &r.Active); err != nil {
			return nil, err
		}
		out[r.ID] = r
	}
	return out, rows.Err()
}

// CreatePosOrder thực hiện toàn bộ luồng bán tại quầy trong 1 TX.
func (s *Service) CreatePosOrder(ctx context.Context, p auth.Principal, in PosOrderInput) (*Order, error) {
	if err := validate(&in); err != nil {
		return nil, err
	}
	units, err := s.loadUnits(ctx, in.Items)
	if err != nil {
		return nil, err
	}

	// ---- giá & tổng tiền ----
	lines := make([]*line, len(in.Items))
	var subtotal, gross, itemDisc int64
	var priceLines []map[string]any
	for i, it := range in.Items {
		u, ok := units[it.UnitID]
		if !ok || !u.Sellable || !u.Active {
			return nil, fieldErr(fmt.Sprintf("items[%d].unit_id", i), "unit not found or not sellable")
		}
		if it.UnitPrice != nil && *it.UnitPrice != u.Price {
			priceLines = append(priceLines, map[string]any{"line_index": i, "unit_id": u.ID, "reason": CodePriceChanged,
				"client_price": *it.UnitPrice, "server_price": u.Price})
		}
		l := &line{in: it, u: u, price: u.Price, gross: it.Qty * u.Price}
		if it.DiscountAmount > l.gross {
			return nil, fieldErr(fmt.Sprintf("items[%d].discount_amount", i), "exceeds line amount")
		}
		l.lineTotal = l.gross - it.DiscountAmount
		lines[i] = l
		subtotal += l.lineTotal
		gross += l.gross
		itemDisc += it.DiscountAmount
	}
	if len(priceLines) > 0 {
		first := priceLines[0]
		e := httpx.Conflict(CodePriceChanged, "Giá đã thay đổi", fmt.Sprintf("%d line(s) have a different price on the server", len(priceLines)))
		// unit_id/price (dòng đầu) giữ cho client cũ; meta.lines liệt kê mọi dòng lệch (openapi ProblemLine).
		e.Meta = map[string]any{"unit_id": first["unit_id"], "price": first["server_price"], "lines": priceLines}
		return nil, e
	}
	if in.OrderDiscount > subtotal {
		return nil, fieldErr("order_discount", "exceeds subtotal")
	}
	plan, err := redeem.Quote(ctx, s.pool, in.PointsRedeem, subtotal-in.OrderDiscount) // BR-15: sau giảm thủ công
	if err != nil {
		return nil, err
	}
	total := subtotal - in.OrderDiscount - plan.Discount
	if plan.Active() && total <= 0 {
		return nil, fieldErr("points_redeem", "must leave an amount to pay")
	}
	totalDisc := itemDisc + in.OrderDiscount

	var paid, debt, change int64
	var payTotal int64
	for _, pm := range in.Payments {
		payTotal += pm.Amount
		switch pm.Method {
		case methodDebt:
			debt += pm.Amount
		case methodCash:
			paid += pm.Amount
			if pm.CashReceived != nil {
				change += *pm.CashReceived - pm.Amount
			}
		default:
			paid += pm.Amount
		}
	}
	if payTotal != total {
		return nil, fieldErr("payments", fmt.Sprintf("sum of payments (%d) must equal total (%d)", payTotal, total))
	}
	if debt > 0 && in.CustomerID == nil {
		return nil, fieldErr("customer_id", "required for DEBT payment")
	}

	// ---- quyền giảm giá (BR: vượt max_discount_pct của thu ngân cần approval_token) ----
	// Việc từ chối (nếu thiếu token) dời vào TX để trả đủ danh sách action cần duyệt (kể cả BELOW_COST, chỉ biết sau FEFO).
	disc := discountCheck{}
	if totalDisc > 0 && !canBypass(p.Role) {
		var maxPct int64
		if err := s.pool.QueryRow(ctx, `SELECT max_discount_pct FROM users WHERE id=$1 AND is_active`, p.UserID).Scan(&maxPct); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, httpx.Forbidden("user is not active")
			}
			return nil, err
		}
		if maxPct == 0 { // chưa đặt hạn mức riêng -> dùng ngưỡng chung O-17 (settings.staff_max_discount_pct)
			maxPct = auth.SettingInt(ctx, s.pool, auth.KeyStaffMaxDiscountPct)
		}
		disc = discountCheck{need: totalDisc*100 > maxPct*gross, maxPct: maxPct}
	}

	var out *Order
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		o, err := s.createTx(ctx, tx, p, &in, lines, total, subtotal, paid, debt, change, disc, plan)
		out = o
		return err
	})
	if err != nil {
		return nil, mapErr(err, lines)
	}
	return out, nil
}

func (s *Service) withTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func mapErr(err error, lines []*line) error {
	var ise *inventory.InsufficientStockError
	if errors.As(err, &ise) {
		e := httpx.Conflict(CodeInsufficientStock, "Không đủ tồn kho", ise.Error())
		meta := map[string]any{"product_id": ise.ProductID, "requested": ise.Requested, "available": ise.Available}
		// meta.lines: mọi dòng của các sản phẩm thiếu hàng, số lượng theo đơn vị bán của dòng (openapi ProblemLine).
		avail := make(map[int64]int64, len(ise.All))
		for _, s := range ise.All {
			avail[s.ProductID] = s.Available
		}
		var pl []map[string]any
		for i, l := range lines {
			a, short := avail[l.u.ProductID]
			if !short {
				continue
			}
			reason := CodeInsufficientStock
			if a == 0 {
				reason = "OUT_OF_STOCK"
			}
			pl = append(pl, map[string]any{"line_index": i, "unit_id": l.u.ID, "reason": reason,
				"requested_qty": l.in.Qty, "available_qty": a / l.u.Factor})
		}
		meta["lines"] = pl
		e.Meta = meta
		return e
	}
	return err
}

func (s *Service) createTx(ctx context.Context, tx pgx.Tx, p auth.Principal, in *PosOrderInput, lines []*line,
	total, subtotal, paid, debt, change int64, disc discountCheck, plan redeem.Plan) (*Order, error) {
	aps := newApprovalSet(in)
	var audits []approvalAudit
	var orderApprover int64
	var reasons []string

	// 1. khóa product_stock tăng dần (trước khóa khách hàng để mọi TX cùng thứ tự). Gồm cả SP quà ứng viên và SP đổi quà.
	nReal := len(lines)
	pids := make([]int64, 0, len(lines))
	cart := make([]promo.CartLine, len(lines))
	for i, l := range lines {
		pids = append(pids, l.u.ProductID)
		cart[i] = promo.CartLine{UnitID: l.u.ID, Qty: l.in.Qty, UnitPrice: l.price, Discount: l.in.DiscountAmount}
	}
	giftPids, err := promo.GiftProductIDs(ctx, tx, "POS", cart)
	if err != nil {
		return nil, err
	}
	pids = append(pids, giftPids...)
	lockedSet := map[int64]bool{}
	for _, id := range pids {
		lockedSet[id] = true
	}
	swapUnits := map[int64]unitRow{}
	for _, ov := range in.GiftOverrides {
		if ov.Action != "SWAP" {
			continue
		}
		u, err := loadSwapUnit(ctx, tx, ov.UnitID)
		if err != nil {
			return nil, err
		}
		swapUnits[ov.UnitID] = u
		pids = append(pids, u.ProductID)
		lockedSet[u.ProductID] = true
	}
	if err := inventory.LockProducts(ctx, tx, pids); err != nil {
		return nil, err
	}
	if in.OrderRef != "" { // ref VietQR phải do chính thu ngân cấp, chưa dùng, chưa hết hạn (409 CONFLICT nếu sai)
		if err := orderref.Claim(ctx, tx, p.UserID, in.OrderRef, s.now()); err != nil {
			return nil, err
		}
	}

	// 1b. quà tặng: server tự tính (khóa promotions id tăng dần sau product_stock), áp bỏ/đổi quà có duyệt, chèn dòng giá 0.
	gres, err := promo.Apply(ctx, tx, "POS", cart, promo.WithLock(), promo.IgnoreReserved())
	if err != nil {
		return nil, err
	}
	gifts, applied, gaudits, err := s.applyGiftOverrides(ctx, tx, p, in, gres, swapUnits)
	if err != nil {
		return nil, err
	}
	for _, g := range gifts {
		if !lockedSet[g.ProductID] { // KM đổi giữa chừng so với lần dò: thử lại để giữ đúng thứ tự khóa
			return nil, httpx.Conflict(httpx.CodeConflict, "Khuyến mãi vừa thay đổi", "gift promotions changed during checkout, retry")
		}
		lines = append(lines, &line{in: ItemInput{UnitID: g.UnitID, Qty: g.Qty},
			u:     unitRow{ID: g.UnitID, ProductID: g.ProductID, UnitName: g.UnitName, Factor: g.Factor, Price: g.RetailPrice, Sellable: true, Product: g.ProductName, Active: true},
			price: 0, isGift: true, promoID: g.PromotionID})
	}
	if err := promo.Record(ctx, tx, applied); err != nil {
		return nil, err
	}
	audits = append(audits, gaudits...)
	for _, a := range gaudits {
		if a.approver != 0 {
			orderApprover = a.approver
			reasons = append(reasons, ActionGiftRemove)
		}
	}

	// 2. công nợ: khóa khách + kiểm hạn mức (BR-06)
	if debt > 0 {
		err := customer.CheckDebtLimit(ctx, tx, *in.CustomerID, debt)
		switch {
		case err == nil:
		case errors.Is(err, customer.ErrCustomerNotFound):
			return nil, fieldErr("customer_id", "customer not found")
		case errors.Is(err, customer.ErrNoPhone):
			return nil, httpx.New(422, customer.CodeCustomerNoPhone, "Khách chưa có SĐT, không được ghi nợ", "customer has no phone number")
		case errors.Is(err, customer.ErrDebtLimitExceeded):
			if !canBypass(p.Role) {
				if len(aps.tokens) == 0 {
					return nil, httpx.New(403, CodeDebtLimit, "Vượt hạn mức công nợ", "debt limit exceeded; manager approval (DEBT_OVER_LIMIT) required")
				}
				ap, ok, aerr := aps.take(ctx, tx, ActionDebtOverLimit)
				if aerr != nil {
					return nil, aerr
				}
				if !ok {
					return nil, httpx.New(403, CodeDebtLimit, "Vượt hạn mức công nợ", "debt limit exceeded and approval_token is invalid, expired or already used")
				}
				audits = append(audits, approvalAudit{action: "order.approve_debt_over_limit", approver: ap, itemIdx: -1})
				reasons = append(reasons, ActionDebtOverLimit)
				orderApprover = ap
			}
		default:
			return nil, err
		}
	}

	// 2b. đổi điểm: khóa khách + kiểm số dư (sau product_stock, trước daily_counters)
	if plan.Active() {
		if err := redeem.Reserve(ctx, tx, *in.CustomerID, plan); err != nil {
			return nil, err
		}
	}

	// 3. snapshot khách
	var cust *CustomerOut
	var custName, custPhone *string
	if in.CustomerID != nil {
		var c CustomerOut
		c.ID = *in.CustomerID
		if err := tx.QueryRow(ctx, `SELECT name, phone FROM customers WHERE id=$1`, c.ID).Scan(&c.Name, &c.Phone); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, fieldErr("customer_id", "customer not found")
			}
			return nil, err
		}
		cust, custName, custPhone = &c, &c.Name, c.Phone
	}

	var shiftID *int64
	if err := tx.QueryRow(ctx, `SELECT id FROM shifts WHERE user_id=$1 AND closed_at IS NULL ORDER BY id DESC LIMIT 1 FOR SHARE`, p.UserID).Scan(&shiftID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	payStatus := "PARTIAL"
	switch {
	case debt == 0:
		payStatus = "PAID"
	case paid == 0:
		payStatus = "UNPAID"
	}
	var note *string
	if n := strings.TrimSpace(in.Note); n != "" {
		note = &n
	}

	// 4. đơn (mã tạm; mã thật gán cuối TX để giữ lock daily_counters ngắn nhất)
	o := &Order{Channel: "POS", Status: "COMPLETED", PaymentStatus: payStatus, Fulfillment: "IN_STORE", Customer: cust,
		Subtotal: subtotal, DiscountAmount: in.OrderDiscount + plan.Discount, Total: total,
		PointsRedeemed: plan.Points, PointsDiscount: plan.Discount, PaidAmount: paid, ChangeAmount: change, Einvoice: in.Einvoice}
	var created, updated time.Time
	if err := tx.QueryRow(ctx,
		`INSERT INTO orders (code, channel, status, payment_status, fulfillment, customer_id, customer_name, customer_phone,
		                     subtotal, discount_amount, shipping_fee, total, paid_amount, note, shift_id, created_by, confirmed_at, completed_at)
		 VALUES ($1 || gen_random_uuid()::text, 'POS','COMPLETED',$2::payment_status,'IN_STORE',$3,$4,$5,$6,$7,0,$8,$9,$10,$11,$12, now(), now())
		 RETURNING id, created_at, updated_at`,
		placeholder, payStatus, in.CustomerID, custName, custPhone, subtotal, in.OrderDiscount+plan.Discount, total, paid, note, shiftID, p.UserID).
		Scan(&o.ID, &created, &updated); err != nil {
		return nil, err
	}
	o.CreatedAt, o.UpdatedAt = created.In(vnZone).Format(time.RFC3339), updated.In(vnZone).Format(time.RFC3339)
	if plan.Active() {
		if err := redeem.Record(ctx, tx, *in.CustomerID, o.ID, plan, &p.UserID); err != nil {
			return nil, err
		}
	}

	// 5. trừ kho FEFO
	reqs := make([]inventory.FEFORequest, len(lines))
	for i, l := range lines {
		reqs[i] = inventory.FEFORequest{Key: i, ProductID: l.u.ProductID, BaseQty: l.in.Qty * l.u.Factor}
	}
	allocs, err := inventory.DeductFEFO(ctx, tx, s.today(), reqs, "order", o.ID, p.UserID)
	if err != nil {
		return nil, err
	}
	var cogs int64
	for i, l := range lines {
		l.allocs = allocs[i]
		for _, a := range l.allocs {
			l.cogs += a.BaseQty * a.UnitCost
		}
		cogs += l.cogs
	}
	o.cogs = cogs

	// 5b. duyệt: giảm quá hạn mức + bán dưới giá vốn lô FEFO (BR-18/O-04). Thiếu token -> 403 (rollback toàn bộ TX).
	below := findBelowCost(lines[:nReal], in.OrderDiscount, subtotal)
	var missing []string
	if disc.need {
		if ap, ok, err := aps.take(ctx, tx, ActionDiscountOverLimit); err != nil {
			return nil, err
		} else if ok {
			audits = append(audits, approvalAudit{action: "order.approve_discount", approver: ap, itemIdx: -1})
			reasons = append(reasons, ActionDiscountOverLimit)
			orderApprover = ap
		} else {
			missing = append(missing, ActionDiscountOverLimit)
		}
	}
	if len(below) > 0 {
		reasons = append(reasons, ActionBelowCost)
		if canBypass(p.Role) {
			orderApprover = p.UserID
			for _, v := range below {
				audits = append(audits, approvalAudit{action: "order.sold_below_cost", approver: p.UserID, itemIdx: v.Index, v: v})
			}
		} else if ap, ok, err := aps.take(ctx, tx, ActionBelowCost); err != nil {
			return nil, err
		} else if ok {
			orderApprover = ap
			for _, v := range below {
				audits = append(audits, approvalAudit{action: "order.sold_below_cost", approver: ap, itemIdx: v.Index, v: v})
			}
		} else {
			missing = append(missing, ActionBelowCost)
		}
	}
	if len(missing) > 0 {
		e := httpx.New(403, CodeApprovalRequired, "Cần quản lý duyệt",
			fmt.Sprintf("approval_token required for actions: %s", strings.Join(missing, ", ")))
		meta := map[string]any{"actions": missing}
		if len(below) > 0 {
			// Giá vốn chỉ lộ cho OWNER (STAFF không được thấy unit_cost).
			if p.Role == auth.RoleOwner {
				meta["lines"] = below
			} else {
				pub := make([]map[string]any, len(below))
				for i, v := range below {
					pub[i] = map[string]any{"item_index": v.Index, "unit_id": v.UnitID, "unit_price": v.UnitPrice}
				}
				meta["lines"] = pub
			}
		}
		if disc.need {
			meta["max_discount_pct"] = disc.maxPct
		}
		e.Meta = meta
		return nil, e
	}
	for _, v := range below {
		lines[v.Index].belowCost = true
	}

	// 6. dòng đơn + lô đã xuất
	b := &pgx.Batch{}
	for _, l := range lines {
		var promoID *int64
		if l.isGift {
			promoID = &l.promoID
		}
		b.Queue(`INSERT INTO order_items (order_id, product_id, unit_id, product_name, unit_name, factor, qty, unit_price, discount_amount, line_total, cogs_amount, sold_below_cost, is_gift, promotion_id)
		         VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id`,
			o.ID, l.u.ProductID, l.u.ID, l.u.Product, l.u.UnitName, l.u.Factor, l.in.Qty, l.price, l.in.DiscountAmount, l.lineTotal, l.cogs, l.belowCost, l.isGift, promoID)
	}
	br := tx.SendBatch(ctx, b)
	for _, l := range lines {
		if err := br.QueryRow().Scan(&l.itemID); err != nil {
			_ = br.Close()
			return nil, err
		}
	}
	if err := br.Close(); err != nil {
		return nil, err
	}
	var oiIDs, bIDs, bCosts []int64
	var bQty []int32
	o.Items = make([]ItemOut, len(lines))
	for i, l := range lines {
		it := ItemOut{ID: l.itemID, ProductName: l.u.Product, UnitName: l.u.UnitName, Qty: l.in.Qty, UnitPrice: l.price,
			DiscountAmount: l.in.DiscountAmount, LineTotal: l.lineTotal, IsGift: l.isGift, Batches: make([]BatchOut, 0, len(l.allocs))}
		for _, a := range l.allocs {
			oiIDs, bIDs, bQty, bCosts = append(oiIDs, l.itemID), append(bIDs, a.BatchID), append(bQty, int32(a.BaseQty)), append(bCosts, a.UnitCost)
			var exp *string
			if a.ExpiryDate != nil {
				e := a.ExpiryDate.Format("2006-01-02")
				exp = &e
			}
			it.Batches = append(it.Batches, BatchOut{BatchCode: a.BatchCode, ExpiryDate: exp, BaseQty: a.BaseQty})
		}
		o.Items[i] = it
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO order_item_batches (order_item_id, batch_id, base_qty, unit_cost)
		 SELECT * FROM unnest($1::bigint[], $2::bigint[], $3::int[], $4::bigint[])`, oiIDs, bIDs, bQty, bCosts); err != nil {
		return nil, err
	}

	// 7. thanh toán + công nợ
	pb := &pgx.Batch{}
	for _, pm := range in.Payments {
		var recv, chg *int64
		if pm.Method == methodCash {
			r := pm.Amount
			if pm.CashReceived != nil {
				r = *pm.CashReceived
			}
			c := r - pm.Amount
			recv, chg = &r, &c
		}
		pb.Queue(`INSERT INTO payments (order_id, customer_id, method, amount, cash_received, change_amount, shift_id, created_by)
		          VALUES ($1,$2,$3::payment_method,$4,$5,$6,$7,$8)`,
			o.ID, in.CustomerID, pm.Method, pm.Amount, recv, chg, shiftID, p.UserID)
		o.Payments = append(o.Payments, PaymentOut{Method: pm.Method, Amount: pm.Amount})
	}
	pr := tx.SendBatch(ctx, pb)
	for range in.Payments {
		if _, err := pr.Exec(); err != nil {
			_ = pr.Close()
			return nil, err
		}
	}
	if err := pr.Close(); err != nil {
		return nil, err
	}
	if debt > 0 {
		if _, err := customer.AddDebt(ctx, tx, *in.CustomerID, o.ID, debt, p.UserID, "POS order"); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO order_status_history (order_id, from_status, to_status, changed_by, note) VALUES ($1,NULL,'COMPLETED',$2,'POS checkout')`,
		o.ID, p.UserID); err != nil {
		return nil, err
	}

	// 8. mã đơn (BR-08) + giá vốn
	if in.OrderRef != "" {
		o.Code = in.OrderRef // mã đã cấp từ bộ đếm lúc sinh QR
	} else {
		code, err := orderref.NextCode(ctx, tx, s.today())
		if err != nil {
			return nil, err
		}
		o.Code = code
	}
	var approvedBy *int64
	var reason *string
	if orderApprover != 0 {
		r := strings.Join(reasons, ",")
		approvedBy, reason = &orderApprover, &r
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET code=$2, cogs_amount=$3, approved_by=$4, approval_reason=$5 WHERE id=$1`,
		o.ID, o.Code, cogs, approvedBy, reason); err != nil {
		return nil, err
	}
	if in.OrderRef != "" {
		if _, err := orderref.Attach(ctx, tx, o.ID, o.Code); err != nil {
			return nil, err
		}
	}
	for _, a := range audits {
		after := map[string]any{"order_id": o.ID, "order_code": o.Code, "approved_by": a.approver, "seller_id": p.UserID}
		var entityType string
		var entityID int64
		if a.itemIdx >= 0 {
			entityType, entityID = "order_item", lines[a.itemIdx].itemID
			after["item_index"], after["unit_price"], after["unit_cost"] = a.itemIdx, a.v.UnitPrice, a.v.UnitCost
		} else {
			entityType, entityID = "order", o.ID
		}
		ab, _ := json.Marshal(after)
		if _, err := tx.Exec(ctx,
			`INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after) VALUES ($1,$2,$3,$4,$5)`,
			a.approver, a.action, entityType, entityID, ab); err != nil {
			return nil, err
		}
	}

	// 9. outbox (worker xử lý sau, không gọi HTTP ngoài trong request)
	payload, _ := json.Marshal(map[string]any{"order_id": o.ID, "code": o.Code, "channel": "POS", "total": total, "customer_id": in.CustomerID})
	if _, err := tx.Exec(ctx,
		`INSERT INTO outbox_events (event_type, channel, payload) VALUES ('order.created','sse',$1)`, payload); err != nil {
		return nil, err
	}
	for _, h := range s.AfterComplete {
		if err := h(ctx, tx, o); err != nil {
			return nil, err
		}
	}
	return o, nil
}
