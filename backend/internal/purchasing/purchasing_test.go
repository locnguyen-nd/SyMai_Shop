package purchasing_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

type env struct {
	t   *testing.T
	app *testutil.App
	tok map[auth.Role]string
	uid map[auth.Role]int64
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, app: testutil.NewApp(t), tok: map[auth.Role]string{}, uid: map[auth.Role]int64{}}
	for _, r := range []auth.Role{auth.RoleOwner, auth.RoleStaff} {
		var id int64
		if err := e.app.Pool.QueryRow(context.Background(),
			`INSERT INTO users (username, full_name, password_hash, role, max_discount_pct) VALUES ($1::citext,$1::text,'x',$2::user_role,5) RETURNING id`,
			strings.ToLower(string(r)), string(r)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		tok, _, err := e.app.Tokens.Issue(id, r, "s-"+string(r))
		if err != nil {
			t.Fatal(err)
		}
		e.tok[r], e.uid[r] = tok, id
	}
	return e
}

func (e *env) call(role auth.Role, method, path, body string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) n(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatal(err)
	}
	return v
}

// seedProduct: SP + đơn vị Lon/Thùng(6), tồn avail, bán 30 ngày q30, min_stock.
func (e *env) seedProduct(sku string, avail, q30, minStock int64) (pid, lon, thung int64) {
	e.t.Helper()
	ctx := context.Background()
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO products (sku,name,slug,base_unit_name,min_stock) VALUES ($1::text,'SP '||$1::text,$1::text,'Lon',$2) RETURNING id`, sku, minStock).Scan(&pid); err != nil {
		e.t.Fatal(err)
	}
	_ = e.app.Pool.QueryRow(ctx, `INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Lon',1,true,25000) RETURNING id`, pid).Scan(&lon)
	_ = e.app.Pool.QueryRow(ctx, `INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Thùng',6,false,140000) RETURNING id`, pid).Scan(&thung)
	e.exec(`INSERT INTO product_stock (product_id, qty_on_hand) VALUES ($1,$2)`, pid, avail)
	e.exec(`INSERT INTO product_stats (product_id, qty_30d) VALUES ($1,$2)`, pid, q30)
	return
}

func (e *env) supplier(name string) int64 {
	var id int64
	if err := e.app.Pool.QueryRow(context.Background(), `INSERT INTO suppliers (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) lastReceipt(pid, unit, sup, cost int64) {
	var rid int64
	if err := e.app.Pool.QueryRow(context.Background(), `INSERT INTO goods_receipts (code, supplier_id, status, created_by, completed_at) VALUES ('PNX'||($1::bigint)::text,$2,'COMPLETED',$3,now()) RETURNING id`,
		pid, sup, e.uid[auth.RoleOwner]).Scan(&rid); err != nil {
		e.t.Fatal(err)
	}
	e.exec(`INSERT INTO goods_receipt_items (receipt_id, product_id, unit_id, qty, base_qty, unit_cost) VALUES ($1,$2,$3,1,6,$4)`, rid, pid, unit, cost)
}

func id(m map[string]any, k string) int64 { return int64(m[k].(float64)) }

func TestPurchaseOrderFlow(t *testing.T) {
	e := newEnv(t)
	sup := e.supplier("NCC A")
	p1, _, thung1 := e.seedProduct("A1", 10, 300, 100) // cần ceil(300*14/30)=140 − 10 = 130 → 22 thùng = 132
	e.lastReceipt(p1, thung1, sup, 140000)
	p2, _, _ := e.seedProduct("A2", 0, 60, 5) // chưa từng nhập → unassigned
	_, _, _ = e.seedProduct("A3", 500, 10, 5) // đủ hàng → bỏ qua

	// AC6: STAFF không tạo được
	if c, _ := e.call(auth.RoleStaff, "POST", "/purchase-orders/from-low-stock", `{}`); c != 403 {
		t.Fatalf("staff create %d", c)
	}
	// AC2: gợi ý
	c, m := e.call(auth.RoleOwner, "POST", "/purchase-orders/from-low-stock", `{"cover_days":14}`)
	if c != 201 {
		t.Fatalf("from-low-stock %d %v", c, m)
	}
	orders, un := m["orders"].([]any), m["unassigned"].([]any)
	if len(orders) != 1 || len(un) != 1 || id(un[0].(map[string]any), "product_id") != p1+1 && id(un[0].(map[string]any), "product_id") != p2 {
		t.Fatalf("orders=%v unassigned=%v", orders, un)
	}
	po := orders[0].(map[string]any)
	it := po["items"].([]any)[0].(map[string]any)
	if po["status"] != "DRAFT" || it["qty"].(float64) != 22 || it["base_qty"].(float64) != 132 || it["est_unit_cost"].(float64) != 140000 {
		t.Fatalf("po %v", po)
	}
	poID := id(po, "id")
	path := fmt.Sprintf("/purchase-orders/%d", poID)

	// STAFF xem được nhưng không thấy giá ước tính
	c, m = e.call(auth.RoleStaff, "GET", path, "")
	if c != 200 || m["items"].([]any)[0].(map[string]any)["est_unit_cost"] != nil {
		t.Fatalf("staff get %d %v", c, m)
	}
	// AC3: DRAFT sửa được, gửi → SENT, khóa số lượng
	if c, m = e.call(auth.RoleOwner, "PATCH", path, fmt.Sprintf(`{"note":"giao sớm","items":[{"product_id":%d,"unit_id":%d,"qty":20}]}`, p1, thung1)); c != 200 || m["items"].([]any)[0].(map[string]any)["qty"].(float64) != 20 {
		t.Fatalf("patch draft %d %v", c, m)
	}
	if c, _ = e.call(auth.RoleOwner, "POST", path+"/receive", ""); c != 409 {
		t.Fatalf("receive draft %d", c)
	}
	c, m = e.call(auth.RoleOwner, "POST", path+"/send", "")
	if c != 200 || m["status"] != "SENT" || !strings.Contains(m["text"].(string), po["code"].(string)) {
		t.Fatalf("send %d %v", c, m)
	}
	if c, _ = e.call(auth.RoleOwner, "PATCH", path, fmt.Sprintf(`{"items":[{"product_id":%d,"unit_id":%d,"qty":1}]}`, p1, thung1)); c != 409 {
		t.Fatalf("patch sent items %d", c)
	}
	if c, _ = e.call(auth.RoleOwner, "PATCH", path, `{"note":"đã gọi điện"}`); c != 200 {
		t.Fatalf("patch sent note %d", c)
	}
	// AC5: đang đặt hiện trong alerts (20 thùng = 120 lon)
	c, m = e.call(auth.RoleOwner, "GET", "/inventory/alerts", "")
	var onOrder float64 = -1
	for _, l := range m["low_stock"].([]any) {
		if id(l.(map[string]any), "product_id") == p1 {
			onOrder = l.(map[string]any)["on_order_base_qty"].(float64)
		}
	}
	if c != 200 || onOrder != 120 {
		t.Fatalf("alerts on_order=%v", onOrder)
	}
	// AC4: nhận lần 1 (giao thiếu: 8 thùng) → PARTIAL
	c, m = e.call(auth.RoleStaff, "POST", path+"/receive", "")
	if c != 201 || m["items"].([]any)[0].(map[string]any)["qty"].(float64) != 20 || m["items"].([]any)[0].(map[string]any)["unit_cost"] != nil {
		t.Fatalf("receive1 %d %v", c, m)
	}
	r1 := id(m, "id")
	e.exec(`UPDATE goods_receipt_items SET qty=8, base_qty=48, expiry_date=CURRENT_DATE+400 WHERE receipt_id=$1`, r1)
	// hủy PO khi chưa hoàn tất phiếu nhập vẫn được? — kiểm sau; trước hết hoàn tất
	if c, m = e.call(auth.RoleStaff, "POST", fmt.Sprintf("/inventory/receipts/%d/complete", r1), ""); c != 200 {
		t.Fatalf("complete1 %d %v", c, m)
	}
	_, m = e.call(auth.RoleOwner, "GET", path, "")
	if m["status"] != "PARTIAL" || m["items"].([]any)[0].(map[string]any)["received_base_qty"].(float64) != 48 {
		t.Fatalf("after r1 %v", m)
	}
	// nhận lần 2: phần còn thiếu 12 thùng; phiếu nhập hủy không cộng nhận
	c, m = e.call(auth.RoleOwner, "POST", path+"/receive", "")
	if c != 201 || m["items"].([]any)[0].(map[string]any)["qty"].(float64) != 12 {
		t.Fatalf("receive2 %d %v", c, m)
	}
	r2 := id(m, "id")
	e.exec(`UPDATE goods_receipts SET status='CANCELLED' WHERE id=$1`, r2)
	if got := e.n(`SELECT received_base_qty FROM purchase_order_items WHERE po_id=$1`, poID); got != 48 {
		t.Fatalf("cancelled receipt changed received=%d", got)
	}
	c, m = e.call(auth.RoleOwner, "POST", path+"/receive", "")
	if c != 201 {
		t.Fatalf("receive3 %d %v", c, m)
	}
	r3 := id(m, "id")
	e.exec(`UPDATE goods_receipt_items SET expiry_date=CURRENT_DATE+400 WHERE receipt_id=$1`, r3)
	if c, m = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/inventory/receipts/%d/complete", r3), ""); c != 200 {
		t.Fatalf("complete3 %d %v", c, m)
	}
	_, m = e.call(auth.RoleOwner, "GET", path, "")
	if m["status"] != "RECEIVED" || m["items"].([]any)[0].(map[string]any)["received_base_qty"].(float64) != 120 {
		t.Fatalf("final %v", m)
	}
	if c, _ = e.call(auth.RoleOwner, "POST", path+"/receive", ""); c != 409 {
		t.Fatalf("receive done %d", c)
	}
	// AC5: hủy khi đã nhận → 409
	if c, _ = e.call(auth.RoleOwner, "POST", path+"/cancel", ""); c != 409 {
		t.Fatalf("cancel received %d", c)
	}
}

func TestPurchaseOrder_CancelAndValidation(t *testing.T) {
	e := newEnv(t)
	sup := e.supplier("NCC B")
	p, lon, thung := e.seedProduct("B1", 0, 0, 0)
	other, otherLon, _ := e.seedProduct("B2", 0, 0, 0)
	_ = lon
	body := func(items string) string { return fmt.Sprintf(`{"supplier_id":%d,"items":%s}`, sup, items) }
	for name, b := range map[string]string{
		"no items":     body(`[]`),
		"zero qty":     body(fmt.Sprintf(`[{"product_id":%d,"unit_id":%d,"qty":0}]`, p, thung)),
		"wrong unit":   body(fmt.Sprintf(`[{"product_id":%d,"unit_id":%d,"qty":1}]`, p, otherLon)),
		"no supplier":  fmt.Sprintf(`{"items":[{"product_id":%d,"unit_id":%d,"qty":1}]}`, p, thung),
		"bad supplier": fmt.Sprintf(`{"supplier_id":999999,"items":[{"product_id":%d,"unit_id":%d,"qty":1}]}`, p, thung),
	} {
		if c, m := e.call(auth.RoleOwner, "POST", "/purchase-orders", b); c != http.StatusUnprocessableEntity {
			t.Fatalf("%s: %d %v", name, c, m)
		}
	}
	_ = other
	c, m := e.call(auth.RoleOwner, "POST", "/purchase-orders", body(fmt.Sprintf(`[{"product_id":%d,"unit_id":%d,"qty":3,"est_unit_cost":130000}]`, p, thung)))
	if c != 201 {
		t.Fatalf("create %d %v", c, m)
	}
	path := fmt.Sprintf("/purchase-orders/%d", id(m, "id"))
	if c, _ := e.call(auth.RoleOwner, "GET", "/purchase-orders?status=DRAFT", ""); c != 200 {
		t.Fatalf("list %d", c)
	}
	// Phân trang: có limit → {items,next_cursor}; trang cuối next_cursor = null.
	if c, pm := e.call(auth.RoleOwner, "GET", "/purchase-orders?limit=1", ""); c != 200 || len(pm["items"].([]any)) != 1 || pm["next_cursor"] != nil {
		t.Fatalf("paged list %d %v", c, pm)
	}
	if c, _ := e.call(auth.RoleOwner, "GET", "/purchase-orders?limit=0", ""); c != 422 {
		t.Fatalf("limit 0 %d", c)
	}
	if c, _ := e.call(auth.RoleOwner, "GET", "/purchase-orders?status=XX", ""); c != 422 {
		t.Fatalf("bad status %d", c)
	}
	if c, _ := e.call(auth.RoleOwner, "GET", "/purchase-orders/999999", ""); c != 404 {
		t.Fatalf("404 %d", c)
	}
	// gửi rồi tạo phiếu nhập nháp, hủy PO → phiếu nháp bị hủy theo
	if c, _ := e.call(auth.RoleOwner, "POST", path+"/send", ""); c != 200 {
		t.Fatal("send")
	}
	c, m = e.call(auth.RoleOwner, "POST", path+"/receive", "")
	if c != 201 {
		t.Fatalf("receive %d", c)
	}
	rid := id(m, "id")
	if c, m = e.call(auth.RoleOwner, "POST", path+"/cancel", ""); c != 200 || m["status"] != "CANCELLED" {
		t.Fatalf("cancel %d %v", c, m)
	}
	if st := e.n(`SELECT (status='CANCELLED')::int FROM goods_receipts WHERE id=$1`, rid); st != 1 {
		t.Fatal("draft receipt not cancelled")
	}
	if c, _ := e.call(auth.RoleOwner, "POST", path+"/cancel", ""); c != 409 {
		t.Fatalf("cancel twice %d", c)
	}
	if c, _ := e.call(auth.RoleOwner, "POST", path+"/send", ""); c != 409 {
		t.Fatalf("send cancelled %d", c)
	}
}
