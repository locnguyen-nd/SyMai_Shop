package customer_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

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
