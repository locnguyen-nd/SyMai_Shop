package customer_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// B-19: thu nợ tiền mặt đồng thời với đóng ca không được rơi vào ca đã đóng (payment gắn ca phải nằm trong expected_cash).
func TestPayDebtVsShiftClose(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := e.mk("Khách race", "0912345678", 10_000_000)
	var staffID int64
	if err := e.app.Pool.QueryRow(ctx, `SELECT id FROM users WHERE username='staff'`).Scan(&staffID); err != nil {
		t.Fatal(err)
	}
	attached := 0
	for i := 0; i < 20; i++ {
		if err := e.seedDebt(c, 50_000, 10_000_000); err != nil {
			t.Fatal(err)
		}
		var sid int64
		if err := e.app.Pool.QueryRow(ctx, `INSERT INTO shifts(user_id, opening_cash) VALUES($1, 100000) RETURNING id`, staffID).Scan(&sid); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var payCode, closeCode int
		wg.Add(2)
		go func() {
			defer wg.Done()
			payCode, _ = e.do(auth.RoleStaff, "POST", fmt.Sprintf("/customers/%d/debt-payments", c), `{"method":"CASH","amount":50000}`, uuid.NewString())
		}()
		go func() {
			defer wg.Done()
			closeCode, _ = e.do(auth.RoleStaff, "POST", fmt.Sprintf("/pos/shifts/%d/close", sid), `{"closing_cash":0,"variance_reason":"race"}`, "")
		}()
		wg.Wait()
		if payCode != 201 || closeCode != 200 {
			t.Fatalf("iter %d: pay=%d close=%d", i, payCode, closeCode)
		}
		var n, sum, expected int64
		if err := e.app.Pool.QueryRow(ctx, `SELECT count(*), coalesce(sum(amount),0) FROM payments WHERE shift_id=$1`, sid).Scan(&n, &sum); err != nil {
			t.Fatal(err)
		}
		if err := e.app.Pool.QueryRow(ctx, `SELECT expected_cash FROM shifts WHERE id=$1`, sid).Scan(&expected); err != nil {
			t.Fatal(err)
		}
		if expected != 100000+sum {
			t.Fatalf("iter %d: payment landed in closed shift outside expected_cash: expected=%d sum=%d", i, expected, sum)
		}
		attached += int(n)
	}
	t.Logf("payments attached to the racing shift: %d/20", attached)
}

// waitBlocked đợi tới khi có backend khác đang chờ khóa (wait_event_type='Lock') với câu lệnh chứa substr.
func waitBlocked(t *testing.T, e *env, substr string) bool {
	t.Helper()
	for i := 0; i < 100; i++ {
		var n int
		if err := e.app.Pool.QueryRow(context.Background(),
			`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type='Lock' AND query ILIKE '%'||$1||'%' AND pid<>pg_backend_pid()`, substr).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

func (e *env) openShift(t *testing.T) (staffID, sid int64) {
	t.Helper()
	ctx := context.Background()
	if err := e.app.Pool.QueryRow(ctx, `SELECT id FROM users WHERE username='staff'`).Scan(&staffID); err != nil {
		t.Fatal(err)
	}
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO shifts(user_id, opening_cash) VALUES($1, 100000) RETURNING id`, staffID).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	return
}

// B-19 (xác định, không phụ thuộc lịch chạy): ép thứ tự xen kẽ bằng khóa giữ tay.
// (1) Đóng ca đang giữ khóa dòng ca -> thu nợ TM phải CHỜ (FOR SHARE); khi ca đóng xong, payment không gắn vào ca đã đóng.
func TestPayDebtWaitsForShiftCloseLock(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := e.mk("Khách khóa 1", "0912345679", 10_000_000)
	if err := e.seedDebt(c, 50_000, 10_000_000); err != nil {
		t.Fatal(err)
	}
	_, sid := e.openShift(t)
	tx, err := e.app.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var locked int64
	if err := tx.QueryRow(ctx, `SELECT id FROM shifts WHERE id=$1 FOR UPDATE`, sid).Scan(&locked); err != nil { // "đóng ca" đang chạy
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		code, _ := e.do(auth.RoleStaff, "POST", fmt.Sprintf("/customers/%d/debt-payments", c), `{"method":"CASH","amount":50000}`, uuid.NewString())
		done <- code
	}()
	if !waitBlocked(t, e, "FROM shifts") {
		_ = tx.Rollback(ctx)
		t.Fatal("PayDebt did not wait on the shift row lock (missing FOR SHARE): it could attach a payment to a closing shift")
	}
	select {
	case code := <-done:
		t.Fatalf("pay finished while shift row was locked: %d", code)
	default:
	}
	if _, err := tx.Exec(ctx, `UPDATE shifts SET closed_at=now(), closing_cash=100000, expected_cash=100000 WHERE id=$1`, sid); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if code := <-done; code != 201 {
		t.Fatalf("pay after close: %d", code)
	}
	var n int
	if err := e.app.Pool.QueryRow(ctx, `SELECT count(*) FROM payments WHERE shift_id=$1`, sid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("payment attached to already-closed shift: %d", n)
	}
	if got := e.balance(c); got != 0 {
		t.Fatalf("debt not paid: %d", got)
	}
}

// (2) Thu nợ đã đọc ca (giữ FOR SHARE) -> đóng ca phải CHỜ, rồi expected_cash gồm payment đó.
func TestShiftCloseWaitsForInflightPayment(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := e.mk("Khách khóa 2", "0912345680", 10_000_000)
	staffID, sid := e.openShift(t)
	tx, err := e.app.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var locked int64
	if err := tx.QueryRow(ctx, `SELECT id FROM shifts WHERE id=$1 FOR SHARE`, sid).Scan(&locked); err != nil { // thu nợ đang giữa TX
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		code, _ := e.do(auth.RoleStaff, "POST", fmt.Sprintf("/pos/shifts/%d/close", sid), `{"closing_cash":150000}`, "")
		done <- code
	}()
	if !waitBlocked(t, e, "shifts") {
		_ = tx.Rollback(ctx)
		t.Fatal("shift close did not wait for in-flight payment (missing FOR UPDATE on shift)")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO payments (order_id, customer_id, method, amount, cash_received, change_amount, shift_id, created_by)
		VALUES (NULL,$1,'CASH',50000,50000,0,$2,$3)`, c, sid, staffID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if code := <-done; code != 200 {
		t.Fatalf("close: %d", code)
	}
	var expected int64
	if err := e.app.Pool.QueryRow(ctx, `SELECT expected_cash FROM shifts WHERE id=$1`, sid).Scan(&expected); err != nil {
		t.Fatal(err)
	}
	if expected != 150000 {
		t.Fatalf("expected_cash=%d, want 150000 (payment missed)", expected)
	}
}

// waitBlocked đợi tới khi có backend khác đang chờ khóa (wait_event_type='Lock') với câu lệnh chứa substr.
func waitBlocked(t *testing.T, e *env, substr string) bool {
	t.Helper()
	for i := 0; i < 100; i++ {
		var n int
		if err := e.app.Pool.QueryRow(context.Background(),
			`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type='Lock' AND query ILIKE '%'||$1||'%' AND pid<>pg_backend_pid()`, substr).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

// B-19 (xác định, không phụ thuộc lịch chạy): ép thứ tự xen kẽ bằng khóa giữ tay.
// (1) Đóng ca đang giữ khóa dòng ca -> thu nợ TM phải CHỜ (FOR SHARE); khi ca đóng xong, payment không được gắn vào ca đã đóng.
func TestPayDebtWaitsForShiftCloseLock(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := e.mk("Khách khóa 1", "0912345679", 10_000_000)
	if err := e.seedDebt(c, 50_000, 10_000_000); err != nil {
		t.Fatal(err)
	}
	var staffID, sid int64
	if err := e.app.Pool.QueryRow(ctx, `SELECT id FROM users WHERE username='staff'`).Scan(&staffID); err != nil {
		t.Fatal(err)
	}
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO shifts(user_id, opening_cash) VALUES($1, 100000) RETURNING id`, staffID).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	tx, err := e.app.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var locked int64
	if err := tx.QueryRow(ctx, `SELECT id FROM shifts WHERE id=$1 FOR UPDATE`, sid).Scan(&locked); err != nil { // "đóng ca" đang chạy
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		code, _ := e.do(auth.RoleStaff, "POST", fmt.Sprintf("/customers/%d/debt-payments", c), `{"method":"CASH","amount":50000}`, uuid.NewString())
		done <- code
	}()
	if !waitBlocked(t, e, "FROM shifts") {
		_, _ = tx.Exec(ctx, `ROLLBACK`)
		t.Fatal("PayDebt did not wait on the shift row lock (missing FOR SHARE): it could attach a payment to a closing shift")
	}
	select {
	case code := <-done:
		t.Fatalf("pay finished while shift row was locked: %d", code)
	default:
	}
	if _, err := tx.Exec(ctx, `UPDATE shifts SET closed_at=now(), closing_cash=100000, expected_cash=100000 WHERE id=$1`, sid); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if code := <-done; code != 201 {
		t.Fatalf("pay after close: %d", code)
	}
	var n int
	if err := e.app.Pool.QueryRow(ctx, `SELECT count(*) FROM payments WHERE shift_id=$1`, sid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("payment attached to already-closed shift: %d", n)
	}
	if got := e.balance(c); got != 0 {
		t.Fatalf("debt not paid: %d", got)
	}
}

// (2) Thu nợ đã đọc ca (giữ FOR SHARE) -> đóng ca phải CHỜ, rồi expected_cash gồm payment đó.
func TestShiftCloseWaitsForInflightPayment(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := e.mk("Khách khóa 2", "0912345680", 10_000_000)
	var staffID, sid int64
	if err := e.app.Pool.QueryRow(ctx, `SELECT id FROM users WHERE username='staff'`).Scan(&staffID); err != nil {
		t.Fatal(err)
	}
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO shifts(user_id, opening_cash) VALUES($1, 100000) RETURNING id`, staffID).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	tx, err := e.app.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var locked int64
	if err := tx.QueryRow(ctx, `SELECT id FROM shifts WHERE id=$1 FOR SHARE`, sid).Scan(&locked); err != nil { // thu nợ đang giữa TX
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		code, _ := e.do(auth.RoleStaff, "POST", fmt.Sprintf("/pos/shifts/%d/close", sid), `{"closing_cash":150000}`, "")
		done <- code
	}()
	if !waitBlocked(t, e, "shifts") {
		t.Fatal("shift close did not wait for in-flight payment (missing FOR UPDATE on shift)")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO payments (order_id, customer_id, method, amount, cash_received, change_amount, shift_id, created_by)
		VALUES (NULL,$1,'CASH',50000,50000,0,$2,$3)`, c, sid, staffID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if code := <-done; code != 200 {
		t.Fatalf("close: %d", code)
	}
	var expected int64
	if err := e.app.Pool.QueryRow(ctx, `SELECT expected_cash FROM shifts WHERE id=$1`, sid).Scan(&expected); err != nil {
		t.Fatal(err)
	}
	if expected != 150000 {
		t.Fatalf("expected_cash=%d, want 150000 (payment missed)", expected)
	}
}
