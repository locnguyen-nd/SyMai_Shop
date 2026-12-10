package inventory_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

func TestSupplierReturn_ByBatch_Ledger_Idempotent_Limits(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("SR1", true, 0)
	a := e.batch(p, "A", 30, 10) // unit_cost 1000
	b := e.batch(p, "B", 60, 5)
	sup := e.q1(`INSERT INTO suppliers (name) VALUES ('NCC trả hàng') RETURNING id`)
	e.q1(`INSERT INTO supplier_debt_ledger (supplier_id, type, amount) VALUES ($1,'RECEIPT',50000) RETURNING id`, sup)

	key := uuid.NewString()
	body := fmt.Sprintf(`{"supplier_id":%d,"reason":"Lỗi NCC","items":[{"batch_id":%d,"base_qty":4},{"batch_id":%d,"base_qty":2,"unit_cost":1500}]}`, sup, a, b)
	code, m := e.callH(auth.RoleOwner, http.MethodPost, "/suppliers/returns", body, "Idempotency-Key", key)
	if code != 201 || num(m, "total_amount") != 4*1000+2*1500 || num(m, "balance_after") != 50000-7000 || m["status"] != "COMPLETED" {
		t.Fatalf("return %d %v", code, m)
	}
	// trừ đúng lô, movement SUPPLIER_RETURN, product_stock khớp
	if e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, a) != 6 || e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, b) != 3 {
		t.Fatal("batch qty")
	}
	if e.q1(`SELECT count(*) FROM stock_movements WHERE type='SUPPLIER_RETURN' AND ref_type='supplier_return' AND qty_delta<0`) != 2 ||
		e.q1(`SELECT count(*) FROM supplier_debt_ledger WHERE supplier_id=$1 AND type='RETURN' AND amount=-7000`, sup) != 1 {
		t.Fatal("movements / ledger")
	}
	e.invariants()

	// replay cùng Idempotency-Key: không trừ thêm
	if code, _ := e.callH(auth.RoleOwner, http.MethodPost, "/suppliers/returns", body, "Idempotency-Key", key); code != 201 || e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, a) != 6 {
		t.Fatalf("replay %d", code)
	}
	// vượt tồn lô -> 409 INSUFFICIENT_STOCK, không đổi gì
	over := fmt.Sprintf(`{"supplier_id":%d,"items":[{"batch_id":%d,"base_qty":7}]}`, sup, a)
	if code, m := e.callH(auth.RoleOwner, http.MethodPost, "/suppliers/returns", over, "Idempotency-Key", uuid.NewString()); code != 409 || m["code"] != "INSUFFICIENT_STOCK" {
		t.Fatalf("over %d %v", code, m)
	}
	// thiếu key -> 422; STAFF -> 403; NCC không có -> 404; lô trùng -> 422
	if code, _ := e.callH(auth.RoleOwner, http.MethodPost, "/suppliers/returns", over); code != 422 {
		t.Fatalf("no key %d", code)
	}
	if code, _ := e.callH(auth.RoleStaff, http.MethodPost, "/suppliers/returns", over, "Idempotency-Key", uuid.NewString()); code != 403 {
		t.Fatalf("staff %d", code)
	}
	nf := fmt.Sprintf(`{"supplier_id":999999,"items":[{"batch_id":%d,"base_qty":1}]}`, a)
	if code, _ := e.callH(auth.RoleOwner, http.MethodPost, "/suppliers/returns", nf, "Idempotency-Key", uuid.NewString()); code != 404 {
		t.Fatalf("supplier 404 %d", code)
	}
	dup := fmt.Sprintf(`{"supplier_id":%d,"items":[{"batch_id":%d,"base_qty":1},{"batch_id":%d,"base_qty":1}]}`, sup, a, a)
	if code, _ := e.callH(auth.RoleOwner, http.MethodPost, "/suppliers/returns", dup, "Idempotency-Key", uuid.NewString()); code != 422 {
		t.Fatalf("dup %d", code)
	}
	if e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, a) != 6 {
		t.Fatal("failed returns must not change stock")
	}
	e.invariants()
}

func TestStocktakeCancel(t *testing.T) {
	e := newEnv(t)
	b1 := e.brand("CB1")
	p := e.seedProduct("CAN1", true, 0)
	e.setBrand(p, b1)
	e.batch(p, "A", 30, 10)
	mk := func() int64 {
		code, st := e.callH(auth.RoleStaff, http.MethodPost, "/inventory/stocktakes", fmt.Sprintf(`{"name":"K","scope":{"brand_ids":[%d]}}`, b1))
		if code != 201 {
			t.Fatalf("create %d %v", code, st)
		}
		return num(st, "id")
	}
	id := mk()
	path := fmt.Sprintf("/inventory/stocktakes/%d/cancel", id)
	if code, _ := e.callH(auth.RoleStaff, http.MethodPost, path, ""); code != 403 {
		t.Fatalf("staff cancel %d", code)
	}
	code, st := e.callH(auth.RoleOwner, http.MethodPost, path, "")
	if code != 200 || st["status"] != "CANCELLED" {
		t.Fatalf("cancel %d %v", code, st)
	}
	if code, m := e.callH(auth.RoleOwner, http.MethodPost, path, ""); code != 409 || m["code"] != "STOCKTAKE_NOT_CANCELLABLE" {
		t.Fatalf("cancel twice %d %v", code, m)
	}
	// phạm vi được giải phóng: tạo lại cùng phạm vi được; REVIEW cũng hủy được
	id2 := mk()
	if code, _ := e.callH(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/inventory/stocktakes/%d/submit", id2), ""); code != 200 {
		t.Fatalf("submit %d", code)
	}
	if code, st := e.callH(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/inventory/stocktakes/%d/cancel", id2), ""); code != 200 || st["status"] != "CANCELLED" {
		t.Fatalf("cancel review %d %v", code, st)
	}
	if code, _ := e.callH(auth.RoleOwner, http.MethodPost, "/inventory/stocktakes/999999/cancel", ""); code != 404 {
		t.Fatalf("404 %d", code)
	}
	if e.q1(`SELECT count(*) FROM audit_logs WHERE action='stocktake.cancel'`) != 2 || e.q1(`SELECT count(*) FROM stock_adjustments WHERE kind='STOCKTAKE'`) != 0 {
		t.Fatal("audit / no adjustment")
	}
}
