package order_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/symaishop/symaishop/internal/order"
	"github.com/symaishop/symaishop/internal/platform/auth"
)

func metaActions(m map[string]any) []string {
	meta, _ := m["meta"].(map[string]any)
	raw, _ := meta["actions"].([]any)
	var out []string
	for _, a := range raw {
		out = append(out, a.(string))
	}
	return out
}

// B-20 (BR-18/O-04): chặn bán dưới giá vốn + duyệt giảm giá lớn. Gộp 1 DB cho mọi AC.
func TestB20_BelowCostAndApprovals(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	owner := e.uid[auth.RoleOwner]

	unusedTokens := func() int64 { return e.q1(`SELECT count(*) FROM approval_tokens WHERE used_at IS NULL`) }
	lon := func(p product, qty int, disc, orderDisc, pay int64, extra string) string {
		od := ""
		if orderDisc > 0 {
			od = fmt.Sprintf(`"order_discount":%d,`, orderDisc)
		}
		return fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":%d,"discount_amount":%d}],%s"payments":%s%s}`,
			p.lon, qty, disc, od, cash(pay), extra)
	}

	t.Run("AC1_AC2_staff_blocked_then_owner_token", func(t *testing.T) {
		p := e.seedProduct("B20A")
		b := e.seedBatch(p, "B", 30, 50, 30000) // vốn 30.000 > giá 25.000
		c, m := e.sell(auth.RoleStaff, lon(p, 2, 0, 0, 50000, ""))
		if c != 403 || code(m) != "APPROVAL_REQUIRED" {
			t.Fatalf("expect 403: %d %v", c, m)
		}
		if got := metaActions(m); !reflect.DeepEqual(got, []string{"BELOW_COST"}) {
			t.Fatalf("actions %v", got)
		}
		lines, _ := m["meta"].(map[string]any)["lines"].([]any)
		if len(lines) != 1 || num(lines[0].(map[string]any), "unit_price") != 25000 {
			t.Fatalf("lines meta %v", lines)
		}
		if _, leak := lines[0].(map[string]any)["unit_cost"]; leak { // STAFF không được thấy giá vốn
			t.Fatalf("unit_cost leaked to STAFF: %v", lines)
		}
		if strings.Contains(fmt.Sprint(m), "30000") {
			t.Fatalf("cost value leaked: %v", m)
		}
		if e.qty(b) != 50 || e.q1(`SELECT count(*) FROM orders`) != 0 || e.q1(`SELECT count(*) FROM order_items`) != 0 ||
			e.q1(`SELECT count(*) FROM audit_logs`) != 0 {
			t.Fatal("DB changed on 403")
		}
		e.invariants()

		// token sai action: vẫn 403 và token còn nguyên (rollback)
		wrong := issue(t, e, order.ActionDiscountOverLimit)
		if c, _ := e.sell(auth.RoleStaff, lon(p, 2, 0, 0, 50000, `,"approval_token":"`+wrong+`"`)); c != 403 {
			t.Fatalf("wrong action token: %d", c)
		}
		if unusedTokens() != 1 {
			t.Fatal("wrong-action token must stay unused")
		}
		// token BELOW_COST của OWNER
		tok := issue(t, e, order.ActionBelowCost)
		c, m = e.sell(auth.RoleStaff, lon(p, 2, 0, 0, 50000, `,"approval_token":"`+tok+`"`))
		if c != 201 {
			t.Fatalf("with token: %d %v", c, m)
		}
		oid := int64(num(m, "id"))
		if e.qty(b) != 48 {
			t.Fatalf("stock %d", e.qty(b))
		}
		if e.q1(`SELECT approved_by FROM orders WHERE id=$1`, oid) != owner {
			t.Fatal("orders.approved_by")
		}
		var reason string
		if err := e.app.Pool.QueryRow(ctx, `SELECT approval_reason FROM orders WHERE id=$1`, oid).Scan(&reason); err != nil || reason != "BELOW_COST" {
			t.Fatalf("approval_reason %q %v", reason, err)
		}
		if e.q1(`SELECT count(*) FROM order_items WHERE order_id=$1 AND sold_below_cost`, oid) != 1 {
			t.Fatal("sold_below_cost flag")
		}
		if e.q1(`SELECT count(*) FROM audit_logs WHERE action='order.sold_below_cost' AND user_id=$1 AND entity_type='order_item'
		          AND (after->>'order_id')::bigint=$2 AND (after->>'unit_price')::bigint=25000 AND (after->>'unit_cost')::bigint=30000
		          AND (after->>'seller_id')::bigint=$3`, owner, oid, e.uid[auth.RoleStaff]) != 1 {
			t.Fatal("audit row missing")
		}
		// token dùng 1 lần
		if c, m := e.sell(auth.RoleStaff, lon(p, 2, 0, 0, 50000, `,"approval_token":"`+tok+`"`)); c != 403 {
			t.Fatalf("token reuse: %d %v", c, m)
		}
		e.invariants()
	})

	t.Run("AC3_owner_no_token_but_flagged_and_audited", func(t *testing.T) {
		p := e.seedProduct("B20B")
		e.seedBatch(p, "B", 30, 10, 30000)
		c, m := e.sell(auth.RoleOwner, lon(p, 1, 0, 0, 25000, ""))
		if c != 201 {
			t.Fatalf("owner: %d %v", c, m)
		}
		oid := int64(num(m, "id"))
		if e.q1(`SELECT approved_by FROM orders WHERE id=$1`, oid) != owner ||
			e.q1(`SELECT count(*) FROM order_items WHERE order_id=$1 AND sold_below_cost`, oid) != 1 ||
			e.q1(`SELECT count(*) FROM audit_logs WHERE action='order.sold_below_cost' AND user_id=$1 AND (after->>'order_id')::bigint=$2`, owner, oid) != 1 {
			t.Fatal("owner below-cost not flagged/audited")
		}
		// bán có lãi: không gắn cờ, không duyệt
		q := e.seedProduct("B20B2")
		e.seedBatch(q, "B", 30, 10, 10000)
		c, m = e.sell(auth.RoleStaff, lon(q, 1, 0, 0, 25000, ""))
		if c != 201 {
			t.Fatalf("profitable: %d %v", c, m)
		}
		oid = int64(num(m, "id"))
		if e.q1(`SELECT count(*) FROM order_items WHERE order_id=$1 AND sold_below_cost`, oid) != 0 ||
			e.q1(`SELECT count(*) FROM orders WHERE id=$1 AND approved_by IS NULL`, oid) != 1 {
			t.Fatal("profitable order must not be flagged")
		}
		// bằng đúng giá vốn: không phải "dưới" vốn
		r := e.seedProduct("B20B3")
		e.seedBatch(r, "B", 30, 10, 25000)
		if c, m := e.sell(auth.RoleStaff, lon(r, 1, 0, 0, 25000, "")); c != 201 {
			t.Fatalf("price == cost: %d %v", c, m)
		}
	})

	t.Run("AC3_gift_line_not_blocked", func(t *testing.T) {
		gift := e.seedProduct("B20G")
		if _, err := e.app.Pool.Exec(ctx, `UPDATE product_units SET price=0 WHERE id=$1`, gift.lon); err != nil {
			t.Fatal(err)
		}
		gb := e.seedBatch(gift, "G", 30, 10, 8000)
		sale := e.seedProduct("B20G2")
		e.seedBatch(sale, "S", 30, 10, 10000)
		body := fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1},{"unit_id":%d,"qty":1}],"payments":%s}`, sale.lon, gift.lon, cash(25000))
		c, m := e.sell(auth.RoleStaff, body)
		if c != 201 {
			t.Fatalf("gift: %d %v", c, m)
		}
		if e.qty(gb) != 9 { // quà vẫn trừ kho FEFO
			t.Fatalf("gift stock %d", e.qty(gb))
		}
		if e.q1(`SELECT count(*) FROM order_items WHERE order_id=$1 AND sold_below_cost`, int64(num(m, "id"))) != 0 {
			t.Fatal("gift flagged")
		}
	})

	t.Run("AC1_net_price_orderdiscount_unit_factor_and_multibatch", func(t *testing.T) {
		// giảm cấp đơn kéo giá thực xuống dưới vốn (OWNER để khỏi dính hạn mức giảm giá)
		p := e.seedProduct("B20C")
		e.seedBatch(p, "B", 30, 20, 20000)
		c, m := e.sell(auth.RoleOwner, lon(p, 4, 0, 24000, 76000, "")) // net/lon = 19.000 < 20.000
		if c != 201 || e.q1(`SELECT count(*) FROM order_items WHERE order_id=$1 AND sold_below_cost`, int64(num(m, "id"))) != 1 {
			t.Fatalf("order-level discount below cost: %d %v", c, m)
		}
		// đơn vị Thùng (factor 6): vốn 25.000 x 6 = 150.000 > giá thùng 140.000
		q := e.seedProduct("B20D")
		b := e.seedBatch(q, "B", 30, 30, 25000)
		c, m = e.sell(auth.RoleStaff, one(q.thung, 1, cash(140000)))
		if c != 403 || code(m) != "APPROVAL_REQUIRED" {
			t.Fatalf("thung below cost: %d %v", c, m)
		}
		lines, _ := m["meta"].(map[string]any)["lines"].([]any)
		if _, leak := lines[0].(map[string]any)["unit_cost"]; len(lines) != 1 || leak {
			t.Fatalf("thung meta %v", lines)
		}
		if e.qty(b) != 30 {
			t.Fatal("stock changed")
		}
		// nhiều lô: lô sớm hạn rẻ, lô sau đắt hơn giá bán -> dòng trải qua lô đắt bị chặn
		r := e.seedProduct("B20E")
		e.seedBatch(r, "A", 10, 1, 10000)
		e.seedBatch(r, "B", 60, 5, 30000)
		if c, m := e.sell(auth.RoleStaff, lon(r, 2, 0, 0, 50000, "")); c != 403 {
			t.Fatalf("multi-batch: %d %v", c, m)
		}
		// chỉ lấy lô rẻ thì được
		if c, m := e.sell(auth.RoleStaff, lon(r, 1, 0, 0, 25000, "")); c != 201 {
			t.Fatalf("cheap batch only: %d %v", c, m)
		}
		e.invariants()
	})

	t.Run("AC4_staff_setting_discount_meta_action", func(t *testing.T) {
		p := e.seedProduct("B20F")
		b := e.seedBatch(p, "B", 30, 50, 10000)
		if _, err := e.app.Pool.Exec(ctx, `UPDATE users SET max_discount_pct=0 WHERE id=$1`, e.uid[auth.RoleStaff]); err != nil {
			t.Fatal(err)
		}
		if _, err := e.app.Pool.Exec(ctx, `UPDATE settings SET value=to_jsonb(5) WHERE key='staff_max_discount_pct'`); err != nil {
			t.Fatal(err)
		}
		// 6% > 5% (setting)
		c, m := e.sell(auth.RoleStaff, lon(p, 4, 6000, 0, 94000, ""))
		if c != 403 || code(m) != "APPROVAL_REQUIRED" || !reflect.DeepEqual(metaActions(m), []string{"DISCOUNT_OVER_LIMIT"}) {
			t.Fatalf("6%%: %d %v", c, m)
		}
		if e.qty(b) != 50 {
			t.Fatal("stock changed")
		}
		// đúng 5% qua
		if c, m := e.sell(auth.RoleStaff, lon(p, 4, 5000, 0, 95000, "")); c != 201 {
			t.Fatalf("5%%: %d %v", c, m)
		}
		// có token -> qua, audit ghi người duyệt
		tok := issue(t, e, order.ActionDiscountOverLimit)
		c, m = e.sell(auth.RoleStaff, lon(p, 4, 6000, 0, 94000, `,"approval_token":"`+tok+`"`))
		if c != 201 {
			t.Fatalf("with token: %d %v", c, m)
		}
		if e.q1(`SELECT count(*) FROM audit_logs WHERE action='order.approve_discount' AND user_id=$1 AND entity_id=$2`, owner, int64(num(m, "id"))) != 1 {
			t.Fatal("discount approval audit missing")
		}
		e.invariants()
	})

	t.Run("AC5_two_approvals_array_tokens", func(t *testing.T) {
		if _, err := e.app.Pool.Exec(ctx, `UPDATE users SET max_discount_pct=5 WHERE id=$1`, e.uid[auth.RoleStaff]); err != nil {
			t.Fatal(err)
		}
		p := e.seedProduct("B20H")
		b := e.seedBatch(p, "B", 30, 50, 30000)
		// 4 lon = 100.000, giảm 10.000 (10% > 5%) và giá thực 22.500 < vốn 30.000
		body := func(extra string) string { return lon(p, 4, 10000, 0, 90000, extra) }
		c, m := e.sell(auth.RoleStaff, body(""))
		if c != 403 || !reflect.DeepEqual(metaActions(m), []string{"DISCOUNT_OVER_LIMIT", "BELOW_COST"}) {
			t.Fatalf("both actions expected: %d %v", c, m)
		}
		// chỉ có token giảm giá -> còn thiếu BELOW_COST; token giảm giá không bị tiêu (rollback)
		d1 := issue(t, e, order.ActionDiscountOverLimit)
		c, m = e.sell(auth.RoleStaff, body(`,"approval_token":"`+d1+`"`))
		if c != 403 || !reflect.DeepEqual(metaActions(m), []string{"BELOW_COST"}) {
			t.Fatalf("only below-cost missing: %d %v", c, m)
		}
		// 2 token cùng action không thay thế nhau
		d2 := issue(t, e, order.ActionDiscountOverLimit)
		c, m = e.sell(auth.RoleStaff, body(`,"approval_tokens":["`+d1+`","`+d2+`"]`))
		if c != 403 || !reflect.DeepEqual(metaActions(m), []string{"BELOW_COST"}) {
			t.Fatalf("two same-action tokens: %d %v", c, m)
		}
		if e.qty(b) != 50 {
			t.Fatal("stock changed on rejected order")
		}
		before := e.q1(`SELECT count(*) FROM approval_tokens WHERE used_at IS NOT NULL`)
		bc := issue(t, e, order.ActionBelowCost)
		c, m = e.sell(auth.RoleStaff, body(`,"approval_tokens":["`+bc+`","`+d1+`"]`))
		if c != 201 {
			t.Fatalf("both tokens: %d %v", c, m)
		}
		oid := int64(num(m, "id"))
		if e.qty(b) != 46 {
			t.Fatalf("stock %d", e.qty(b))
		}
		if got := e.q1(`SELECT count(*) FROM approval_tokens WHERE used_at IS NOT NULL`); got != before+2 {
			t.Fatalf("used tokens %d, want %d", got, before+2)
		}
		var reason string
		if err := e.app.Pool.QueryRow(ctx, `SELECT approval_reason FROM orders WHERE id=$1`, oid).Scan(&reason); err != nil ||
			!strings.Contains(reason, "BELOW_COST") || !strings.Contains(reason, "DISCOUNT_OVER_LIMIT") {
			t.Fatalf("approval_reason %q %v", reason, err)
		}
		if e.q1(`SELECT count(*) FROM audit_logs WHERE (after->>'order_id')::bigint=$1 AND user_id=$2`, oid, owner) != 2 {
			t.Fatal("expected 2 audit rows")
		}
		// quá nhiều token bị validate
		toks := `["a","b","c","d","e","f"]`
		if c, _ := e.sell(auth.RoleStaff, body(`,"approval_tokens":`+toks)); c != 422 && c != 400 {
			t.Fatalf("too many tokens: %d", c)
		}
		e.invariants()
	})
}
