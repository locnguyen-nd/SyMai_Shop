package catalog_test

import (
	"context"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// Lọc tồn kho / nhãn chạy ở server để phân trang không lệch trang.
func TestListFilterInStockAndLabel(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a := seedProduct(t, e, "IN1", "Co hang", true, 100, 5, 0)
	seedProduct(t, e, "OUT1", "Het hang", true, 100, 0, 0)
	var lid int64
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO product_labels(code,name,icon_key) VALUES('t_lbl','Nhan thu','gift') RETURNING id`).Scan(&lid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.Pool.Exec(ctx, `INSERT INTO product_label_links(product_id,label_id) VALUES($1,$2)`, a.product, lid); err != nil {
		t.Fatal(err)
	}
	count := func(q string) int {
		code, out := e.do(t, auth.RoleStaff, "GET", "/v1/products?"+q, nil)
		if code != 200 {
			t.Fatalf("%s: %d %v", q, code, out)
		}
		return len(out["items"].([]any))
	}
	if n := count("in_stock=true"); n != 1 {
		t.Fatalf("in_stock=true: %d", n)
	}
	if n := count("in_stock=false"); n != 1 {
		t.Fatalf("in_stock=false: %d", n)
	}
	if n := count("label=t_lbl"); n != 1 {
		t.Fatalf("label: %d", n)
	}
	if n := count("label=khong_co"); n != 0 {
		t.Fatalf("label none: %d", n)
	}
	if code, _ := e.do(t, auth.RoleStaff, "GET", "/v1/products?in_stock=maybe", nil); code < 400 || code >= 500 {
		t.Fatalf("invalid in_stock: %d", code)
	}
}
