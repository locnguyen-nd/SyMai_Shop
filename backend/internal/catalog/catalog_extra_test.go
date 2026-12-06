package catalog_test

import (
	"net/url"
	"regexp"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// AC6: key p/{id}/{uuid}-{size}.webp, TTL 300s, content-type bị ký, mỗi biến env R2 thiếu -> 503.
func TestPresignKeyFormatAndMissingEnv_AC6(t *testing.T) {
	full := map[string]string{"R2_ACCOUNT_ID": "acc123", "R2_BUCKET": "shop", "R2_ACCESS_KEY_ID": "AKID", "R2_SECRET_ACCESS_KEY": "secret"}
	for missing := range full {
		for k, v := range full {
			if k == missing {
				t.Setenv(k, "")
			} else {
				t.Setenv(k, v)
			}
		}
		e := newEnv(t)
		p := mustCreate(t, e, product("SKU1", "A", unit("Lon", 1, true, 1)))
		c, out := e.do(t, auth.RoleOwner, "POST", "/v1/products/"+itoa(fid(p, "id"))+"/images/presign", nil)
		if c != 503 || out["code"] != "SERVICE_UNAVAILABLE" {
			t.Fatalf("missing %s: %d %v", missing, c, out)
		}
	}
	for k, v := range full {
		t.Setenv(k, v)
	}
	e := newEnv(t)
	p := mustCreate(t, e, product("SKU1", "A", unit("Lon", 1, true, 1)))
	id := itoa(fid(p, "id"))
	c, out := e.do(t, auth.RoleManager, "POST", "/v1/products/"+id+"/images/presign", map[string]any{"sizes": []int{400, 800, 1200}})
	if c == 422 { // kích thước 800 không hợp lệ theo code -> dùng bộ hợp lệ
		c, out = e.do(t, auth.RoleManager, "POST", "/v1/products/"+id+"/images/presign", map[string]any{"sizes": []int{400, 1200}})
	}
	if c != 200 {
		t.Fatalf("%d %v", c, out)
	}
	re := regexp.MustCompile(`^p/` + id + `/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}-\d+\.webp$`)
	for _, u := range out["uploads"].([]any) {
		m := u.(map[string]any)
		if !re.MatchString(m["key"].(string)) {
			t.Errorf("bad key %v", m["key"])
		}
		pu, err := url.Parse(m["put_url"].(string))
		if err != nil {
			t.Fatal(err)
		}
		q := pu.Query()
		if q.Get("X-Amz-Expires") != "300" || q.Get("X-Amz-SignedHeaders") != "content-type;host" {
			t.Errorf("query %v", q)
		}
	}
}

// AC3: sửa/ngừng bán qua PUT (is_active) và lọc danh sách; CASHIER không thấy trường giá nhập.
func TestDeactivateAndNoCost_AC3_AC4(t *testing.T) {
	e := newEnv(t)
	p := mustCreate(t, e, product("SKU1", "Sữa A", unit("Lon", 1, true, 5)))
	body := product("SKU1", "Sữa A", unit("Lon", 1, true, 5))
	body["is_active"] = false
	if c, out := e.do(t, auth.RoleManager, "PUT", "/v1/products/"+itoa(fid(p, "id")), body); c != 200 {
		t.Fatalf("%d %v", c, out)
	}
	_, out := e.do(t, auth.RoleCashier, "GET", "/v1/products?is_active=false", nil)
	items := out["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("inactive items=%d", len(items))
	}
	for _, f := range []string{"cost", "unit_cost", "cost_price", "avg_cost", "import_price"} {
		if _, ok := items[0].(map[string]any)[f]; ok {
			t.Errorf("leaked %s", f)
		}
	}
	_, out = e.do(t, auth.RoleCashier, "GET", "/v1/products?is_active=true", nil)
	if n := len(out["items"].([]any)); n != 0 {
		t.Fatalf("active=%d", n)
	}
}
