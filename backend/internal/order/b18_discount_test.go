package order_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// B-18 (O-17): users.max_discount_pct=0 -> dùng settings.staff_max_discount_pct.
func TestB18_StaffMaxDiscountFromSettings(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	p := e.seedProduct("B18D")
	b := e.seedBatch(p, "B", 30, 50, 10000)
	if _, err := e.app.Pool.Exec(ctx, `UPDATE users SET max_discount_pct=0 WHERE id=$1`, e.uid[auth.RoleStaff]); err != nil {
		t.Fatal(err)
	}
	sell := func(disc int64) (int, map[string]any) {
		// 4 Lon x 25.000 = 100.000
		return e.sell(auth.RoleStaff, fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":4,"discount_amount":%d}],"payments":%s}`, p.lon, disc, cash(100000-disc)))
	}
	setSetting := func(v int) {
		if _, err := e.app.Pool.Exec(ctx, `UPDATE settings SET value=to_jsonb($1::int) WHERE key='staff_max_discount_pct'`, v); err != nil {
			t.Fatal(err)
		}
	}
	// mặc định 5%: đúng 5% được, 6% bị chặn
	if c, m := sell(5000); c != 201 {
		t.Fatalf("5%% with default setting: %d %v", c, m)
	}
	before := e.qty(b)
	if c, m := sell(6000); c != 403 || code(m) != "APPROVAL_REQUIRED" {
		t.Fatalf("6%% must need approval: %d %v", c, m)
	}
	if e.qty(b) != before {
		t.Fatal("stock changed on rejected discount")
	}
	// OWNER nâng ngưỡng lên 10% -> 6% qua, 11% bị chặn
	setSetting(10)
	if c, m := sell(6000); c != 201 {
		t.Fatalf("6%% with setting=10: %d %v", c, m)
	}
	if c, m := sell(11000); c != 403 {
		t.Fatalf("11%% with setting=10: %d %v", c, m)
	}
	// hạn mức riêng > 0 ưu tiên hơn settings
	if _, err := e.app.Pool.Exec(ctx, `UPDATE users SET max_discount_pct=2 WHERE id=$1`, e.uid[auth.RoleStaff]); err != nil {
		t.Fatal(err)
	}
	if c, m := sell(3000); c != 403 {
		t.Fatalf("3%% with personal 2%%: %d %v", c, m)
	}
	if c, m := sell(2000); c != 201 {
		t.Fatalf("2%% with personal 2%%: %d %v", c, m)
	}
	e.invariants()
}
