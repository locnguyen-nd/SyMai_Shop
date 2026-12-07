package order_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/order"
	"github.com/symaishop/symaishop/internal/platform/auth"
)

// B-20: đơn bị từ chối (APPROVAL_REQUIRED) không để lại dấu vết nào, kể cả khi dòng trước đã qua FEFO;
// cùng Idempotency-Key không bị "đốt", sau đó gửi lại kèm token thì thành công.
func TestB20_RejectionLeavesNoTrace(t *testing.T) {
	e := newEnv(t)
	good := e.seedProduct("B20I1")
	gb := e.seedBatch(good, "G", 30, 20, 10000)
	bad := e.seedProduct("B20I2")
	bb := e.seedBatch(bad, "B", 30, 20, 30000) // vốn 30.000 > giá 25.000

	snap := func() string {
		return fmt.Sprint(
			e.q1(`SELECT count(*) FROM orders`), e.q1(`SELECT count(*) FROM order_items`),
			e.q1(`SELECT count(*) FROM order_item_batches`), e.q1(`SELECT count(*) FROM payments`),
			e.q1(`SELECT count(*) FROM stock_movements`), e.q1(`SELECT count(*) FROM audit_logs`),
			e.q1(`SELECT count(*) FROM outbox_events`), e.q1(`SELECT coalesce(sum(qty_on_hand),0) FROM stock_batches`),
			e.q1(`SELECT coalesce(sum(qty_on_hand),0) FROM product_stock`),
			e.q1(`SELECT count(*) FROM approval_tokens WHERE used_at IS NOT NULL`))
	}
	body := func(extra string) string {
		return fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":3},{"unit_id":%d,"qty":2}],"payments":%s%s}`,
			good.lon, bad.lon, cash(75000+50000), extra)
	}
	tok := issue(t, e, order.ActionDiscountOverLimit) // sai action
	before := snap()
	key := uuid.NewString()
	for i := 0; i < 3; i++ {
		c, m, _ := e.post(auth.RoleStaff, body(`,"approval_token":"`+tok+`"`), key)
		if c != 403 || code(m) != "APPROVAL_REQUIRED" {
			t.Fatalf("try %d: %d %v", i, c, m)
		}
		if got := snap(); got != before {
			t.Fatalf("try %d: DB changed on rejection\nbefore %s\nafter  %s", i, before, got)
		}
	}
	if e.qty(gb) != 20 || e.qty(bb) != 20 {
		t.Fatalf("stock gb=%d bb=%d", e.qty(gb), e.qty(bb))
	}
	e.invariants()
	ok := issue(t, e, order.ActionBelowCost)
	c, m, _ := e.post(auth.RoleStaff, body(`,"approval_token":"`+ok+`"`), key)
	if c != 201 {
		t.Fatalf("retry same key: %d %v", c, m)
	}
	if e.qty(gb) != 17 || e.qty(bb) != 18 {
		t.Fatalf("after sale gb=%d bb=%d", e.qty(gb), e.qty(bb))
	}
	if e.q1(`SELECT count(*) FROM order_items WHERE sold_below_cost`) != 1 {
		t.Fatal("only the below-cost line must be flagged")
	}
	e.invariants()
}
