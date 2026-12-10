package order

// B-10: vòng đời đơn WEB (D-01/D-02) và cron hết hạn giữ chỗ.
//
// Thứ tự khóa: orders (FOR UPDATE) -> product_stock (id tăng dần) -> stock_batches (product_id, expiry_date, id).
// Hai người cùng bấm một transition: người thứ hai chờ khóa dòng orders rồi thấy trạng thái đã đổi -> 409.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/inventory"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/promo"
)

// Mã lỗi/trạng thái của transition.
const (
	CodeInvalidTransition = "INVALID_TRANSITION"
	CodeConflict          = "CONFLICT"

	StatusNew         = "NEW"
	StatusConfirmed   = "CONFIRMED"
	StatusPacking     = "PACKING"
	StatusShipping    = "SHIPPING"
	StatusReadyPickup = "READY_PICKUP"
	StatusCompleted   = "COMPLETED"
	StatusCancelled   = "CANCELLED"

	// ReasonReservationExpired ghi vào orders.cancel_reason khi cron hủy đơn.
	ReasonReservationExpired = "RESERVATION_EXPIRED"
	expireBatchSize          = 200
)

// allowedTransitions: máy trạng thái đơn WEB (AC1).
var allowedTransitions = map[string][]string{
	StatusNew:         {StatusConfirmed, StatusCancelled},
	StatusConfirmed:   {StatusPacking, StatusCancelled},
	StatusPacking:     {StatusShipping, StatusReadyPickup},
	StatusShipping:    {StatusCompleted},
	StatusReadyPickup: {StatusCompleted},
}

var knownStatuses = map[string]bool{
	"NEW": true, "CONFIRMED": true, "PACKING": true, "SHIPPING": true, "READY_PICKUP": true,
	"COMPLETED": true, "CANCELLED": true, "RETURNED": true,
}

func canTransition(from, to string) bool {
	for _, t := range allowedTransitions[from] {
		if t == to {
			return true
		}
	}
	return false
}

// PackingPrinter là hook in phiếu soạn hàng khi đơn sang CONFIRMED (B-17 printing.AutoPrintPacking).
// Chạy trong savepoint của TX đơn: lỗi in không làm hỏng transition.
type PackingPrinter interface {
	AutoPrintPacking(ctx context.Context, tx pgx.Tx, orderID int64) error
}

// PackingPrinterFunc là adapter hàm -> PackingPrinter.
type PackingPrinterFunc func(ctx context.Context, tx pgx.Tx, orderID int64) error

// AutoPrintPacking implements PackingPrinter.
func (f PackingPrinterFunc) AutoPrintPacking(ctx context.Context, tx pgx.Tx, orderID int64) error {
	return f(ctx, tx, orderID)
}

// TransitionInput là body POST /orders/{id}/transition (không có shipping_fee: BR-25).
type TransitionInput struct {
	To             string `json:"to"`
	Note           string `json:"note"`
	NotifyCustomer *bool  `json:"notify_customer"`
}

type orderRow struct {
	id          int64
	code        string
	channel     string
	status      string
	fulfillment string
	customerID  *int64
	total       int64
	paid        int64
	updatedAt   time.Time
}

func lockOrder(ctx context.Context, tx pgx.Tx, id int64) (*orderRow, error) {
	var o orderRow
	err := tx.QueryRow(ctx,
		`SELECT id, code, channel::text, status::text, fulfillment::text, customer_id, total, paid_amount, updated_at
		   FROM orders WHERE id = $1 FOR UPDATE`, id).
		Scan(&o.id, &o.code, &o.channel, &o.status, &o.fulfillment, &o.customerID, &o.total, &o.paid, &o.updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("order not found")
	}
	return &o, err
}

func invalidTransition(from, to, detail string) *httpx.Error {
	if detail == "" {
		detail = fmt.Sprintf("cannot move order from %s to %s", from, to)
	}
	e := httpx.Conflict(CodeInvalidTransition, "Chuyển trạng thái không hợp lệ", detail)
	e.Meta = map[string]any{"from": from, "to": to}
	return e
}

func (s *Service) tick() time.Time { return s.now().UTC().Truncate(time.Microsecond) }

// Transition chuyển trạng thái đơn WEB. ifMatch (nếu khác nil) phải bằng orders.updated_at hiện tại, nếu không 409 CONFLICT.
func (s *Service) Transition(ctx context.Context, p auth.Principal, orderID int64, in TransitionInput, ifMatch *time.Time) (*Order, error) {
	to := strings.ToUpper(strings.TrimSpace(in.To))
	note := strings.TrimSpace(in.Note)
	var errs []httpx.FieldError
	if !knownStatuses[to] {
		errs = append(errs, httpx.FieldError{Field: "to", Message: "unknown status"})
	}
	if len([]rune(note)) > maxNote {
		errs = append(errs, httpx.FieldError{Field: "note", Message: fmt.Sprintf("max %d characters", maxNote)})
	}
	if len(errs) > 0 {
		return nil, httpx.Validation(errs...)
	}
	notify := in.NotifyCustomer == nil || *in.NotifyCustomer

	err := s.withTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if ifMatch != nil && !ifMatch.Equal(o.updatedAt) {
			return httpx.Conflict(CodeConflict, "Đơn đã được thay đổi", "If-Match does not match orders.updated_at; reload the order")
		}
		if o.channel != "WEB" {
			return invalidTransition(o.status, to, "only WEB orders have a lifecycle")
		}
		if !canTransition(o.status, to) {
			detail := ""
			if to == StatusCancelled && (o.status == StatusPacking || o.status == StatusShipping || o.status == StatusReadyPickup) {
				detail = "order already packed: use the returns flow instead of cancelling"
			}
			return invalidTransition(o.status, to, detail)
		}
		now := s.tick()
		uid := p.UserID
		switch to {
		case StatusConfirmed:
			if _, err := tx.Exec(ctx, `UPDATE orders SET confirmed_at = $2 WHERE id = $1`, o.id, now); err != nil {
				return err
			}
			s.autoPrintPacking(ctx, tx, o.id)
		case StatusCancelled:
			if err := s.cancelTx(ctx, tx, o, now, note, inventory.ReleaseCancelled); err != nil {
				return err
			}
		case StatusPacking:
			if err := s.packTx(ctx, tx, o, uid); err != nil {
				return err
			}
		case StatusCompleted:
			if err := s.completeTx(ctx, tx, o, uid, now); err != nil {
				return err
			}
		}
		return s.finishTransition(ctx, tx, o, to, &uid, note, notify, now)
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrder(ctx, orderID)
}

// finishTransition cập nhật status/updated_at, ghi order_status_history và outbox order.updated (AC6).
func (s *Service) finishTransition(ctx context.Context, tx pgx.Tx, o *orderRow, to string, by *int64, note string, notify bool, now time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE orders SET status = $2::order_status, updated_at = $3 WHERE id = $1`, o.id, to, now); err != nil {
		return err
	}
	var n *string
	if note != "" {
		n = &note
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO order_status_history (order_id, from_status, to_status, changed_by, note, created_at) VALUES ($1,$2::order_status,$3::order_status,$4,$5,$6)`,
		o.id, o.status, to, by, n, now); err != nil {
		return err
	}
	// outbox order.updated: cùng cách ghi 3 dòng như order.created (store). Payload không có PII.
	payload, _ := json.Marshal(map[string]any{"order_id": o.id, "code": o.code, "from": o.status, "to": to,
		"fulfillment": o.fulfillment, "total": o.total, "notify_customer": notify})
	for _, ch := range []string{"zalo_bot", "webpush", "sse"} {
		if _, err := tx.Exec(ctx, `INSERT INTO outbox_events (event_type, channel, payload) VALUES ('order.updated',$1,$2::jsonb)`, ch, payload); err != nil {
			return err
		}
	}
	return nil
}

// autoPrintPacking (AC7): chạy trong savepoint để lỗi in không làm hỏng transition.
func (s *Service) autoPrintPacking(ctx context.Context, tx pgx.Tx, orderID int64) {
	if s.Packing == nil {
		return
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return
	}
	if err := s.Packing.AutoPrintPacking(ctx, sp, orderID); err != nil {
		_ = sp.Rollback(ctx)
		return
	}
	_ = sp.Commit(ctx)
}

// cancelTx hủy đơn NEW/CONFIRMED: giải phóng giữ chỗ, không đụng tồn thực (AC3).
func (s *Service) cancelTx(ctx context.Context, tx pgx.Tx, o *orderRow, now time.Time, reason, releaseReason string) error {
	if _, err := inventory.ReleaseReservations(ctx, tx, o.id, releaseReason); err != nil {
		return err
	}
	if err := promo.Release(ctx, tx, o.id); err != nil { // trả lại quota quà đã giữ cho đơn này
		return err
	}
	if err := releaseVoucher(ctx, tx, o.id, now); err != nil { // trả lượt voucher của đơn hủy
		return err
	}
	for _, h := range s.AfterCancel {
		if err := h(ctx, tx, o.id, o.customerID); err != nil {
			return err
		}
	}
	var r *string
	if reason != "" {
		r = &reason
	}
	_, err := tx.Exec(ctx, `UPDATE orders SET cancelled_at = $2, cancel_reason = $3 WHERE id = $1`, o.id, now, r)
	return err
}

type packItem struct {
	id, productID, unitID, factor, qty int64
}

// packTx: CONFIRMED -> PACKING trừ kho FEFO (AC2), ghi order_item_batches, giá vốn, giải phóng giữ chỗ.
func (s *Service) packTx(ctx context.Context, tx pgx.Tx, o *orderRow, userID int64) error {
	rows, err := tx.Query(ctx, `SELECT id, product_id, unit_id, factor, qty FROM order_items WHERE order_id = $1 ORDER BY id`, o.id)
	if err != nil {
		return err
	}
	var items []packItem
	for rows.Next() {
		var it packItem
		if err := rows.Scan(&it.id, &it.productID, &it.unitID, &it.factor, &it.qty); err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	reqs := make([]inventory.FEFORequest, len(items))
	for i, it := range items {
		reqs[i] = inventory.FEFORequest{Key: i, ProductID: it.productID, BaseQty: it.qty * it.factor}
	}
	allocs, err := inventory.DeductFEFO(ctx, tx, s.today(), reqs, "order", o.id, userID)
	if err != nil {
		var ise *inventory.InsufficientStockError
		if errors.As(err, &ise) {
			return insufficientForItems(ise, items)
		}
		return err
	}
	var oiIDs, bIDs, bCosts []int64
	var bQty []int32
	var total int64
	for i, it := range items {
		var cogs int64
		for _, a := range allocs[i] {
			cogs += a.BaseQty * a.UnitCost
			oiIDs = append(oiIDs, it.id)
			bIDs = append(bIDs, a.BatchID)
			bQty = append(bQty, int32(a.BaseQty))
			bCosts = append(bCosts, a.UnitCost)
		}
		total += cogs
		if _, err := tx.Exec(ctx, `UPDATE order_items SET cogs_amount = $2 WHERE id = $1`, it.id, cogs); err != nil {
			return err
		}
	}
	if len(oiIDs) > 0 {
		// một dòng có thể nhận cùng lô nhiều lần? DeductFEFO cấp mỗi (dòng, lô) tối đa 1 lần nên PK không trùng.
		if _, err := tx.Exec(ctx,
			`INSERT INTO order_item_batches (order_item_id, batch_id, base_qty, unit_cost)
			 SELECT * FROM unnest($1::bigint[], $2::bigint[], $3::int[], $4::bigint[])`, oiIDs, bIDs, bQty, bCosts); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET cogs_amount = $2 WHERE id = $1`, o.id, total); err != nil {
		return err
	}
	_, err = inventory.ReleaseReservations(ctx, tx, o.id, inventory.ReleaseFulfilled)
	return err
}

func insufficientForItems(ise *inventory.InsufficientStockError, items []packItem) error {
	e := httpx.Conflict(CodeInsufficientStock, "Không đủ tồn kho", ise.Error())
	avail := make(map[int64]int64, len(ise.All))
	for _, sh := range ise.All {
		avail[sh.ProductID] = sh.Available
	}
	lines := []map[string]any{}
	for i, it := range items {
		a, short := avail[it.productID]
		if !short {
			continue
		}
		reason := CodeInsufficientStock
		if a == 0 {
			reason = "OUT_OF_STOCK"
		}
		lines = append(lines, map[string]any{"line_index": i, "unit_id": it.unitID, "reason": reason,
			"requested_qty": it.qty, "available_qty": a / it.factor})
	}
	e.Meta = map[string]any{"product_id": ise.ProductID, "requested": ise.Requested, "available": ise.Available, "lines": lines}
	return e
}

// completeTx (AC4): thu nốt tiền COD (phần chưa thanh toán), cập nhật product_stats, gọi hook AfterComplete.
func (s *Service) completeTx(ctx context.Context, tx pgx.Tx, o *orderRow, userID int64, now time.Time) error {
	paid := o.paid
	if due := o.total - o.paid; due > 0 {
		if _, err := tx.Exec(ctx,
			`INSERT INTO payments (order_id, customer_id, method, amount, cash_received, change_amount, created_by, created_at)
			 VALUES ($1,$2,'CASH',$3,$3,0,$4,$5)`, o.id, o.customerID, due, userID, now); err != nil {
			return err
		}
		paid = o.total
	}
	if _, err := tx.Exec(ctx,
		`UPDATE orders SET completed_at = $2, paid_amount = $3, payment_status = 'PAID' WHERE id = $1`, o.id, now, paid); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO product_stats (product_id, qty_30d, orders_30d, last_sold_at, updated_at)
		 SELECT product_id, SUM(qty * factor)::int, 1, $2, $2 FROM order_items WHERE order_id = $1 GROUP BY product_id
		 ON CONFLICT (product_id) DO UPDATE SET qty_30d = product_stats.qty_30d + EXCLUDED.qty_30d,
		        orders_30d = product_stats.orders_30d + 1, last_sold_at = EXCLUDED.last_sold_at, updated_at = EXCLUDED.updated_at`,
		o.id, now); err != nil {
		return err
	}
	if len(s.AfterComplete) == 0 {
		return nil
	}
	oo := &Order{ID: o.id, Code: o.code, Channel: o.channel, Status: StatusCompleted, PaymentStatus: "PAID",
		Fulfillment: o.fulfillment, Total: o.total, PaidAmount: paid}
	if o.customerID != nil {
		oo.Customer = &CustomerOut{ID: *o.customerID}
	}
	if err := tx.QueryRow(ctx, `SELECT cogs_amount, subtotal, discount_amount FROM orders WHERE id = $1`, o.id).
		Scan(&oo.cogs, &oo.Subtotal, &oo.DiscountAmount); err != nil {
		return err
	}
	for _, h := range s.AfterComplete {
		if err := h(ctx, tx, oo); err != nil {
			return err
		}
	}
	return nil
}

// ExpireReservations (AC5): hủy các đơn NEW còn giữ chỗ đã quá hạn tại thời điểm now. Mỗi đơn một TX; lỗi một đơn
// không chặn các đơn khác. Trả số đơn đã hủy. Idempotent: chạy lại không làm gì thêm.
func (s *Service) ExpireReservations(ctx context.Context, now time.Time) (int, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT o.id FROM orders o JOIN stock_reservations r ON r.order_id = o.id
		  WHERE o.status = 'NEW' AND o.channel = 'WEB' AND r.released_at IS NULL AND r.expires_at < $1
		  ORDER BY o.id LIMIT $2`, now, expireBatchSize)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	done := 0
	var firstErr error
	for _, id := range ids {
		ok, err := s.expireOne(ctx, id, now)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if ok {
			done++
		}
	}
	return done, firstErr
}

func (s *Service) expireOne(ctx context.Context, id int64, now time.Time) (bool, error) {
	cancelled := false
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, id)
		if err != nil {
			return err
		}
		if o.status != StatusNew {
			return nil // đã được xác nhận/hủy trong lúc chờ khóa
		}
		var expired bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM stock_reservations WHERE order_id = $1 AND released_at IS NULL AND expires_at < $2)`,
			id, now).Scan(&expired); err != nil {
			return err
		}
		if !expired {
			return nil
		}
		t := now.UTC().Truncate(time.Microsecond)
		if err := s.cancelTx(ctx, tx, o, t, ReasonReservationExpired, inventory.ReleaseExpired); err != nil {
			return err
		}
		cancelled = true
		return s.finishTransition(ctx, tx, o, StatusCancelled, nil, "reservation expired", true, t)
	})
	return cancelled, err
}

// ---- HTTP ----

// MountTransition gắn POST /orders/{id}/transition (OWNER/STAFF).
func MountTransition(r chi.Router, h *Handler, tm *auth.TokenManager) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner, auth.RoleStaff))
		g.Post("/orders/{id}/transition", httpx.Handle(h.Transition))
	})
}

func parseIfMatch(v string) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	v = strings.TrimPrefix(v, "W/")
	v = strings.Trim(v, `"`)
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return nil, httpx.Validation(httpx.FieldError{Field: "If-Match", Message: "must be the order updated_at (RFC 3339)"})
	}
	return &t, nil
}

// Transition là handler POST /orders/{id}/transition.
func (h *Handler) Transition(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return httpx.NotFound("invalid id")
	}
	var in TransitionInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	im, err := parseIfMatch(r.Header.Get("If-Match"))
	if err != nil {
		return err
	}
	o, err := h.Svc.Transition(r.Context(), p, id, in, im)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, o)
	return nil
}

// releaseVoucher đánh dấu trả lượt dùng voucher của đơn bị hủy và giảm used_count (idempotent theo released_at).
func releaseVoucher(ctx context.Context, tx pgx.Tx, orderID int64, now time.Time) error {
	var vid *int64
	err := tx.QueryRow(ctx, `UPDATE voucher_redemptions SET released_at = $2 WHERE order_id = $1 AND released_at IS NULL RETURNING voucher_id`, orderID, now).Scan(&vid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE vouchers SET used_count = GREATEST(used_count - 1, 0) WHERE id = $1`, *vid)
	return err
}
