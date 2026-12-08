package inventory_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

func TestReceiptSuggestions(t *testing.T) {
	app := testutil.NewApp(t)
	ctx := context.Background()
	var uid int64
	if err := app.Pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, max_discount_pct) VALUES ('stf','stf','x','STAFF',5) RETURNING id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	tok, _, err := app.Tokens.Issue(uid, auth.RoleStaff, "s")
	if err != nil {
		t.Fatal(err)
	}
	q1 := func(sql string, args ...any) int64 {
		var v int64
		if err := app.Pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return v
	}
	get := func(path string) (int, map[string]any) {
		req := httptest.NewRequest("GET", "/v1"+path, strings.NewReader(""))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}
	pid := q1(`INSERT INTO products (sku,name,slug,base_unit_name) VALUES ('S1','S1','s1','Lon') RETURNING id`)
	unit := q1(`INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Thùng',12,false,300000) RETURNING id`, pid)
	sup := q1(`INSERT INTO suppliers (name) VALUES ('NCC A') RETURNING id`)

	if c, m := get(fmt.Sprintf("/inventory/receipt-suggestions?product_id=%d", pid)); c != 200 || m["found"] != false {
		t.Fatalf("no history %d %v", c, m)
	}
	if c, _ := get("/inventory/receipt-suggestions"); c != 422 {
		t.Fatalf("missing product_id %d", c)
	}

	rid := q1(`INSERT INTO goods_receipts (code, supplier_id, status, completed_at, created_by) VALUES ('PNSUG1',$1,'COMPLETED', now() - interval '10 days', $2) RETURNING id`, sup, uid)
	exp := time.Now().AddDate(0, 0, 170).Format("2006-01-02") // hạn 180 ngày từ lúc nhập 10 ngày trước
	if _, err := app.Pool.Exec(ctx, `INSERT INTO goods_receipt_items (receipt_id, product_id, unit_id, qty, base_qty, unit_cost, batch_code, expiry_date) VALUES ($1,$2,$3,5,60,200000,'LOT-9',$4::date)`, rid, pid, unit, exp); err != nil {
		t.Fatal(err)
	}
	c, m := get(fmt.Sprintf("/inventory/receipt-suggestions?product_id=%d&supplier_id=%d&unit_cost=230000", pid, sup))
	if c != 200 || m["found"] != true || m["unit_id"].(float64) != float64(unit) || m["unit_cost"].(float64) != 200000 || m["qty"].(float64) != 5 {
		t.Fatalf("suggestion %d %v", c, m)
	}
	if m["same_supplier"] != true || m["price_changed"] != true { // +15% > 10%
		t.Fatalf("flags %v", m)
	}
	want := time.Now().In(time.FixedZone("ICT", 7*3600)).AddDate(0, 0, 180).Format("2006-01-02")
	if m["suggested_expiry"] != want {
		t.Fatalf("suggested_expiry %v want %s", m["suggested_expiry"], want)
	}
	if bc, _ := m["batch_code"].(string); !strings.HasPrefix(bc, "L") {
		t.Fatalf("batch_code %v", m["batch_code"])
	}
	c, m = get(fmt.Sprintf("/inventory/receipt-suggestions?product_id=%d&supplier_id=%d&unit_cost=205000", pid, sup))
	if c != 200 || m["price_changed"] != false {
		t.Fatalf("2.5%% must not flag: %v", m)
	}
}
