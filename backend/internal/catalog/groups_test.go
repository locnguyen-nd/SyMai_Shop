package catalog_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

type grpEnv struct {
	t   *testing.T
	app *testutil.App
	tok map[auth.Role]string
}

func newGrpEnv(t *testing.T) *grpEnv {
	t.Helper()
	e := &grpEnv{t: t, app: testutil.NewApp(t), tok: map[auth.Role]string{}}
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
		e.tok[r] = tok
	}
	return e
}

func (e *grpEnv) call(role auth.Role, method, path, body string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *grpEnv) product(sku string) int64 {
	e.t.Helper()
	var id int64
	if err := e.app.Pool.QueryRow(context.Background(), `INSERT INTO products (sku,name,slug,base_unit_name) VALUES ($1::text,$1::text,$1::text,'Bịch') RETURNING id`, sku).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func TestProductGroups_CRUD_Rules(t *testing.T) {
	e := newGrpEnv(t)
	s, m, l := e.product("BOBBY-S"), e.product("BOBBY-M"), e.product("BOBBY-L")

	if c, _ := e.call(auth.RoleStaff, "POST", "/product-groups", `{"name":"Bỉm Bobby"}`); c != 403 {
		t.Fatalf("staff create %d", c)
	}
	body := fmt.Sprintf(`{"name":"Bỉm Bobby Fresh","variants":[{"product_id":%d,"variant_values":{"size":"S"}},{"product_id":%d,"variant_values":{"size":"M"}}]}`, s, m)
	c, g := e.call(auth.RoleOwner, "POST", "/product-groups", body)
	if c != 201 || g["slug"] != "bim-bobby-fresh" || len(g["variants"].([]any)) != 2 {
		t.Fatalf("create %d %v", c, g)
	}
	id := int64(g["id"].(float64))

	// trùng size trong cùng nhóm
	dup := fmt.Sprintf(`{"name":"Nhóm 2","variants":[{"product_id":%d,"variant_values":{"size":"L"}},{"product_id":%d,"variant_values":{"size":"L"}}]}`, l, s)
	if c, _ := e.call(auth.RoleOwner, "POST", "/product-groups", dup); c != 409 {
		t.Fatalf("dup variant values %d", c)
	}
	// SP đã thuộc nhóm khác
	other := fmt.Sprintf(`{"name":"Nhóm 3","variants":[{"product_id":%d,"variant_values":{"size":"S"}}]}`, s)
	if c, m := e.call(auth.RoleOwner, "POST", "/product-groups", other); c != 409 || m["code"] != "PRODUCT_IN_OTHER_GROUP" {
		t.Fatalf("other group %d %v", c, m)
	}
	// khóa biến thể ngoài attribute_keys
	badKey := fmt.Sprintf(`{"name":"Nhóm 4","variants":[{"product_id":%d,"variant_values":{"mau":"do"}}]}`, l)
	if c, _ := e.call(auth.RoleOwner, "POST", "/product-groups", badKey); c != 422 {
		t.Fatalf("bad key %d", c)
	}
	// thay danh sách: bỏ M, thêm L
	patch := fmt.Sprintf(`{"variants":[{"product_id":%d,"variant_values":{"size":"S"}},{"product_id":%d,"variant_values":{"size":"L"}}]}`, s, l)
	c, g = e.call(auth.RoleOwner, "PATCH", fmt.Sprintf("/product-groups/%d", id), patch)
	if c != 200 || len(g["variants"].([]any)) != 2 {
		t.Fatalf("patch %d %v", c, g)
	}
	var gid *int64
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT group_id FROM products WHERE id=$1`, m).Scan(&gid); err != nil || gid != nil {
		t.Fatalf("removed variant must be detached: %v %v", gid, err)
	}
	if c, _ := e.call(auth.RoleOwner, "PATCH", "/product-groups/99999", `{"name":"x y"}`); c != 404 {
		t.Fatalf("missing %d", c)
	}
	// STAFF được đọc
	if c, lm := e.call(auth.RoleStaff, "GET", "/product-groups", ""); c != 200 || len(lm["items"].([]any)) != 1 {
		t.Fatalf("list %d %v", c, lm)
	}
}
