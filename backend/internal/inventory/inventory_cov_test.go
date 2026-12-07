package inventory_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/symaishop/symaishop/internal/inventory"
	"github.com/symaishop/symaishop/internal/platform/auth"
)

func (e *env) batch(p product, code string, expiryDays, qty int) int64 {
	e.t.Helper()
	r := e.receiptAndComplete(fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":%d,"unit_cost":1000,"batch_code":%q,"expiry_date":%q}]}`,
		p.baseUnit, qty, code, ds(today().AddDate(0, 0, expiryDays))))
	return num(r["items"].([]any)[0].(map[string]any), "batch_id")
}

// DeductFEFO gọi trực tiếp: thứ tự FEFO, tách lô, nhiều dòng cùng SP, bỏ lô khóa/hết hạn, lỗi thiếu hàng và tham số sai.
func TestDeductFEFODirect(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	p := e.seedProduct("FEFOD", true, 0)
	late := e.batch(p, "LATE", 90, 10)
	soon := e.batch(p, "SOON", 10, 4)
	blocked := e.batch(p, "BLK", 5, 50)
	if _, err := e.app.Pool.Exec(ctx, `UPDATE stock_batches SET is_blocked=true WHERE id=$1`, blocked); err != nil {
		t.Fatal(err)
	}
	expired := e.batch(p, "OLD", 20, 7)
	if _, err := e.app.Pool.Exec(ctx, `UPDATE stock_batches SET expiry_date=$2 WHERE id=$1`, expired, today().AddDate(0, 0, -1)); err != nil {
		t.Fatal(err)
	}
	var uid int64
	if err := e.app.Pool.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&uid); err != nil {
		t.Fatal(err)
	}

	run := func(reqs []inventory.FEFORequest, user int64) ([][]inventory.Allocation, error) {
		tx, err := e.app.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := inventory.LockProducts(ctx, tx, []int64{p.id}); err != nil {
			t.Fatal(err)
		}
		out, err := inventory.DeductFEFO(ctx, tx, today(), reqs, "ORDER", 1, user)
		if err != nil {
			_ = tx.Rollback(ctx)
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return out, nil
	}

	if out, err := run(nil, uid); err != nil || len(out) != 0 {
		t.Fatalf("empty: %v %v", out, err)
	}
	if _, err := run([]inventory.FEFORequest{{Key: 0, ProductID: p.id, BaseQty: 0}}, uid); err == nil {
		t.Fatal("qty 0 must fail")
	}
	_, err := run([]inventory.FEFORequest{{ProductID: p.id, BaseQty: 15}}, uid) // bán được 14
	var ins *inventory.InsufficientStockError
	if !errors.As(err, &ins) || ins.Available != 14 || ins.Requested != 15 || ins.Error() == "" {
		t.Fatalf("want insufficient 14/15, got %v", err)
	}
	if e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, soon) != 4 {
		t.Fatal("rollback must keep stock")
	}
	// 2 dòng cùng SP: dòng 1 lấy hết SOON + 1 từ LATE, dòng 2 lấy tiếp LATE. user 0 -> created_by NULL.
	out, err := run([]inventory.FEFORequest{{Key: 0, ProductID: p.id, BaseQty: 5}, {Key: 1, ProductID: p.id, BaseQty: 3}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(out[0]) != 2 || out[0][0].BatchID != soon || out[0][0].BaseQty != 4 || out[0][1].BatchID != late || out[0][1].BaseQty != 1 ||
		len(out[1]) != 1 || out[1][0].BatchID != late || out[1][0].BaseQty != 3 || out[0][0].UnitCost != 1000 {
		t.Fatalf("allocations %+v", out)
	}
	if e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, late) != 6 || e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, blocked) != 50 ||
		e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, expired) != 7 {
		t.Fatal("stock after deduct")
	}
	if e.q1(`SELECT count(*) FROM stock_movements WHERE type='SALE' AND ref_type='ORDER' AND created_by IS NULL`) != 2 {
		t.Fatal("movements")
	}
	e.invariants()
}

func TestInventoryHandlerErrors(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("HERR", true, 0)
	exp := ds(today().AddDate(1, 0, 0))
	code, rc := e.receipt(auth.RoleStaff, fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"unit_cost":5,"batch_code":"A","expiry_date":%q}]}`, p.baseUnit, exp))
	if code != 201 {
		t.Fatalf("%d", code)
	}
	pth := fmt.Sprintf("/inventory/receipts/%d/complete", num(rc, "id"))
	cases := []struct {
		name, method, path, body string
		role                     auth.Role
		want                     int
	}{
		{"receipt bad id", http.MethodPost, "/inventory/receipts/abc/complete", "", auth.RoleStaff, 404},
		{"receipt zero id", http.MethodPost, "/inventory/receipts/0/complete", "", auth.RoleStaff, 404},
		{"receipt unknown", http.MethodPost, "/inventory/receipts/999999/complete", "", auth.RoleStaff, 404},
		{"complete bad json", http.MethodPost, pth, "{not json", auth.RoleStaff, 422},
		{"complete unknown field", http.MethodPost, pth, `{"foo":1}`, auth.RoleStaff, 422},
		{"staff allow_past", http.MethodPost, pth, `{"allow_past_expiry":true}`, auth.RoleStaff, 403},
		{"anon complete", http.MethodPost, pth, "", "", 401},
		{"adj bad json", http.MethodPost, "/inventory/adjustments", "{x", auth.RoleStaff, 422},
		{"adj empty", http.MethodPost, "/inventory/adjustments", `{"kind":"STOCKTAKE","items":[]}`, auth.RoleStaff, 422},
		{"adj complete staff", http.MethodPost, "/inventory/adjustments/1/complete", "", auth.RoleStaff, 403},
		{"adj complete bad id", http.MethodPost, "/inventory/adjustments/zz/complete", "", auth.RoleOwner, 404},
		{"adj complete unknown", http.MethodPost, "/inventory/adjustments/999999/complete", "", auth.RoleOwner, 404},
		{"batches bad product", http.MethodGet, "/inventory/batches?product_id=x", "", auth.RoleStaff, 422},
		{"batches neg product", http.MethodGet, "/inventory/batches?product_id=-1", "", auth.RoleStaff, 422},
		{"batches bad date", http.MethodGet, "/inventory/batches?expiry_before=31-12-2026", "", auth.RoleStaff, 422},
		{"batches bad bool", http.MethodGet, "/inventory/batches?include_empty=maybe", "", auth.RoleStaff, 422},
		{"batches ok filters", http.MethodGet, fmt.Sprintf("/inventory/batches?product_id=%d&expiry_before=2999-01-01&include_empty=true", p.id), "", auth.RoleOwner, 200},
		{"batches anon", http.MethodGet, "/inventory/batches", "", "", 401},
		{"alerts anon", http.MethodGet, "/inventory/alerts", "", "", 401},
		{"alerts ok", http.MethodGet, "/inventory/alerts", "", auth.RoleOwner, 200},
	}
	for _, c := range cases {
		if got, m := e.call(c.role, c.method, c.path, c.body); got != c.want {
			t.Errorf("%s: want %d got %d %v", c.name, c.want, got, m)
		}
	}
	if code, _ := e.call(auth.RoleStaff, http.MethodPost, pth, ""); code != 200 {
		t.Fatalf("complete: %d", code)
	}
}
