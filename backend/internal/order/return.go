package order

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/customer"
	"github.com/symaishop/symaishop/internal/inventory"
	"github.com/symaishop/symaishop/internal/orderref"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/promo"
)

// Hành động duyệt trả quá hạn (openapi /auth/verify-pin).
const ActionReturnOverWindow = "RETURN_OVER_WINDOW"

// Mã lỗi nghiệp vụ trả hàng.
const (
	CodeReturnExceeds     = "RETURN_QTY_EXCEEDED"
	CodeOrderNotReturable = "ORDER_NOT_RETURNABLE"
	codeNoOpenShift       = "NO_OPEN_SHIFT" // trùng shift.CodeNoOpenShift (không import shift để tránh vòng phụ thuộc)
	maxReturnLines        = 100
)

// ReturnItemInput là một dòng trả (qty theo đơn vị bán của dòng đơn).
type ReturnItemInput struct {
	OrderItemID int64 `json:"order_item_id"`
	Qty         int64 `json:"qty"`
}

// ReturnInput là body POST /orders/{id}/returns.
type ReturnInput struct {
	Items         []ReturnItemInput `json:"items"`
	RefundMethod  string            `json:"refund_method"`
	Reason        string            `json:"reason"`
	ApprovalToken string            `json:"approval_token"`
	// GiftNotReturned: id dòng quà khách không trả; giá bán lẻ của quà bị trừ vào tiền hoàn (TASK-P-01).
	GiftNotReturned []int64 `json:"gift_not_returned"`
}

// ReturnItemOut là dòng của phiếu trả. Không có giá vốn.
type ReturnItemOut struct {
	OrderItemID  int64 `json:"order_item_id"`
	Qty          int64 `json:"qty"`
	RefundAmount int64 `json:"refund_amount"`
}

// OrderReturn là response (openapi OrderReturn).
type OrderReturn struct {
	ID             int64           `json:"id"`
	Code           string          `json:"code"`
	OrderID        int64           `json:"order_id"`
	RefundMethod   string          `json:"refund_method"`
	RefundAmount   int64           `json:"refund_amount"`
	PointsReversed int64           `json:"points_reversed"`
	GiftDeduction  int64           `json:"gift_deduction"`
	Reason         *string         `json:"reason"`
	CreatedAt      string          `json:"created_at"`
	Items          []ReturnItemOut `json:"items"`
}

// ReturnCtx là dữ liệu hook AfterReturn nhận (trong TX trả hàng, trước commit).
type ReturnCtx struct {
	ReturnID     int64
	OrderID      int64
	CustomerID   *int64
	OrderTotal   int64
	RefundAmount int64
	FullReturn   bool
}

// ReturnHook chạy trong TX; trả số điểm đã thu hồi (REVERSE, BR-14). Điểm móc cho B-14; hiện chưa có hook nào.
type ReturnHook func(ctx context.Context, tx pgx.Tx, r *ReturnCtx) (pointsReversed int64, err error)

type returnLine struct {
	itemID     int64
	productID  int64
	qty        int64 // qty đơn
	factor     int64
	lineTotal  int64
	retQty     int64 // đã trả trước đó
	retAmount  int64 // đã hoàn trước đó
	reqQty     int64 // yêu cầu lần này
	baseQty    int64
	refund     int64
	finalAfter bool

	isGift      bool
	promoID     *int64
	unitID      int64
	productName string
	unitName    string
}

// proportional = floor(total*num/den) không tràn.
func proportional(total, num, den int64) int64 {
	if den <= 0 {
		return 0
	}
	hi, lo := bits.Mul64(uint64(total), uint64(num))
	q, _ := bits.Div64(hi, lo, uint64(den))
	return int64(q)
}

func validateReturn(in *ReturnInput) error {
	var errs []httpx.FieldError
	add := func(f, m string) { errs = append(errs, httpx.FieldError{Field: f, Message: m}) }
	if len(in.Items) == 0 || len(in.Items) > maxReturnLines {
		add("items", fmt.Sprintf("must contain 1..%d lines", maxReturnLines))
	}
	seen := map[int64]bool{}
	for i, it := range in.Items {
		p := fmt.Sprintf("items[%d].", i)
		if it.OrderItemID <= 0 {
			add(p+"order_item_id", "required")
		} else if seen[it.OrderItemID] {
			add(p+"order_item_id", "duplicated")
		}
		seen[it.OrderItemID] = true
		if it.Qty < 1 || it.Qty > maxQty {
			add(p+"qty", fmt.Sprintf("must be between 1 and %d", maxQty))
		}
	}
	switch in.RefundMethod {
	case methodCash, methodBank, methodDebt:
	default:
		add("refund_method", "must be CASH, BANK_TRANSFER or DEBT")
	}
	if len([]rune(in.Reason)) > maxNote {
		add("reason", "max 500 characters")
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	return nil
}

// CreateReturn trả hàng một phần/toàn bộ trong 1 TX. Thứ tự khóa: product_stock -> customers -> orders -> stock_batches
// (inventory.RestoreToBatches) -> daily_counters (cuối TX).
func (s *Service) CreateReturn(ctx context.Context, p auth.Principal, orderID int64, in ReturnInput) (*OrderReturn, error) {
	if err := validateReturn(&in); err != nil {
		return nil, err
	}
	// đọc không khóa để biết sản phẩm/khách cần khóa trước (cả hai bất biến theo đơn)
	var custID *int64
	if err := s.pool.QueryRow(ctx, `SELECT customer_id FROM orders WHERE id=$1`, orderID).Scan(&custID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, httpx.NotFound("order not found")
		}
		return nil, err
	}
	if in.RefundMethod == methodDebt && custID == nil {
		return nil, fieldErr("refund_method", "DEBT refund requires an order with a customer")
	}
	prows, err := s.pool.Query(ctx, `SELECT DISTINCT product_id FROM order_items WHERE order_id=$1`, orderID)
	if err != nil {
		return nil, err
	}
	var pids []int64
	for prows.Next() {
		var id int64
		if err := prows.Scan(&id); err != nil {
			prows.Close()
			return nil, err
		}
		pids = append(pids, id)
	}
	prows.Close()
	if err := prows.Err(); err != nil {
		return nil, err
	}

	var out *OrderReturn
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		r, err := s.returnTx(ctx, tx, p, orderID, custID, pids, &in)
		out = r
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) returnTx(ctx context.Context, tx pgx.Tx, p auth.Principal, orderID int64, custID *int64, pids []int64, in *ReturnInput) (*OrderReturn, error) {
	// 1. khóa: product_stock -> customers -> orders
	if err := inventory.LockProducts(ctx, tx, pids); err != nil {
		return nil, err
	}
	if in.RefundMethod == methodDebt {
		if err := customer.LockCustomer(ctx, tx, *custID); err != nil {
			if errors.Is(err, customer.ErrCustomerNotFound) {
				return nil, fieldErr("refund_method", "customer not found")
			}
			return nil, err
		}
	}
	var status string
	var completedAt *time.Time
	var orderTotal int64
	if err := tx.QueryRow(ctx, `SELECT status::text, completed_at, total FROM orders WHERE id=$1 FOR UPDATE`, orderID).
		Scan(&status, &completedAt, &orderTotal); err != nil {
		return nil, err
	}
	if status != "COMPLETED" {
		return nil, httpx.Conflict(CodeOrderNotReturable, "Đơn không thể trả hàng", "only COMPLETED orders can be returned, current status "+status)
	}

	// 2. quá hạn đổi trả -> cần duyệt (OWNER tự duyệt)
	var approvedBy *int64
	days := auth.SettingInt(ctx, tx, auth.KeyReturnWindowDays)
	if completedAt != nil && s.now().After(completedAt.Add(time.Duration(days)*24*time.Hour)) {
		switch {
		case canBypass(p.Role):
			approvedBy = &p.UserID
		default:
			tok := strings.TrimSpace(in.ApprovalToken)
			var ap int64
			var ok bool
			if tok != "" {
				var err error
				ap, err = consumeApproval(ctx, tx, tok, ActionReturnOverWindow)
				switch {
				case err == nil:
					ok = true
				case errors.Is(err, errApprovalInvalid):
				default:
					return nil, err
				}
			}
			if !ok {
				e := httpx.New(403, CodeApprovalRequired, "Cần quản lý duyệt",
					fmt.Sprintf("order is past the %d-day return window; approval_token for %s required", days, ActionReturnOverWindow))
				e.Meta = map[string]any{"actions": []string{ActionReturnOverWindow}}
				return nil, e
			}
			approvedBy = &ap
		}
	}

	// 3. dòng đơn + đã trả trước đó
	rows, err := tx.Query(ctx,
		`SELECT oi.id, oi.product_id, oi.qty, oi.factor, oi.line_total,
		        COALESCE(SUM(ri.qty),0)::bigint, COALESCE(SUM(ri.refund_amount),0)::bigint,
		        oi.is_gift, oi.promotion_id, oi.unit_id, oi.product_name, oi.unit_name
		   FROM order_items oi LEFT JOIN order_return_items ri ON ri.order_item_id = oi.id
		  WHERE oi.order_id=$1 GROUP BY oi.id ORDER BY oi.id`, orderID)
	if err != nil {
		return nil, err
	}
	all := map[int64]*returnLine{}
	var order []*returnLine
	for rows.Next() {
		var l returnLine
		var qty, factor int32
		if err := rows.Scan(&l.itemID, &l.productID, &qty, &factor, &l.lineTotal, &l.retQty, &l.retAmount,
			&l.isGift, &l.promoID, &l.unitID, &l.productName, &l.unitName); err != nil {
			rows.Close()
			return nil, err
		}
		l.qty, l.factor = int64(qty), int64(factor)
		all[l.itemID] = &l
		order = append(order, &l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var lines []*returnLine
	var exceeded []map[string]any
	for i, it := range in.Items {
		l, ok := all[it.OrderItemID]
		if !ok {
			return nil, fieldErr(fmt.Sprintf("items[%d].order_item_id", i), "not an item of this order")
		}
		l.reqQty = it.Qty
		if it.Qty > l.qty-l.retQty {
			exceeded = append(exceeded, map[string]any{"order_item_id": l.itemID, "requested_qty": it.Qty, "returnable_qty": l.qty - l.retQty})
			continue
		}
		l.baseQty = it.Qty * l.factor
		if l.retQty+it.Qty == l.qty { // dòng cuối của dòng đơn nhận phần dư
			l.refund = l.lineTotal - l.retAmount
			l.finalAfter = true
		} else {
			l.refund = proportional(l.lineTotal, l.retQty+it.Qty, l.qty) - proportional(l.lineTotal, l.retQty, l.qty)
		}
		lines = append(lines, l)
	}
	if len(exceeded) > 0 {
		e := httpx.Conflict(CodeReturnExceeds, "Số lượng trả vượt số đã mua", "return quantity exceeds the remaining returnable quantity")
		e.Meta = map[string]any{"lines": exceeded}
		return nil, e
	}

	// 3b. quà tặng: trả hàng làm đơn mất điều kiện KM thì phải trả cả quà, hoặc trừ giá bán lẻ quà vào tiền hoàn
	giftDeduction, err := s.giftReturnRule(ctx, tx, order, in.GiftNotReturned)
	if err != nil {
		return nil, err
	}

	// 4. hoàn kho đúng lô (ngược FEFO)
	var restore []inventory.RestoreLine
	for _, l := range lines {
		brows, err := tx.Query(ctx,
			`SELECT oib.batch_id, oib.base_qty - oib.returned_qty
			   FROM order_item_batches oib JOIN stock_batches b ON b.id = oib.batch_id
			  WHERE oib.order_item_id=$1 AND oib.base_qty > oib.returned_qty
			  ORDER BY b.expiry_date DESC NULLS FIRST, b.received_at DESC, b.id DESC`, l.itemID)
		if err != nil {
			return nil, err
		}
		left := l.baseQty
		type take struct{ batch, q int64 }
		var takes []take
		for brows.Next() && left > 0 {
			var bid int64
			var avail int32
			if err := brows.Scan(&bid, &avail); err != nil {
				brows.Close()
				return nil, err
			}
			q := min(left, int64(avail))
			takes = append(takes, take{bid, q})
			left -= q
		}
		brows.Close()
		if err := brows.Err(); err != nil {
			return nil, err
		}
		if left > 0 {
			return nil, httpx.Conflict(CodeReturnExceeds, "Số lượng trả vượt số đã xuất lô", "not enough shipped batch quantity left to return for item "+strconv.FormatInt(l.itemID, 10))
		}
		sort.Slice(takes, func(i, j int) bool { return takes[i].batch < takes[j].batch })
		for _, t := range takes {
			if _, err := tx.Exec(ctx, `UPDATE order_item_batches SET returned_qty = returned_qty + $3 WHERE order_item_id=$1 AND batch_id=$2`,
				l.itemID, t.batch, t.q); err != nil {
				return nil, err
			}
			restore = append(restore, inventory.RestoreLine{BatchID: t.batch, ProductID: l.productID, BaseQty: t.q})
		}
	}

	// 5. phiếu trả
	var total int64
	for _, l := range lines {
		total += l.refund
	}
	giftDeduction = min(giftDeduction, total)
	total -= giftDeduction
	var shiftID *int64
	if err := tx.QueryRow(ctx, `SELECT id FROM shifts WHERE user_id=$1 AND closed_at IS NULL ORDER BY id DESC LIMIT 1 FOR SHARE`, p.UserID).Scan(&shiftID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if in.RefundMethod == methodCash && total > 0 && shiftID == nil {
		return nil, httpx.Conflict(codeNoOpenShift, "Chưa mở ca", "open a shift before refunding cash")
	}
	var reason *string
	if r := strings.TrimSpace(in.Reason); r != "" {
		reason = &r
	}
	out := &OrderReturn{OrderID: orderID, RefundMethod: in.RefundMethod, RefundAmount: total, GiftDeduction: giftDeduction, Reason: reason}
	var created time.Time
	if err := tx.QueryRow(ctx,
		`INSERT INTO order_returns (code, order_id, refund_method, refund_amount, reason, approved_by, created_by, shift_id, gift_deduction)
		 VALUES ('TMP' || gen_random_uuid()::text, $1, $2::payment_method, $3, $4, $5, $6, $7, $8) RETURNING id, created_at`,
		orderID, in.RefundMethod, total, reason, approvedBy, p.UserID, shiftID, giftDeduction).Scan(&out.ID, &created); err != nil {
		return nil, err
	}
	if err := inventory.RestoreToBatches(ctx, tx, s.today(), restore, "return", out.ID, p.UserID); err != nil {
		return nil, err
	}
	ib := &pgx.Batch{}
	for _, l := range lines {
		ib.Queue(`INSERT INTO order_return_items (return_id, order_item_id, qty, base_qty, refund_amount) VALUES ($1,$2,$3,$4,$5)`,
			out.ID, l.itemID, l.reqQty, l.baseQty, l.refund)
		out.Items = append(out.Items, ReturnItemOut{OrderItemID: l.itemID, Qty: l.reqQty, RefundAmount: l.refund})
	}
	br := tx.SendBatch(ctx, ib)
	for range lines {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return nil, err
		}
	}
	if err := br.Close(); err != nil {
		return nil, err
	}

	// 6. hoàn tiền / giảm nợ
	if total > 0 {
		switch in.RefundMethod {
		case methodCash, methodBank:
			if _, err := tx.Exec(ctx,
				`INSERT INTO payments (order_id, customer_id, method, amount, shift_id, created_by) VALUES ($1,$2,$3::payment_method,$4,$5,$6)`,
				orderID, custID, in.RefundMethod, -total, shiftID, p.UserID); err != nil {
				return nil, err
			}
		case methodDebt:
			if _, err := customer.ReduceDebtForReturn(ctx, tx, *custID, orderID, total, p.UserID, "Return "+strconv.FormatInt(out.ID, 10)); err != nil {
				return nil, err
			}
		}
	}

	// 7. trạng thái đơn
	full := true
	for _, l := range order {
		if l.isGift { // quà đã bắt buộc trả hoặc trừ tiền ở trên: trạng thái đơn chỉ phụ thuộc hàng chính
			continue
		}
		if l.retQty+l.reqQty != l.qty {
			full = false
			break
		}
	}
	newStatus := "COMPLETED"
	if full {
		newStatus = "RETURNED"
		if _, err := tx.Exec(ctx,
			`INSERT INTO order_status_history (order_id, from_status, to_status, changed_by, note) VALUES ($1,'COMPLETED','RETURNED',$2,'return')`,
			orderID, p.UserID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET returned_amount = returned_amount + $2, status=$3::order_status, updated_at=now() WHERE id=$1`,
		orderID, total, newStatus); err != nil {
		return nil, err
	}

	// 8. điểm (hook B-14), mã phiếu, audit
	rc := &ReturnCtx{ReturnID: out.ID, OrderID: orderID, CustomerID: custID, OrderTotal: orderTotal, RefundAmount: total, FullReturn: full}
	for _, h := range s.AfterReturn {
		n, err := h(ctx, tx, rc)
		if err != nil {
			return nil, err
		}
		out.PointsReversed += n
	}
	day := orderref.Day(s.now())
	var seq int
	if err := tx.QueryRow(ctx,
		`INSERT INTO daily_counters (scope, day, value) VALUES ('return', $1, 1)
		 ON CONFLICT (scope, day) DO UPDATE SET value = daily_counters.value + 1 RETURNING value`, day).Scan(&seq); err != nil {
		return nil, err
	}
	out.Code = fmt.Sprintf("TH%s%04d", day.Format("060102"), seq)
	if _, err := tx.Exec(ctx, `UPDATE order_returns SET code=$2, points_reversed=$3 WHERE id=$1`, out.ID, out.Code, out.PointsReversed); err != nil {
		return nil, err
	}
	after, _ := json.Marshal(map[string]any{"order_id": orderID, "return_code": out.Code, "refund_amount": total, "method": in.RefundMethod, "approved_by": approvedBy})
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after) VALUES ($1,'order.return','order_return',$2,$3)`,
		p.UserID, out.ID, after); err != nil {
		return nil, err
	}
	out.CreatedAt = created.In(vnZone).Format(time.RFC3339)
	return out, nil
}

// ListReturns trả các phiếu trả của đơn (mới nhất sau cùng).
func (s *Service) ListReturns(ctx context.Context, orderID int64) ([]OrderReturn, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM orders WHERE id=$1)`, orderID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, httpx.NotFound("order not found")
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, code, order_id, refund_method::text, refund_amount, points_reversed, reason, created_at, gift_deduction
		   FROM order_returns WHERE order_id=$1 ORDER BY id`, orderID)
	if err != nil {
		return nil, err
	}
	out := []OrderReturn{}
	idx := map[int64]int{}
	for rows.Next() {
		var r OrderReturn
		var ts time.Time
		if err := rows.Scan(&r.ID, &r.Code, &r.OrderID, &r.RefundMethod, &r.RefundAmount, &r.PointsReversed, &r.Reason, &ts, &r.GiftDeduction); err != nil {
			rows.Close()
			return nil, err
		}
		r.CreatedAt = ts.In(vnZone).Format(time.RFC3339)
		r.Items = []ReturnItemOut{}
		idx[r.ID] = len(out)
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	irows, err := s.pool.Query(ctx,
		`SELECT ri.return_id, ri.order_item_id, ri.qty, ri.refund_amount FROM order_return_items ri
		   JOIN order_returns r ON r.id = ri.return_id WHERE r.order_id=$1 ORDER BY ri.return_id, ri.order_item_id`, orderID)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var rid int64
		var it ReturnItemOut
		if err := irows.Scan(&rid, &it.OrderItemID, &it.Qty, &it.RefundAmount); err != nil {
			return nil, err
		}
		if i, ok := idx[rid]; ok {
			out[i].Items = append(out[i].Items, it)
		}
	}
	return out, irows.Err()
}

// CreateReturn: POST /orders/{id}/returns.
func (h *Handler) CreateReturn(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return httpx.NotFound("invalid id")
	}
	var in ReturnInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := h.Svc.CreateReturn(r.Context(), p, id, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

// ListReturns: GET /orders/{id}/returns.
func (h *Handler) ListReturns(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return httpx.NotFound("invalid id")
	}
	out, err := h.Svc.ListReturns(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// giftReturnRule kiểm quà sau lần trả này. Trả về số tiền trừ (giá bán lẻ hiện hành của quà khách không trả).
// Quà còn lại hợp lệ = floor(qty quà × k_mới / k_cũ), k tính lại từ hàng chính còn lại bằng điều kiện KM hiện hành.
// Phần quà phải trả mà không có trong gift_not_returned -> 409 GIFT_RETURN_REQUIRED (meta.gifts[]).
func (s *Service) giftReturnRule(ctx context.Context, tx pgx.Tx, lines []*returnLine, notReturned []int64) (int64, error) {
	byPromo := map[int64][]*returnLine{}
	var promoIDs []int64
	for _, l := range lines {
		if l.isGift && l.promoID != nil {
			if _, ok := byPromo[*l.promoID]; !ok {
				promoIDs = append(promoIDs, *l.promoID)
			}
			byPromo[*l.promoID] = append(byPromo[*l.promoID], l)
		}
	}
	waived := map[int64]bool{}
	giftIDs := map[int64]bool{}
	for _, l := range lines {
		if l.isGift {
			giftIDs[l.itemID] = true
		}
	}
	for _, id := range notReturned {
		if !giftIDs[id] {
			return 0, fieldErr("gift_not_returned", fmt.Sprintf("order item %d is not a gift line of this order", id))
		}
		waived[id] = true
	}
	if len(promoIDs) == 0 {
		return 0, nil
	}
	sort.Slice(promoIDs, func(i, j int) bool { return promoIDs[i] < promoIDs[j] })

	mk := func(remaining bool) []promo.CartLine {
		var cart []promo.CartLine
		for _, l := range lines {
			if l.isGift {
				continue
			}
			q, amount := l.qty, l.lineTotal
			if remaining {
				q = l.qty - l.retQty - l.reqQty
				amount = l.lineTotal - l.retAmount - l.refund
			}
			if q <= 0 {
				continue
			}
			price := (amount + q - 1) / q
			cart = append(cart, promo.CartLine{UnitID: l.unitID, Qty: q, UnitPrice: price, Discount: price*q - amount})
		}
		return cart
	}
	before, after := mk(false), mk(true)

	type miss struct {
		l   *returnLine
		qty int64
	}
	var missing []miss
	for _, pid := range promoIDs {
		kOld, err := promo.RepeatCount(ctx, tx, pid, before)
		if err != nil {
			return 0, err
		}
		kNew, err := promo.RepeatCount(ctx, tx, pid, after)
		if err != nil {
			return 0, err
		}
		if kOld <= 0 || kNew >= kOld {
			continue
		}
		for _, g := range byPromo[pid] {
			allowed := g.qty * kNew / kOld
			if n := g.qty - g.retQty - g.reqQty - allowed; n > 0 {
				missing = append(missing, miss{g, n})
			}
		}
	}
	if len(missing) == 0 {
		return 0, nil
	}
	uids := make([]int64, len(missing))
	for i, m := range missing {
		uids[i] = m.l.unitID
	}
	rows, err := tx.Query(ctx, `SELECT id, price FROM product_units WHERE id = ANY($1)`, uids)
	if err != nil {
		return 0, err
	}
	price := map[int64]int64{}
	for rows.Next() {
		var id, pr int64
		if err := rows.Scan(&id, &pr); err != nil {
			rows.Close()
			return 0, err
		}
		price[id] = pr
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var deduction int64
	var must []map[string]any
	for _, m := range missing {
		if waived[m.l.itemID] {
			deduction += m.qty * price[m.l.unitID]
			continue
		}
		must = append(must, map[string]any{"order_item_id": m.l.itemID, "product_name": m.l.productName, "unit_name": m.l.unitName,
			"qty": m.qty, "retail_value": m.qty * price[m.l.unitID]})
	}
	if len(must) > 0 {
		e := httpx.Conflict(CodeGiftReturnRequired, "Phải trả cả quà tặng", "returning these items voids the gift promotion: return the gifts too or send gift_not_returned")
		e.Meta = map[string]any{"gifts": must}
		return 0, e
	}
	return deduction, nil
}
