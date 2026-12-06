package catalog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

type env struct {
	app *testutil.App
}

func (e env) do(t *testing.T, role auth.Role, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	if role != "" {
		tok, _, err := e.app.Tokens.Issue(1, role, "sid")
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func newEnv(t *testing.T) env { return env{app: testutil.NewApp(t)} }

func unit(name string, factor int, base bool, price int64, codes ...string) map[string]any {
	return map[string]any{"name": name, "factor": factor, "is_base": base, "price": price, "barcodes": codes}
}

func product(sku, name string, units ...map[string]any) map[string]any {
	return map[string]any{"sku": sku, "name": name, "base_unit_name": "Lon", "units": units}
}

func mustCreate(t *testing.T, e env, body map[string]any) map[string]any {
	t.Helper()
	code, out := e.do(t, auth.RoleManager, "POST", "/v1/products", body)
	if code != 201 {
		t.Fatalf("create: %d %v", code, out)
	}
	return out
}

func fid(m map[string]any, k string) int64 { return int64(m[k].(float64)) }

func TestCreateProduct_AC1(t *testing.T) {
	e := newEnv(t)
	out := mustCreate(t, e, product("SKU1", "Sữa Mẹ Đẹp 900g",
		unit("Lon", 1, true, 500000, "8934001"),
		unit("Thùng", 6, false, 2900000, "8934006", "8934007")))
	units := out["units"].([]any)
	if len(units) != 2 || out["slug"] != "sua-me-dep-900g" {
		t.Fatalf("unexpected: %v", out)
	}
	if _, ok := out["unit_cost"]; ok {
		t.Fatal("must not expose cost")
	}
	if n := len(units[1].(map[string]any)["barcodes"].([]any)); n != 2 {
		t.Fatalf("barcodes=%d", n)
	}

	cases := map[string]map[string]any{
		"no base":   product("S2", "A", unit("Lon", 1, false, 1)),
		"two base":  product("S3", "A", unit("Lon", 1, true, 1), unit("Hộp", 1, true, 1)),
		"base f2":   product("S4", "A", unit("Lon", 2, true, 1)),
		"no units":  product("S5", "A"),
		"neg price": product("S6", "A", unit("Lon", 1, true, -1)),
		"dup code":  product("S7", "A", unit("Lon", 1, true, 1, "X1"), unit("Hộp", 3, false, 1, "X1")),
	}
	for name, body := range cases {
		code, res := e.do(t, auth.RoleOwner, "POST", "/v1/products", body)
		if code != 422 || res["code"] != "VALIDATION_ERROR" {
			t.Errorf("%s: %d %v", name, code, res)
		}
	}
	var n int
	_ = e.app.Pool.QueryRow(context.Background(), "SELECT count(*) FROM products").Scan(&n)
	if n != 1 {
		t.Fatalf("invalid products leaked: %d", n)
	}
}

func TestConflicts_AC2(t *testing.T) {
	e := newEnv(t)
	mustCreate(t, e, product("SKU1", "A", unit("Lon", 1, true, 1, "111"), unit("Thùng", 6, false, 6, "666")))

	code, out := e.do(t, auth.RoleOwner, "POST", "/v1/products", product("SKU1", "B", unit("Lon", 1, true, 1)))
	if code != 409 || out["code"] != "CONFLICT" {
		t.Fatalf("sku: %d %v", code, out)
	}
	code, out = e.do(t, auth.RoleOwner, "POST", "/v1/products", product("SKU2", "B", unit("Lon", 1, true, 1, "ok1"), unit("Hộp", 2, false, 2, "666")))
	if code != 409 {
		t.Fatalf("barcode: %d %v", code, out)
	}
	meta := out["meta"].(map[string]any)
	if bc := meta["barcodes"].([]any); len(bc) != 1 || bc[0] != "666" {
		t.Fatalf("meta=%v", meta)
	}
	// TX rollback: SKU2 không được tạo, "ok1" không tồn tại.
	var n int
	_ = e.app.Pool.QueryRow(context.Background(), "SELECT count(*) FROM products WHERE sku='SKU2'").Scan(&n)
	if n != 0 {
		t.Fatal("partial product persisted")
	}

	// Sửa: dùng mã vạch của SP khác -> 409; dùng lại mã của chính mình -> OK.
	p2 := mustCreate(t, e, product("SKU3", "C", unit("Lon", 1, true, 1, "333")))
	id := fid(p2, "id")
	path := "/v1/products/" + itoa(id)
	code, _ = e.do(t, auth.RoleOwner, "PUT", path, product("SKU3", "C", unit("Lon", 1, true, 1, "333", "111")))
	if code != 409 {
		t.Fatalf("put barcode conflict: %d", code)
	}
	code, out = e.do(t, auth.RoleOwner, "PUT", path, product("SKU3", "C", unit("Lon", 1, true, 1, "333", "334")))
	if code != 200 {
		t.Fatalf("put own barcode: %d %v", code, out)
	}
	code, _ = e.do(t, auth.RoleOwner, "PUT", path, product("SKU1", "C", unit("Lon", 1, true, 1, "333")))
	if code != 409 {
		t.Fatalf("put sku conflict: %d", code)
	}
}

func itoa(i int64) string { b, _ := json.Marshal(i); return string(b) }

func TestUpdateSyncUnits_AC3(t *testing.T) {
	e := newEnv(t)
	p := mustCreate(t, e, product("SKU1", "A", unit("Lon", 1, true, 1, "111"), unit("Thùng", 6, false, 6, "666"), unit("Lốc", 3, false, 3)))
	id := fid(p, "id")
	path := "/v1/products/" + itoa(id)
	us := p["units"].([]any)
	lon := fid(us[0].(map[string]any), "id")
	thung := fid(us[1].(map[string]any), "id")

	// Bỏ Lốc (chưa dùng) -> xóa; sửa giá Thùng; thêm Combo; đổi mã vạch.
	body := product("SKU1", "A",
		map[string]any{"id": lon, "name": "Lon", "factor": 1, "is_base": true, "price": 2, "barcodes": []string{"111"}},
		map[string]any{"id": thung, "name": "Thùng", "factor": 6, "price": 7, "barcodes": []string{"667"}},
		unit("Combo 2", 2, false, 4))
	code, out := e.do(t, auth.RoleManager, "PUT", path, body)
	if code != 200 {
		t.Fatalf("put: %d %v", code, out)
	}
	got := out["units"].([]any)
	if len(got) != 3 || got[1].(map[string]any)["price"].(float64) != 7 {
		t.Fatalf("units=%v", got)
	}
	if bc := got[1].(map[string]any)["barcodes"].([]any); len(bc) != 1 || bc[0] != "667" {
		t.Fatalf("barcodes=%v", bc)
	}
	var n int
	_ = e.app.Pool.QueryRow(context.Background(), "SELECT count(*) FROM barcodes WHERE code='666'").Scan(&n)
	if n != 0 {
		t.Fatal("old barcode not removed")
	}

	// Đổi đơn vị base sang Combo là không hợp lệ (factor 2) -> 422; hoán đổi tên hợp lệ.
	body = product("SKU1", "A",
		map[string]any{"id": lon, "name": "Thùng", "factor": 1, "is_base": true, "price": 2},
		map[string]any{"id": thung, "name": "Lon", "factor": 6, "price": 7})
	code, out = e.do(t, auth.RoleManager, "PUT", path, body)
	if code != 200 {
		t.Fatalf("swap names: %d %v", code, out)
	}

	// Đơn vị đã được tham chiếu bởi order_items -> không xóa được (409).
	ctx := context.Background()
	var uid, orderID int64
	_ = e.app.Pool.QueryRow(ctx, "SELECT id FROM product_units WHERE product_id=$1 AND NOT is_base", id).Scan(&uid)
	insertOrderItem(t, e, id, uid, &orderID)
	code, out = e.do(t, auth.RoleManager, "PUT", path,
		product("SKU1", "A", map[string]any{"id": lon, "name": "Thùng", "factor": 1, "is_base": true, "price": 2}))
	if code != 409 {
		t.Fatalf("delete used unit: %d %v", code, out)
	}
	// Unit vẫn còn nguyên (rollback).
	code, out = e.do(t, auth.RoleManager, "GET", path, nil)
	if code != 200 || len(out["units"].([]any)) != 2 {
		t.Fatalf("rollback failed: %v", out)
	}

	code, _ = e.do(t, auth.RoleManager, "PUT", "/v1/products/999999", product("X", "A", unit("Lon", 1, true, 1)))
	if code != 404 {
		t.Fatalf("missing product: %d", code)
	}
}

func insertOrderItem(t *testing.T, e env, pid, uid int64, orderID *int64) {
	t.Helper()
	ctx := context.Background()
	// Chèn tối thiểu: tìm cột NOT NULL không default của orders động để không phụ thuộc schema chi tiết.
	rows, err := e.app.Pool.Query(ctx, `SELECT column_name, data_type, udt_name FROM information_schema.columns
		WHERE table_name='orders' AND is_nullable='NO' AND column_default IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	var cols, vals []string
	for rows.Next() {
		var c, dt, udt string
		_ = rows.Scan(&c, &dt, &udt)
		cols = append(cols, c)
		switch {
		case dt == "USER-DEFINED":
			var lbl string
			_ = e.app.Pool.QueryRow(ctx, "SELECT enumlabel FROM pg_enum e JOIN pg_type t ON t.oid=e.enumtypid WHERE t.typname=$1 ORDER BY enumsortorder LIMIT 1", udt).Scan(&lbl)
			vals = append(vals, "'"+lbl+"'")
		case dt == "text" || dt == "character varying":
			vals = append(vals, "'T"+c+"'")
		case strings.Contains(dt, "int") || dt == "numeric":
			vals = append(vals, "0")
		case dt == "boolean":
			vals = append(vals, "false")
		case strings.HasPrefix(dt, "timestamp"):
			vals = append(vals, "now()")
		default:
			t.Fatalf("unhandled orders column %s %s", c, dt)
		}
	}
	rows.Close()
	q := "INSERT INTO orders (" + strings.Join(cols, ",") + ") VALUES (" + strings.Join(vals, ",") + ") RETURNING id"
	if err := e.app.Pool.QueryRow(ctx, q).Scan(orderID); err != nil {
		t.Fatalf("insert order: %v (%s)", err, q)
	}
	_, err = e.app.Pool.Exec(ctx, `INSERT INTO order_items (order_id, product_id, unit_id, product_name, unit_name, factor, qty, unit_price, line_total)
		VALUES ($1,$2,$3,'n','u',6,1,1,1)`, *orderID, pid, uid)
	if err != nil {
		t.Fatal(err)
	}
}

func TestListSearchPaging_AC4(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	var brandID int64
	_ = e.app.Pool.QueryRow(ctx, "INSERT INTO brands(name,slug) VALUES('Meji','meji') RETURNING id").Scan(&brandID)
	for i := 0; i < 5; i++ {
		body := product("SP"+itoa(int64(i)), "Sữa Meji Số "+itoa(int64(i)), unit("Lon", 1, true, 100, "BC"+itoa(int64(i))))
		if i < 3 {
			body["brand_id"] = brandID
		}
		mustCreate(t, e, body)
	}
	mustCreate(t, e, product("ZZ", "Bỉm Bobby", unit("Gói", 1, true, 100)))

	_, out := e.do(t, auth.RoleCashier, "GET", "/v1/products?q=sua+meji", nil)
	if n := len(out["items"].([]any)); n != 5 {
		t.Fatalf("q unaccent: %d", n)
	}
	_, out = e.do(t, auth.RoleCashier, "GET", "/v1/products?q=BC3", nil)
	if n := len(out["items"].([]any)); n != 1 {
		t.Fatalf("q barcode: %d", n)
	}
	_, out = e.do(t, auth.RoleWarehouse, "GET", "/v1/products?brand_id="+itoa(brandID), nil)
	if n := len(out["items"].([]any)); n != 3 {
		t.Fatalf("brand filter: %d", n)
	}
	_, out = e.do(t, auth.RoleCashier, "GET", "/v1/products?is_active=false", nil)
	if n := len(out["items"].([]any)); n != 0 {
		t.Fatalf("inactive: %d", n)
	}

	seen := map[float64]bool{}
	path := "/v1/products?limit=4"
	pages := 0
	for {
		code, out := e.do(t, auth.RoleCashier, "GET", path, nil)
		if code != 200 {
			t.Fatalf("page: %d %v", code, out)
		}
		for _, it := range out["items"].([]any) {
			id := it.(map[string]any)["id"].(float64)
			if seen[id] {
				t.Fatalf("duplicate id %v", id)
			}
			seen[id] = true
			if _, ok := it.(map[string]any)["cost"]; ok {
				t.Fatal("cost leaked")
			}
		}
		pages++
		nc, _ := out["next_cursor"].(string)
		if nc == "" {
			break
		}
		path = "/v1/products?limit=4&cursor=" + nc
	}
	if len(seen) != 6 || pages != 2 {
		t.Fatalf("seen=%d pages=%d", len(seen), pages)
	}
	if code, _ := e.do(t, auth.RoleCashier, "GET", "/v1/products?limit=0", nil); code != 422 {
		t.Fatalf("bad limit: %d", code)
	}
	if code, _ := e.do(t, auth.RoleCashier, "GET", "/v1/products?cursor=!!", nil); code != 422 {
		t.Fatalf("bad cursor: %d", code)
	}
}

func TestAuthz_AC5(t *testing.T) {
	e := newEnv(t)
	p := mustCreate(t, e, product("SKU1", "A", unit("Lon", 1, true, 1)))
	path := "/v1/products/" + itoa(fid(p, "id"))
	body := product("SKU9", "B", unit("Lon", 1, true, 1))

	for _, r := range []auth.Role{auth.RoleCashier, auth.RoleWarehouse} {
		if c, _ := e.do(t, r, "POST", "/v1/products", body); c != 403 {
			t.Errorf("%s POST: %d", r, c)
		}
		if c, _ := e.do(t, r, "PUT", path, body); c != 403 {
			t.Errorf("%s PUT: %d", r, c)
		}
		if c, _ := e.do(t, r, "POST", path+"/images/presign", nil); c != 403 {
			t.Errorf("%s presign: %d", r, c)
		}
		if c, _ := e.do(t, r, "POST", "/v1/brands", map[string]any{"name": "X"}); c != 403 {
			t.Errorf("%s brand: %d", r, c)
		}
		for _, p := range []string{path, "/v1/products", "/v1/brands", "/v1/categories"} {
			if c, _ := e.do(t, r, "GET", p, nil); c != 200 {
				t.Errorf("%s GET %s: %d", r, p, c)
			}
		}
	}
	for _, c := range []struct{ m, p string }{{"GET", "/v1/products"}, {"POST", "/v1/products"}, {"GET", path}, {"PUT", path}, {"GET", "/v1/brands"}} {
		if code, _ := e.do(t, "", c.m, c.p, body); code != 401 {
			t.Errorf("anon %s %s: %d", c.m, c.p, code)
		}
	}
}

func TestSlug_AC7(t *testing.T) {
	e := newEnv(t)
	var slugs []string
	for i := 0; i < 3; i++ {
		out := mustCreate(t, e, product("S"+itoa(int64(i)), "Bỉm Đặc Biệt", unit("Gói", 1, true, 1)))
		slugs = append(slugs, out["slug"].(string))
	}
	want := []string{"bim-dac-biet", "bim-dac-biet-2", "bim-dac-biet-3"}
	for i := range want {
		if slugs[i] != want[i] {
			t.Fatalf("slugs=%v", slugs)
		}
	}
}

func TestBrandsCategories(t *testing.T) {
	e := newEnv(t)
	c, out := e.do(t, auth.RoleOwner, "POST", "/v1/brands", map[string]any{"name": "Nuti Food"})
	if c != 201 || out["slug"] != "nuti-food" {
		t.Fatalf("%d %v", c, out)
	}
	if c, _ = e.do(t, auth.RoleOwner, "POST", "/v1/brands", map[string]any{"name": "Nuti Food"}); c != 409 {
		t.Fatalf("dup brand: %d", c)
	}
	if c, _ = e.do(t, auth.RoleOwner, "POST", "/v1/brands", map[string]any{"name": " "}); c != 422 {
		t.Fatalf("empty: %d", c)
	}
	c, out = e.do(t, auth.RoleOwner, "POST", "/v1/categories", map[string]any{"name": "Sữa bột"})
	if c != 201 {
		t.Fatalf("%d %v", c, out)
	}
	pid := out["id"]
	c, out = e.do(t, auth.RoleOwner, "POST", "/v1/categories", map[string]any{"name": "Sữa bột", "parent_id": pid})
	if c != 201 || out["slug"] != "sua-bot-2" {
		t.Fatalf("%d %v", c, out)
	}
	if c, _ = e.do(t, auth.RoleOwner, "POST", "/v1/categories", map[string]any{"name": "x", "parent_id": 9999}); c != 422 {
		t.Fatalf("bad parent: %d", c)
	}
	c, out = e.do(t, auth.RoleCashier, "GET", "/v1/categories", nil)
	if c != 200 || len(out["items"].([]any)) != 2 {
		t.Fatalf("%d %v", c, out)
	}
	if c, _ = e.do(t, auth.RoleOwner, "POST", "/v1/products", map[string]any{
		"sku": "A", "name": "A", "base_unit_name": "Lon", "brand_id": 12345,
		"units": []any{unit("Lon", 1, true, 1)}}); c != 422 {
		t.Fatalf("bad brand_id: %d", c)
	}
}

func TestPresignEndpoint_AC6(t *testing.T) {
	e := newEnv(t) // R2 chưa cấu hình
	p := mustCreate(t, e, product("SKU1", "A", unit("Lon", 1, true, 1)))
	path := "/v1/products/" + itoa(fid(p, "id")) + "/images/presign"
	c, out := e.do(t, auth.RoleManager, "POST", path, map[string]any{"content_type": "image/webp"})
	if c != 503 {
		t.Fatalf("unconfigured: %d %v", c, out)
	}

	t.Setenv("R2_ACCOUNT_ID", "acc123")
	t.Setenv("R2_BUCKET", "shop")
	t.Setenv("R2_ACCESS_KEY_ID", "AKID")
	t.Setenv("R2_SECRET_ACCESS_KEY", "secret")
	e = newEnv(t)
	p = mustCreate(t, e, product("SKU1", "A", unit("Lon", 1, true, 1)))
	id := itoa(fid(p, "id"))
	path = "/v1/products/" + id + "/images/presign"
	c, out = e.do(t, auth.RoleManager, "POST", path, map[string]any{"content_type": "image/webp", "sizes": []int{400, 1200}})
	if c != 200 {
		t.Fatalf("%d %v", c, out)
	}
	ups := out["uploads"].([]any)
	if len(ups) != 2 {
		t.Fatalf("uploads=%v", ups)
	}
	u0 := ups[0].(map[string]any)
	if !strings.HasPrefix(u0["key"].(string), "p/"+id+"/") || !strings.HasSuffix(u0["key"].(string), "-400.webp") {
		t.Fatalf("key=%v", u0["key"])
	}
	if !strings.Contains(u0["put_url"].(string), "X-Amz-Expires=300") {
		t.Fatalf("url=%v", u0["put_url"])
	}
	if c, _ = e.do(t, auth.RoleManager, "POST", path, map[string]any{"content_type": "image/png"}); c != 422 {
		t.Fatalf("png: %d", c)
	}
	if c, _ = e.do(t, auth.RoleManager, "POST", path, map[string]any{"sizes": []int{800}}); c != 422 {
		t.Fatalf("size: %d", c)
	}
	if c, _ = e.do(t, auth.RoleManager, "POST", "/v1/products/99999/images/presign", nil); c != 404 {
		t.Fatalf("404: %d", c)
	}
	if c, _ = e.do(t, auth.RoleManager, "POST", path, nil); c != 200 {
		t.Fatalf("defaults: %d", c)
	}
	_ = http.StatusOK
}
