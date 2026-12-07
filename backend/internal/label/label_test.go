package label_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/symaishop/symaishop/internal/label"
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

func (e *env) call(role auth.Role, method, path, body string) (int, map[string]any, []any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	var a []any
	if json.Unmarshal(rec.Body.Bytes(), &m) != nil {
		_ = json.Unmarshal(rec.Body.Bytes(), &a)
	}
	return rec.Code, m, a
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) n(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func (e *env) product(sku string, brand any, tags string) int64 {
	return e.n(`INSERT INTO products (sku,name,slug,base_unit_name,brand_id,tags) VALUES ($1::text,$1::text,$1::text,'Lon',$2,$3::text[]) RETURNING id`, sku, brand, tags)
}

func fid(m map[string]any, k string) int64 { return int64(m[k].(float64)) }

func TestLabels_CRUD_RBAC_Delete(t *testing.T) {
	e := newEnv(t)
	// seed 3 nhãn hệ thống
	if n := e.n(`SELECT count(*) FROM product_labels WHERE is_system`); n != 3 {
		t.Fatalf("system labels=%d", n)
	}
	c, m, _ := e.call(auth.RoleOwner, "POST", "/admin/labels", `{"code":"sale_hot","name":"Hot","icon_key":"flame","color_key":"rose"}`)
	if c != 201 || m["code"] != "sale_hot" || m["product_count"].(float64) != 0 {
		t.Fatalf("create %d %v", c, m)
	}
	id := fid(m, "id")
	if c, m, _ = e.call(auth.RoleOwner, "POST", "/admin/labels", `{"code":"x1","name":"Xx","icon_key":"khong-co"}`); c != 422 || m["code"] != "ICON_UNKNOWN" {
		t.Fatalf("icon %d %v", c, m)
	}
	if c, m, _ = e.call(auth.RoleOwner, "POST", "/admin/labels", `{"code":"sale_hot","name":"Hot2","icon_key":"flame"}`); c != 409 || m["code"] != "LABEL_CODE_EXISTS" {
		t.Fatalf("dup %d %v", c, m)
	}
	if c, _, _ = e.call(auth.RoleOwner, "POST", "/admin/labels", `{"code":"BAD CODE","name":"Hot2","icon_key":"flame"}`); c != 422 {
		t.Fatalf("bad code %d", c)
	}
	// cuối danh sách
	_, _, list := e.call(auth.RoleStaff, "GET", "/admin/labels", "")
	if len(list) != 4 || list[3].(map[string]any)["code"] != "sale_hot" {
		t.Fatalf("list %v", list)
	}
	// STAFF không ghi
	for _, rq := range [][2]string{{"POST", "/admin/labels"}, {"PATCH", fmt.Sprintf("/admin/labels/%d", id)}, {"DELETE", fmt.Sprintf("/admin/labels/%d", id)}, {"PUT", "/admin/labels/order"}} {
		if c, _, _ = e.call(auth.RoleStaff, rq[0], rq[1], `{}`); c != 403 {
			t.Fatalf("staff %v %d", rq, c)
		}
	}
	if c, m, _ = e.call(auth.RoleOwner, "PATCH", fmt.Sprintf("/admin/labels/%d", id), `{"name":"Bán chạy","is_active":false}`); c != 200 || m["name"] != "Bán chạy" || m["is_active"] != false {
		t.Fatalf("patch %d %v", c, m)
	}
	// nhãn hệ thống: không đổi code, không xóa
	sys := e.n(`SELECT id FROM product_labels WHERE code='gift'`)
	if c, m, _ = e.call(auth.RoleOwner, "PATCH", fmt.Sprintf("/admin/labels/%d", sys), `{"code":"qua"}`); c != 403 || m["code"] != "LABEL_SYSTEM" {
		t.Fatalf("sys patch %d %v", c, m)
	}
	if c, m, _ = e.call(auth.RoleOwner, "DELETE", fmt.Sprintf("/admin/labels/%d", sys), ""); c != 403 || m["code"] != "LABEL_SYSTEM" {
		t.Fatalf("sys delete %d %v", c, m)
	}
	// xóa khi đang dùng: 409 + product_count; force xóa và gỡ liên kết
	for i := 0; i < 23; i++ {
		p := e.product(fmt.Sprintf("D%d", i), nil, "{}")
		e.exec(`INSERT INTO product_label_links (product_id,label_id) VALUES ($1,$2)`, p, id)
	}
	c, m, _ = e.call(auth.RoleOwner, "DELETE", fmt.Sprintf("/admin/labels/%d", id), "")
	if c != 409 || m["code"] != "LABEL_IN_USE" || m["meta"].(map[string]any)["product_count"].(float64) != 23 {
		t.Fatalf("in use %d %v", c, m)
	}
	if c, _, _ = e.call(auth.RoleOwner, "DELETE", fmt.Sprintf("/admin/labels/%d?force=true", id), ""); c != 204 {
		t.Fatalf("force %d", c)
	}
	if n := e.n(`SELECT count(*) FROM product_label_links WHERE label_id=$1`, id); n != 0 {
		t.Fatalf("links left %d", n)
	}
	if n := e.n(`SELECT count(*) FROM audit_logs WHERE entity_type='product_label' AND action IN ('label.create','label.update','label.delete')`); n != 3 {
		t.Fatalf("audit=%d", n)
	}
	// giới hạn 20 nhãn bật
	for i := 0; i < 17; i++ {
		if c, m, _ = e.call(auth.RoleOwner, "POST", "/admin/labels", fmt.Sprintf(`{"code":"lb_%d","name":"Nhãn %d","icon_key":"star"}`, i, i)); c != 201 {
			t.Fatalf("fill %d %d %v", i, c, m)
		}
	}
	if c, m, _ = e.call(auth.RoleOwner, "POST", "/admin/labels", `{"code":"lb_over","name":"Quá","icon_key":"star"}`); c != 422 || m["code"] != "LIMIT_REACHED" {
		t.Fatalf("limit %d %v", c, m)
	}
	if c, m, _ = e.call(auth.RoleStaff, "GET", "/admin/label-icons", ""); c != 200 || len(m["icons"].([]any)) == 0 {
		t.Fatalf("icons %d", c)
	}
}

func TestLabels_AssignAndProductPut(t *testing.T) {
	e := newEnv(t)
	brand := e.n(`INSERT INTO brands (name, slug) VALUES ('Meiji','meiji') RETURNING id`)
	p1, p2 := e.product("P1", brand, "{}"), e.product("P2", brand, "{}")
	_ = e.product("P3", nil, "{}")
	gift, cs := e.n(`SELECT id FROM product_labels WHERE code='gift'`), e.n(`SELECT id FROM product_labels WHERE code='case_saving'`)
	auto := e.n(`SELECT id FROM product_labels WHERE code='far_expiry'`)
	// AC5: gán theo hãng, idempotent
	body := fmt.Sprintf(`{"mode":"ADD","filter":{"brand_id":%d}}`, brand)
	for i, want := range []float64{2, 0} {
		c, m, _ := e.call(auth.RoleStaff, "POST", fmt.Sprintf("/admin/labels/%d/assign", gift), body)
		if c != 200 || m["affected"].(float64) != want {
			t.Fatalf("assign #%d %d %v", i, c, m)
		}
	}
	if c, _, _ := e.call(auth.RoleStaff, "POST", fmt.Sprintf("/admin/labels/%d/assign", auto), body); c != 422 {
		t.Fatalf("assign auto %d", c)
	}
	// AC4: PUT thay toàn bộ MANUAL, giữ AUTO
	e.exec(`INSERT INTO product_label_links (product_id,label_id,source) VALUES ($1,$2,'AUTO')`, p1, auto)
	c, _, out := e.call(auth.RoleStaff, "PUT", fmt.Sprintf("/admin/products/%d/labels", p1), fmt.Sprintf(`{"label_ids":[%d,%d]}`, cs, auto))
	if c != 200 || len(out) != 2 {
		t.Fatalf("put %d %v", c, out)
	}
	if n := e.n(`SELECT count(*) FROM product_label_links WHERE product_id=$1 AND label_id=$2`, p1, gift); n != 0 {
		t.Fatal("gift not replaced")
	}
	if n := e.n(`SELECT count(*) FROM product_label_links WHERE product_id=$1 AND source='AUTO'`, p1); n != 1 {
		t.Fatal("auto link lost")
	}
	if c, _, _ = e.call(auth.RoleStaff, "PUT", fmt.Sprintf("/admin/products/%d/labels", p2), `{"label_ids":[1,2,3,4,5,6,7]}`); c != 422 {
		t.Fatalf(">6 %d", c)
	}
	if c, _, _ = e.call(auth.RoleStaff, "PUT", fmt.Sprintf("/admin/products/%d/labels", p2), `{"label_ids":[999999]}`); c != 422 {
		t.Fatalf("unknown label %d", c)
	}
	if c, _, _ = e.call(auth.RoleStaff, "PUT", "/admin/products/999999/labels", `{"label_ids":[]}`); c != 404 {
		t.Fatalf("404 %d", c)
	}
	// REMOVE theo danh sách
	if c, m, _ := e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/labels/%d/assign", gift), fmt.Sprintf(`{"mode":"REMOVE","product_ids":[%d]}`, p2)); c != 200 || m["affected"].(float64) != 1 {
		t.Fatalf("remove %d %v", c, m)
	}
}

func TestLabels_AutoFarExpiryAndBackfill(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	far, near := e.product("FAR", nil, "{}"), e.product("NEAR", nil, "{}")
	batch := func(pid int64, months int, qty int) {
		e.exec(`INSERT INTO stock_batches (product_id,batch_code,expiry_date,unit_cost,qty_received,qty_on_hand) VALUES ($1,'L'||($2::int)::text, (((now() at time zone 'Asia/Ho_Chi_Minh')::date + make_interval(months => $2::int))::date + 3), 1000,$3,$3)`, pid, months, qty)
	}
	batch(far, 14, 10)
	batch(near, 8, 10)
	batch(near, 20, 10) // lô đầu (FEFO) vẫn là lô 8 tháng → không gắn
	svc := label.NewService(e.app.Pool)
	added, removed, err := svc.RecomputeAuto(ctx)
	if err != nil || added != 1 || removed != 0 {
		t.Fatalf("recompute %d %d %v", added, removed, err)
	}
	if n := e.n(`SELECT count(*) FROM product_label_links WHERE product_id=$1 AND source='AUTO'`, far); n != 1 {
		t.Fatal("far not linked")
	}
	if added, _, _ = svc.RecomputeAuto(ctx); added != 0 {
		t.Fatalf("not idempotent %d", added)
	}
	// bán hết lô xa → gỡ; lô gần hết → near chuyển sang lô 20 tháng → gắn
	e.exec(`UPDATE stock_batches SET qty_on_hand=0 WHERE product_id=$1`, far)
	e.exec(`UPDATE stock_batches SET qty_on_hand=0 WHERE product_id=$1 AND batch_code='L8'`, near)
	added, removed, err = svc.RecomputeAuto(ctx)
	if err != nil || added != 1 || removed != 1 {
		t.Fatalf("recompute2 %d %d %v", added, removed, err)
	}
	// AC8: backfill từ tags, chạy lại không nhân đôi
	tagged := e.product("TAGGED", nil, "{FAR_EXPIRY,GIFT,cat:sua}")
	raw, err := os.ReadFile("../../migrations/0192_product_labels.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	sql = sql[strings.Index(sql, "-- Backfill"):strings.Index(sql, "-- +goose Down")]
	e.exec(sql)
	e.exec(sql)
	if n := e.n(`SELECT count(*) FROM product_label_links WHERE product_id=$1`, tagged); n != 2 {
		t.Fatalf("backfill links=%d", n)
	}
	if n := e.n(`SELECT count(*) FROM product_label_links k JOIN product_labels l ON l.id=k.label_id WHERE k.product_id=$1 AND l.code='far_expiry' AND k.source='AUTO'`, tagged); n != 1 {
		t.Fatal("far_expiry not AUTO")
	}
	var tags []string
	_ = e.app.Pool.QueryRow(ctx, `SELECT tags FROM products WHERE id=$1`, tagged).Scan(&tags)
	if len(tags) != 1 || tags[0] != "cat:sua" {
		t.Fatalf("tags=%v", tags)
	}
}
