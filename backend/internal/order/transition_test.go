package order_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/order"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/worker"
)

// seedWeb tạo đơn WEB NEW 1 dòng (qty đơn vị gốc, giá 25000) + giữ chỗ hết hạn lúc expires.
func (e *env) seedWeb(p product, qty int, expires time.Time) int64 {
	e.t.Helper()
	ctx := context.Background()
	e.n++
	total := int64(qty) * 25000
	var id int64
	if err := e.app.Pool.QueryRow(ctx,
		`INSERT INTO orders (code, channel, status, fulfillment, customer_name, customer_phone, subtotal, total)
		 VALUES ($1,'WEB','NEW','DELIVERY','Khach','0900000000',$2,$2) RETURNING id`,
		fmt.Sprintf("SMW%07d", e.n), total).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.app.Pool.Exec(ctx,
		`INSERT INTO order_items (order_id, product_id, unit_id, product_name, unit_name, factor, qty, unit_price, line_total)
		 VALUES ($1,$2,$3,'SP','Lon',1,$4,25000,$5)`, id, p.id, p.lon, qty, total); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.app.Pool.Exec(ctx, `INSERT INTO stock_reservations (order_id, product_id, base_qty, expires_at) VALUES ($1,$2,$3,$4)`,
		id, p.id, qty, expires); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.app.Pool.Exec(ctx, `UPDATE product_stock SET qty_reserved = qty_reserved + $2 WHERE product_id = $1`, p.id, qty); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) transition(role auth.Role, id int64, body, ifMatch string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/v1/orders/%d/transition", id), strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *env) to(id int64, status string) (int, map[string]any) {
	return e.transition(auth.RoleStaff, id, fmt.Sprintf(`{"to":%q}`, status), "")
}

func (e *env) mustTo(id int64, status string) map[string]any {
	e.t.Helper()
	c, m := e.to(id, status)
	if c != 200 {
		e.t.Fatalf("to %s: %d %v", status, c, m)
	}
	return m
}

func (e *env) status(id int64) string {
	var s string
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT status::text FROM orders WHERE id=$1`, id).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) reserved(p product) int64 {
	return e.q1(`SELECT qty_reserved FROM product_stock WHERE product_id=$1`, p.id)
}

func TestTransition_AC1_to_AC6_FullLifecycle(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("T1")
	a := e.seedBatch(p, "A", 10, 3, 10000)
	b := e.seedBatch(p, "B", 30, 5, 12000)
	id := e.seedWeb(p, 6, time.Now().Add(24*time.Hour))
	if e.reserved(p) != 6 {
		t.Fatal("reserved precondition")
	}

	e.mustTo(id, "CONFIRMED")
	if e.qty(a) != 3 || e.qty(b) != 5 || e.reserved(p) != 6 {
		t.Fatalf("CONFIRMED must not touch stock: %d %d %d", e.qty(a), e.qty(b), e.reserved(p))
	}
	m := e.mustTo(id, "PACKING")
	if m["status"] != "PACKING" {
		t.Fatalf("body: %v", m)
	}
	// FEFO: lô A (3) hết, lô B còn 2
	if e.qty(a) != 0 || e.qty(b) != 2 {
		t.Fatalf("FEFO: a=%d b=%d", e.qty(a), e.qty(b))
	}
	if e.reserved(p) != 0 {
		t.Fatalf("reservation not released: %d", e.reserved(p))
	}
	if n := e.q1(`SELECT count(*) FROM stock_reservations WHERE order_id=$1 AND released_at IS NOT NULL AND release_reason='FULFILLED'`, id); n != 1 {
		t.Fatalf("reservation FULFILLED rows: %d", n)
	}
	if n := e.q1(`SELECT count(*) FROM order_item_batches ib JOIN order_items i ON i.id=ib.order_item_id WHERE i.order_id=$1`, id); n != 2 {
		t.Fatalf("order_item_batches: %d", n)
	}
	if c := e.q1(`SELECT cogs_amount FROM orders WHERE id=$1`, id); c != 3*10000+3*12000 {
		t.Fatalf("cogs: %d", c)
	}
	if e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p.id) != 2 {
		t.Fatal("product_stock.qty_on_hand not synced")
	}

	e.mustTo(id, "SHIPPING")
	// AC4: COD -> ghi thanh toán, product_stats
	m = e.mustTo(id, "COMPLETED")
	if m["payment_status"] != "PAID" || num(m, "paid_amount") != 150000 {
		t.Fatalf("complete body: %v", m)
	}
	if n := e.q1(`SELECT COALESCE(sum(amount),0) FROM payments WHERE order_id=$1 AND method='CASH'`, id); n != 150000 {
		t.Fatalf("COD payment: %d", n)
	}
	if n := e.q1(`SELECT qty_30d FROM product_stats WHERE product_id=$1`, p.id); n != 6 {
		t.Fatalf("product_stats qty_30d: %d", n)
	}
	// AC6: history + outbox
	if n := e.q1(`SELECT count(*) FROM order_status_history WHERE order_id=$1 AND changed_by=$2`, id, e.uid[auth.RoleStaff]); n != 4 {
		t.Fatalf("history rows: %d", n)
	}
	if n := e.q1(`SELECT count(*) FROM outbox_events WHERE event_type='order.updated' AND (payload->>'order_id')::bigint=$1`, id); n != 12 {
		t.Fatalf("outbox rows: %d", n)
	}
	e.invariants()
}

func TestTransition_AC1_InvalidAndIfMatch(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("T2")
	e.seedBatch(p, "A", 10, 10, 10000)
	id := e.seedWeb(p, 2, time.Now().Add(time.Hour))

	for _, to := range []string{"PACKING", "SHIPPING", "COMPLETED", "NEW", "RETURNED"} {
		c, m := e.to(id, to)
		if c != 409 || m["code"] != "INVALID_TRANSITION" {
			t.Fatalf("NEW->%s: %d %v", to, c, m)
		}
	}
	if c, _ := e.to(id, "BOGUS"); c != 422 {
		t.Fatalf("unknown status: %d", c)
	}
	// AC8: shipping_fee không còn trong body
	if c, _ := e.transition(auth.RoleStaff, id, `{"to":"CONFIRMED","shipping_fee":15000}`, ""); c != 422 {
		t.Fatalf("shipping_fee must be rejected: %d", c)
	}
	if e.status(id) != "NEW" {
		t.Fatal("status changed by rejected calls")
	}

	var upd time.Time
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT updated_at FROM orders WHERE id=$1`, id).Scan(&upd); err != nil {
		t.Fatal(err)
	}
	stale := upd.Add(-time.Second).Format(time.RFC3339Nano)
	if c, m := e.transition(auth.RoleStaff, id, `{"to":"CONFIRMED"}`, stale); c != 409 || m["code"] != "CONFLICT" {
		t.Fatalf("stale If-Match: %d %v", c, m)
	}
	if c, m := e.transition(auth.RoleStaff, id, `{"to":"CONFIRMED"}`, `"`+upd.Format(time.RFC3339Nano)+`"`); c != 200 {
		t.Fatalf("fresh If-Match: %d %v", c, m)
	}
	// If-Match lấy từ response GET/transition phải dùng lại được
	_, m := e.transition(auth.RoleStaff, id, `{"to":"PACKING"}`, "")
	if _, err := time.Parse(time.RFC3339Nano, m["updated_at"].(string)); err != nil {
		t.Fatal(err)
	}
	if c, m := e.transition(auth.RoleStaff, id, `{"to":"SHIPPING"}`, m["updated_at"].(string)); c != 200 {
		t.Fatalf("If-Match from response: %d %v", c, m)
	}

	// AC3: hủy sau PACKING không cho transition thẳng
	id2 := e.seedWeb(p, 1, time.Now().Add(time.Hour))
	e.mustTo(id2, "CONFIRMED")
	e.mustTo(id2, "PACKING")
	if c, m := e.to(id2, "CANCELLED"); c != 409 || m["code"] != "INVALID_TRANSITION" {
		t.Fatalf("cancel after PACKING: %d %v", c, m)
	}
	// đơn POS không có vòng đời
	if _, err := e.app.Pool.Exec(context.Background(), `UPDATE orders SET channel='POS', status='NEW' WHERE id=$1`, id2); err != nil {
		t.Fatal(err)
	}
	if c, m := e.to(id2, "CONFIRMED"); c != 409 || m["code"] != "INVALID_TRANSITION" {
		t.Fatalf("POS order: %d %v", c, m)
	}
	if c, _ := e.transition(auth.RoleStaff, 999999, `{"to":"CONFIRMED"}`, ""); c != 404 {
		t.Fatalf("missing order: %d", c)
	}
}

func TestTransition_AC3_CancelReleasesReservationOnly(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("T3")
	a := e.seedBatch(p, "A", 10, 10, 10000)
	n := e.seedWeb(p, 4, time.Now().Add(time.Hour))
	c := e.seedWeb(p, 3, time.Now().Add(time.Hour))
	e.mustTo(c, "CONFIRMED")
	if e.reserved(p) != 7 {
		t.Fatal("precondition")
	}
	if code, m := e.transition(auth.RoleOwner, n, `{"to":"CANCELLED","note":"khach doi y"}`, ""); code != 200 {
		t.Fatalf("cancel NEW: %d %v", code, m)
	}
	e.mustTo(c, "CANCELLED")
	if e.reserved(p) != 0 || e.qty(a) != 10 {
		t.Fatalf("reserved=%d on_hand=%d", e.reserved(p), e.qty(a))
	}
	if n := e.q1(`SELECT count(*) FROM stock_movements WHERE batch_id=$1 AND type='SALE'`, a); n != 0 {
		t.Fatalf("cancel created movements: %d", n)
	}
	var reason string
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT cancel_reason FROM orders WHERE id=$1`, n).Scan(&reason); err != nil || reason != "khach doi y" {
		t.Fatalf("cancel_reason %q %v", reason, err)
	}
	if code, _ := e.to(n, "CONFIRMED"); code != 409 {
		t.Fatalf("CANCELLED is terminal: %d", code)
	}
}

func TestTransition_AC2_InsufficientStockKeepsConfirmed(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("T4")
	a := e.seedBatch(p, "A", 10, 3, 10000)
	id := e.seedWeb(p, 5, time.Now().Add(time.Hour))
	e.mustTo(id, "CONFIRMED")
	c, m := e.to(id, "PACKING")
	if c != 409 || m["code"] != "INSUFFICIENT_STOCK" {
		t.Fatalf("got %d %v", c, m)
	}
	meta, _ := m["meta"].(map[string]any)
	lines, _ := meta["lines"].([]any)
	if len(lines) != 1 {
		t.Fatalf("meta.lines: %v", m)
	}
	l := lines[0].(map[string]any)
	if l["requested_qty"].(float64) != 5 || l["available_qty"].(float64) != 3 || l["line_index"].(float64) != 0 {
		t.Fatalf("line: %v", l)
	}
	if e.status(id) != "CONFIRMED" || e.qty(a) != 3 || e.reserved(p) != 5 {
		t.Fatalf("state changed: %s %d %d", e.status(id), e.qty(a), e.reserved(p))
	}
	if n := e.q1(`SELECT count(*) FROM order_item_batches`); n != 0 {
		t.Fatal("order_item_batches written on failure")
	}
}

func TestTransition_Concurrent_OnlyOnePacks(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("T5")
	a := e.seedBatch(p, "A", 10, 10, 10000)
	id := e.seedWeb(p, 4, time.Now().Add(time.Hour))
	e.mustTo(id, "CONFIRMED")

	const n = 2
	codes := make([]int, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes[i], _ = e.to(id, "PACKING")
		}()
	}
	close(start)
	wg.Wait()
	ok, bad := 0, 0
	for _, c := range codes {
		switch c {
		case 200:
			ok++
		case 409:
			bad++
		}
	}
	if ok != 1 || bad != 1 {
		t.Fatalf("codes %v", codes)
	}
	if e.qty(a) != 6 || e.reserved(p) != 0 {
		t.Fatalf("deducted once expected: on_hand=%d reserved=%d", e.qty(a), e.reserved(p))
	}
	if h := e.q1(`SELECT count(*) FROM order_status_history WHERE order_id=$1 AND to_status='PACKING'`, id); h != 1 {
		t.Fatalf("history PACKING rows: %d", h)
	}
	e.invariants()
}

type fakePacker struct {
	calls []int64
	err   error
}

func (f *fakePacker) AutoPrintPacking(_ context.Context, _ pgx.Tx, id int64) error {
	f.calls = append(f.calls, id)
	return f.err
}

func TestTransition_AC7_PackingHook_AC4_AfterComplete(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("T6")
	e.seedBatch(p, "A", 10, 10, 10000)
	ctx := context.Background()
	pr := auth.Principal{UserID: e.uid[auth.RoleStaff], Role: auth.RoleStaff}

	svc := order.NewService(e.app.Pool)
	fp := &fakePacker{}
	svc.Packing = fp
	var completed []string
	svc.AfterComplete = []order.Hook{func(_ context.Context, _ pgx.Tx, o *order.Order) error {
		completed = append(completed, fmt.Sprintf("%s/%s/%d", o.Code, o.Status, o.Total))
		return nil
	}}

	id := e.seedWeb(p, 2, time.Now().Add(time.Hour))
	step := func(to string) {
		t.Helper()
		if _, err := svc.Transition(ctx, pr, id, order.TransitionInput{To: to}, nil); err != nil {
			t.Fatalf("%s: %v", to, err)
		}
	}
	step("CONFIRMED")
	if len(fp.calls) != 1 || fp.calls[0] != id {
		t.Fatalf("packing hook calls: %v", fp.calls)
	}
	step("PACKING")
	step("READY_PICKUP")
	if len(completed) != 0 || len(fp.calls) != 1 {
		t.Fatalf("hooks fired early: %v %v", completed, fp.calls)
	}
	step("COMPLETED")
	if len(completed) != 1 || !strings.HasSuffix(completed[0], "/COMPLETED/50000") {
		t.Fatalf("AfterComplete: %v", completed)
	}

	// Hook in lỗi không làm hỏng transition (savepoint)
	fp.err = errors.New("printer down")
	id2 := e.seedWeb(p, 1, time.Now().Add(time.Hour))
	if _, err := svc.Transition(ctx, pr, id2, order.TransitionInput{To: "CONFIRMED"}, nil); err != nil {
		t.Fatalf("print failure must not fail transition: %v", err)
	}
	if e.status(id2) != "CONFIRMED" {
		t.Fatal("status")
	}
	// AfterComplete lỗi -> rollback cả transition
	svc.AfterComplete = []order.Hook{func(context.Context, pgx.Tx, *order.Order) error { return errors.New("boom") }}
	for _, to := range []string{"PACKING", "SHIPPING"} {
		if _, err := svc.Transition(ctx, pr, id2, order.TransitionInput{To: to}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Transition(ctx, pr, id2, order.TransitionInput{To: "COMPLETED"}, nil); err == nil {
		t.Fatal("expected hook error")
	}
	if e.status(id2) != "SHIPPING" {
		t.Fatalf("not rolled back: %s", e.status(id2))
	}
	if n := e.q1(`SELECT count(*) FROM payments WHERE order_id=$1`, id2); n != 0 {
		t.Fatal("payment not rolled back")
	}
}

func TestTransition_AC5_ExpiryCron_FakeClock(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("T7")
	a := e.seedBatch(p, "A", 10, 20, 10000)
	base := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	exp := base.Add(24 * time.Hour)

	stale := e.seedWeb(p, 2, exp)                  // NEW, hết hạn
	fresh := e.seedWeb(p, 3, exp.Add(2*time.Hour)) // NEW, chưa hết hạn
	confirmed := e.seedWeb(p, 4, exp)              // CONFIRMED giữ chỗ tới khi đóng gói
	e.mustTo(confirmed, "CONFIRMED")
	if e.reserved(p) != 9 {
		t.Fatalf("precondition %d", e.reserved(p))
	}

	svc := order.NewService(e.app.Pool)
	ctx := context.Background()
	clock := base.Add(23 * time.Hour)
	var errs []error
	now := func() time.Time { return clock }
	if n := worker.ExpireReservationsOnce(ctx, svc, now, func(err error) { errs = append(errs, err) }); n != 0 {
		t.Fatalf("before expiry cancelled %d", n)
	}
	clock = base.Add(25 * time.Hour)
	if n := worker.ExpireReservationsOnce(ctx, svc, now, func(err error) { errs = append(errs, err) }); n != 1 {
		t.Fatalf("after expiry cancelled %d (errs %v)", n, errs)
	}
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if e.status(stale) != "CANCELLED" || e.status(fresh) != "NEW" || e.status(confirmed) != "CONFIRMED" {
		t.Fatalf("statuses: %s %s %s", e.status(stale), e.status(fresh), e.status(confirmed))
	}
	if e.reserved(p) != 7 || e.qty(a) != 20 {
		t.Fatalf("reserved=%d on_hand=%d", e.reserved(p), e.qty(a))
	}
	if n := e.q1(`SELECT count(*) FROM stock_reservations WHERE order_id=$1 AND release_reason='EXPIRED' AND released_at IS NOT NULL`, stale); n != 1 {
		t.Fatalf("reservation EXPIRED rows: %d", n)
	}
	if n := e.q1(`SELECT count(*) FROM order_status_history WHERE order_id=$1 AND to_status='CANCELLED' AND changed_by IS NULL`, stale); n != 1 {
		t.Fatalf("history: %d", n)
	}
	if n := e.q1(`SELECT count(*) FROM outbox_events WHERE event_type='order.updated' AND (payload->>'order_id')::bigint=$1 AND payload->>'to'='CANCELLED'`, stale); n != 3 {
		t.Fatalf("outbox: %d", n)
	}
	var reason string
	var at time.Time
	if err := e.app.Pool.QueryRow(ctx, `SELECT cancel_reason, cancelled_at FROM orders WHERE id=$1`, stale).Scan(&reason, &at); err != nil {
		t.Fatal(err)
	}
	if reason != order.ReasonReservationExpired || !at.Equal(clock) {
		t.Fatalf("cancel fields: %q %v (want clock %v)", reason, at, clock)
	}
	// idempotent
	if n := worker.ExpireReservationsOnce(ctx, svc, now, nil); n != 0 {
		t.Fatalf("second run cancelled %d", n)
	}
	// 3 giờ sau: đơn fresh cũng hết hạn; CONFIRMED vẫn giữ
	clock = base.Add(28 * time.Hour)
	if n := worker.ExpireReservationsOnce(ctx, svc, now, nil); n != 1 {
		t.Fatalf("fresh expiry %d", n)
	}
	if e.status(fresh) != "CANCELLED" || e.status(confirmed) != "CONFIRMED" || e.reserved(p) != 4 {
		t.Fatalf("%s %s %d", e.status(fresh), e.status(confirmed), e.reserved(p))
	}
}

func TestTransition_RequiresAuth(t *testing.T) {
	e := newEnv(t)
	req := httptest.NewRequest(http.MethodPost, "/v1/orders/1/transition", strings.NewReader(`{"to":"CONFIRMED"}`))
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("got %d", rec.Code)
	}
}
