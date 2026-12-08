package inventory_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

func (e *env) callH(role auth.Role, method, path, body string, hdr ...string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *env) brand(name string) int64 {
	e.t.Helper()
	var id int64
	if err := e.app.Pool.QueryRow(context.Background(),
		`INSERT INTO brands(name, slug) VALUES ($1,$1) RETURNING id`, name).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) setBrand(p product, brandID int64) {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(), `UPDATE products SET brand_id=$2 WHERE id=$1`, p.id, brandID); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) scan(stID int64, id string, unit int64, batchID int64, qty int, extra string) (int, map[string]any) {
	b := ""
	if batchID > 0 {
		b = fmt.Sprintf(`"batch_id":%d,`, batchID)
	}
	return e.callH(auth.RoleStaff, http.MethodPost, fmt.Sprintf("/inventory/stocktakes/%d/scans", stID),
		fmt.Sprintf(`{"client_scan_id":%q,"unit_id":%d,%s%s"qty":%d}`, id, unit, b, extra, qty))
}

func TestStocktakeFlowAndApply(t *testing.T) {
	e := newEnv(t)
	b1, b2 := e.brand("B1"), e.brand("B2")
	p1 := e.seedProduct("ST1", true, 0)
	p2 := e.seedProduct("ST2", true, 0)
	e.setBrand(p1, b1)
	e.setBrand(p2, b2)
	a := e.batch(p1, "A", 30, 10)
	b := e.batch(p1, "B", 60, 5)
	e.batch(p2, "X", 30, 4)

	code, st := e.callH(auth.RoleStaff, http.MethodPost, "/inventory/stocktakes", fmt.Sprintf(`{"name":"Kiem B1","scope":{"brand_ids":[%d]}}`, b1))
	if code != 201 || st["status"] != "COUNTING" {
		t.Fatalf("create: %d %v", code, st)
	}
	stID := num(st, "id")
	if num(st["progress"].(map[string]any), "lines") != 2 {
		t.Fatalf("lines: %v", st["progress"])
	}
	// BR-16: trùng phạm vi -> 409; phạm vi khác -> 201.
	if code, _ := e.callH(auth.RoleStaff, http.MethodPost, "/inventory/stocktakes", fmt.Sprintf(`{"name":"Trung","scope":{"brand_ids":[%d]}}`, b1)); code != 409 {
		t.Fatalf("overlap: %d", code)
	}
	if code, _ := e.callH(auth.RoleStaff, http.MethodPost, "/inventory/stocktakes", fmt.Sprintf(`{"name":"B2","scope":{"brand_ids":[%d]}}`, b2)); code != 201 {
		t.Fatalf("other scope: %d", code)
	}

	s1 := uuid.NewString()
	if code, r := e.scan(stID, s1, p1.baseUnit, a, 8, ""); code != 200 || num(r, "counted_qty") != 8 || num(r, "expected_qty") != 10 {
		t.Fatalf("scan1: %d %v", code, r)
	}
	if code, r := e.scan(stID, s1, p1.baseUnit, a, 8, ""); code != 200 || num(r, "counted_qty") != 8 { // gửi lại
		t.Fatalf("replay: %d %v", code, r)
	}
	if code, r := e.scan(stID, uuid.NewString(), p1.boxUnit, b, 1, ""); code != 200 || num(r, "counted_qty") != 6 {
		t.Fatalf("box: %d %v", code, r)
	}
	if code, r := e.scan(stID, uuid.NewString(), p1.baseUnit, b, -1, ""); code != 200 || num(r, "counted_qty") != 5 {
		t.Fatalf("undo: %d %v", code, r)
	}
	if code, _ := e.scan(stID, uuid.NewString(), p1.baseUnit, b, -50, ""); code != 422 {
		t.Fatalf("undo too much: %d", code)
	}
	newLot := fmt.Sprintf(`"batch_code":"NEW1","expiry_date":%q,`, ds(today().AddDate(0, 0, 90)))
	if code, r := e.scan(stID, uuid.NewString(), p1.baseUnit, 0, 3, newLot); code != 200 || num(r, "counted_qty") != 3 {
		t.Fatalf("new lot: %d %v", code, r)
	}
	if code, _ := e.scan(stID, uuid.NewString(), p1.baseUnit, 0, 3, ""); code != 422 { // lô mới thiếu mã/HSD
		t.Fatalf("new lot w/o code: %d", code)
	}
	if code, r := e.scan(stID, uuid.NewString(), p2.baseUnit, 0, 1, `"batch_code":"X","expiry_date":"`+ds(today().AddDate(0, 0, 30))+`",`); code != 409 || r["code"] != "PRODUCT_OUT_OF_SCOPE" {
		t.Fatalf("out of scope: %d %v", code, r)
	}

	code, v := e.callH(auth.RoleOwner, http.MethodGet, fmt.Sprintf("/inventory/stocktakes/%d/variance", stID), "")
	if code != 200 {
		t.Fatalf("variance: %d", code)
	}
	sum := v["summary"].(map[string]any)
	if num(sum, "lines") != 3 || num(sum, "counted") != 3 || num(sum, "over_value") != 3000 || num(sum, "short_value") != 2000 {
		t.Fatalf("summary: %v", sum)
	}
	_, v = e.callH(auth.RoleOwner, http.MethodGet, fmt.Sprintf("/inventory/stocktakes/%d/variance?filter=short", stID), "")
	if len(v["items"].([]any)) != 1 {
		t.Fatalf("short filter: %v", v["items"])
	}
	_, v = e.callH(auth.RoleStaff, http.MethodGet, fmt.Sprintf("/inventory/stocktakes/%d/variance", stID), "")
	if v["summary"].(map[string]any)["over_value"].(float64) != 0 {
		t.Fatalf("staff must not see values: %v", v["summary"])
	}

	// Apply trước submit -> 409; STAFF -> 403.
	k := uuid.NewString()
	if code, r := e.callH(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/inventory/stocktakes/%d/apply", stID), `{}`, "Idempotency-Key", k); code != 409 || r["code"] != "STOCKTAKE_NOT_REVIEW" {
		t.Fatalf("apply early: %d %v", code, r)
	}
	if code, _ := e.callH(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/inventory/stocktakes/%d/submit", stID), ""); code != 200 {
		t.Fatalf("submit: %d", code)
	}
	if code, r := e.scan(stID, uuid.NewString(), p1.baseUnit, a, 1, ""); code != 409 || r["code"] != "STOCKTAKE_NOT_COUNTING" {
		t.Fatalf("scan after submit: %d %v", code, r)
	}
	if code, _ := e.scan(stID, s1, p1.baseUnit, a, 8, ""); code != 200 { // replay vẫn trả kết quả cũ
		t.Fatalf("replay after submit: %d", code)
	}
	path := fmt.Sprintf("/inventory/stocktakes/%d/apply", stID)
	if code, _ := e.callH(auth.RoleStaff, http.MethodPost, path, `{}`, "Idempotency-Key", uuid.NewString()); code != 403 {
		t.Fatalf("staff apply: %d", code)
	}
	if code, _ := e.callH(auth.RoleOwner, http.MethodPost, path, `{}`); code != 422 {
		t.Fatalf("apply w/o key: %d", code)
	}
	if code, r := e.callH(auth.RoleOwner, http.MethodPost, path, `{"uncounted_rule":"KEEP"}`, "Idempotency-Key", k); code != 200 || r["status"] != "APPLIED" {
		t.Fatalf("apply: %d %v", code, r)
	}
	// Apply lần 2 (khóa mới) không tác động thêm.
	if code, r := e.callH(auth.RoleOwner, http.MethodPost, path, `{}`, "Idempotency-Key", uuid.NewString()); code != 200 || r["status"] != "APPLIED" {
		t.Fatalf("apply twice: %d %v", code, r)
	}
	if n := e.q1(`SELECT count(*) FROM stock_adjustments WHERE kind='STOCKTAKE'`); n != 1 {
		t.Fatalf("adjustments: %d", n)
	}
	if n := e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, a); n != 8 {
		t.Fatalf("batch A: %d", n)
	}
	if n := e.q1(`SELECT qty_on_hand FROM stock_batches WHERE product_id=$1 AND batch_code='NEW1'`, p1.id); n != 3 {
		t.Fatalf("new lot: %d", n)
	}
	if n := e.q1(`SELECT qty_on_hand FROM product_stock WHERE product_id=$1`, p1.id); n != 16 {
		t.Fatalf("product_stock: %d", n)
	}
	e.invariants()
}

func TestStocktakeZeroRule(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("STZ", true, 0)
	a := e.batch(p, "A", 30, 10)
	b := e.batch(p, "B", 40, 7)
	_, st := e.callH(auth.RoleOwner, http.MethodPost, "/inventory/stocktakes", `{"name":"All","scope":{"all":true}}`)
	id := num(st, "id")
	e.scan(id, uuid.NewString(), p.baseUnit, a, 10, "")
	e.callH(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/inventory/stocktakes/%d/submit", id), "")
	if code, r := e.callH(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/inventory/stocktakes/%d/apply", id), `{"uncounted_rule":"ZERO"}`, "Idempotency-Key", uuid.NewString()); code != 200 {
		t.Fatalf("apply: %d %v", code, r)
	}
	if n := e.q1(`SELECT qty_on_hand FROM stock_batches WHERE id=$1`, b); n != 0 {
		t.Fatalf("uncounted should be zeroed: %d", n)
	}
	e.invariants()
}

func TestStocktakeConcurrentScans(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("STC", true, 0)
	a := e.batch(p, "A", 30, 100)
	_, st := e.callH(auth.RoleOwner, http.MethodPost, "/inventory/stocktakes", `{"name":"All","scope":{"all":true}}`)
	id := num(st, "id")
	dup := uuid.NewString()
	var wg sync.WaitGroup
	codes := make([]int, 40)
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sid := dup // 20 request cùng client_scan_id, 20 request khác nhau
			if i >= 20 {
				sid = uuid.NewString()
			}
			codes[i], _ = e.scan(id, sid, p.baseUnit, a, 1, "")
		}(i)
	}
	wg.Wait()
	for i, c := range codes {
		if c != 200 {
			t.Fatalf("scan %d: %d", i, c)
		}
	}
	if n := e.q1(`SELECT counted_qty FROM stocktake_counts WHERE stocktake_id=$1`, id); n != 21 {
		t.Fatalf("counted=%d want 21 (1 duplicate id + 20 distinct)", n)
	}
	if n := e.q1(`SELECT count(*) FROM stocktake_scans`); n != 21 {
		t.Fatalf("scans=%d", n)
	}
}

func TestReceiptCompleteWritesSupplierLedger(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("LED", true, 0)
	var sid int64
	if err := e.app.Pool.QueryRow(context.Background(), `INSERT INTO suppliers(name) VALUES ('NCC') RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"supplier_id":%d,"paid_amount":3000,"items":[{"unit_id":%d,"qty":10,"unit_cost":1000,"batch_code":"L1","expiry_date":%q}]}`,
		sid, p.baseUnit, ds(today().AddDate(0, 0, 30)))
	_, r := e.receipt(auth.RoleOwner, body)
	rid := num(r, "id")
	for i := 0; i < 2; i++ { // gọi lại không ghi thêm
		if code, _ := e.call(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/inventory/receipts/%d/complete", rid), ""); code != 200 {
			t.Fatalf("complete: %d", code)
		}
	}
	if n := e.q1(`SELECT COALESCE(SUM(amount),0) FROM supplier_debt_ledger WHERE supplier_id=$1 AND type='RECEIPT'`, sid); n != 7000 {
		t.Fatalf("ledger=%d want 7000", n)
	}
	if n := e.q1(`SELECT count(*) FROM supplier_debt_ledger WHERE supplier_id=$1`, sid); n != 1 {
		t.Fatalf("entries=%d", n)
	}
}
