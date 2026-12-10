package promo_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

// TASK-P-01: admin /admin/gift-promotions, engine qua POST /pos/quote. Cần TEST_DATABASE_URL (chưa chạy được trong môi trường viết).

type env struct {
	t   *testing.T
	app *testutil.App
	tok map[auth.Role]string
	n   int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, app: testutil.NewApp(t), tok: map[auth.Role]string{}}
	for _, r := range []auth.Role{auth.RoleOwner, auth.RoleStaff} {
		var id int64
		if err := e.app.Pool.QueryRow(context.Background(),
			`INSERT INTO users (username, full_name, password_hash, role) VALUES ($1::citext,$1::text,'x',$2::user_role) RETURNING id`,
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

func (e *env) q1(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

type prod struct{ id, lon int64 }

// seed tạo SP 1 đơn vị Lon giá `price`, tồn `qty` (lô còn hạn).
func (e *env) seed(price int64, qty int) prod {
	e.t.Helper()
	e.n++
	var p prod
	sku := fmt.Sprintf("PR%d", e.n)
	p.id = e.q1(`INSERT INTO products (sku,name,slug,base_unit_name) VALUES ($1,$2,$1,'Lon') RETURNING id`, sku, "Hàng "+sku)
	p.lon = e.q1(`INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Lon',1,true,$2) RETURNING id`, p.id, price)
	e.q1(`INSERT INTO product_stock (product_id, qty_on_hand) VALUES ($1,$2) RETURNING product_id`, p.id, qty)
	if qty > 0 {
		e.q1(`INSERT INTO stock_batches (product_id,batch_code,expiry_date,unit_cost,qty_received,qty_on_hand) VALUES ($1,'L1', current_date + 300, 5000, $2, $2) RETURNING id`, p.id, qty)
	}
	return p
}

func window() string {
	now := time.Now()
	return fmt.Sprintf(`"starts_at":%q,"ends_at":%q`, now.Add(-time.Hour).Format(time.RFC3339), now.Add(48*time.Hour).Format(time.RFC3339))
}

func (e *env) create(body string) (int, map[string]any) {
	return e.call(auth.RoleOwner, http.MethodPost, "/admin/gift-promotions", body)
}

func promoBody(name string, conds, gifts string, extra string) string {
	return fmt.Sprintf(`{"name":%q,%s,"buy_conditions":%s,"gifts":%s%s}`, name, window(), conds, gifts, extra)
}

func cond(unit int64, min int) string { return fmt.Sprintf(`{"unit_id":%d,"min_qty":%d}`, unit, min) }
func gift(unit int64, qty int) string { return fmt.Sprintf(`{"unit_id":%d,"qty":%d}`, unit, qty) }

func (e *env) quote(items string) (int, map[string]any) {
	return e.call(auth.RoleStaff, http.MethodPost, "/pos/quote", `{"items":`+items+`}`)
}

func gifts(m map[string]any) map[int64]float64 {
	out := map[int64]float64{}
	for _, g := range m["gifts"].([]any) {
		x := g.(map[string]any)
		out[int64(x["unit_id"].(float64))] += x["qty"].(float64)
	}
	return out
}

func TestAdmin_CRUDAndValidation(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed(100000, 50), e.seed(80000, 20)
	if code, _ := e.call(auth.RoleStaff, http.MethodGet, "/admin/gift-promotions", ""); code != 403 {
		t.Fatalf("STAFF must be forbidden: %d", code)
	}
	code, m := e.create(promoBody("Mua 2 tặng 1", "["+cond(a.lon, 2)+"]", "["+gift(g.lon, 1)+"]", `,"repeatable":true,"max_repeat":3,"gift_quota":10`))
	if code != 201 {
		t.Fatalf("create %d %v", code, m)
	}
	id := int64(m["id"].(float64))
	if m["type"] != nil || m["on_gift_out"] != "SKIP" || m["is_active"] != true || m["gift_given"].(float64) != 0 || m["slug"] == "" {
		t.Fatalf("defaults %v", m)
	}
	// gift 80.000 > 50% của 2×100.000? 80.000 < 100.000 -> không cảnh báo
	if w := m["warnings"].([]any); len(w) != 0 {
		t.Fatalf("warnings %v", w)
	}
	bc := m["buy_conditions"].([]any)[0].(map[string]any)
	gf := m["gifts"].([]any)[0].(map[string]any)
	if bc["product_name"] == "" || bc["unit_name"] != "Lon" || gf["available_qty"].(float64) != 20 {
		t.Fatalf("children %v %v", bc, gf)
	}

	// cảnh báo giá trị quà > 50%
	code, m = e.create(promoBody("Quà đắt", "["+cond(a.lon, 1)+"]", "["+gift(g.lon, 2)+"]", ""))
	if code != 201 || len(m["warnings"].([]any)) != 1 || m["warnings"].([]any)[0] != "GIFT_VALUE_OVER_50PCT" {
		t.Fatalf("over 50%%: %d %v", code, m)
	}

	// 422
	for name, body := range map[string]string{
		"no gifts":     promoBody("x", "["+cond(a.lon, 1)+"]", "[]", ""),
		"no condition": promoBody("x", "[]", "["+gift(g.lon, 1)+"]", ""),
		"bad unit":     promoBody("x", "["+cond(999999, 1)+"]", "["+gift(g.lon, 1)+"]", ""),
		"bad on_out":   promoBody("x", "["+cond(a.lon, 1)+"]", "["+gift(g.lon, 1)+"]", `,"on_gift_out":"NOPE"`),
	} {
		if code, m := e.create(body); code != 422 {
			t.Errorf("%s: %d %v", name, code, m)
		}
	}
	// chỉ ngưỡng tiền là đủ điều kiện
	if code, m := e.create(promoBody("Đơn từ 300k", "[]", "["+gift(g.lon, 1)+"]", `,"min_order_amount":300000`)); code != 201 {
		t.Fatalf("amount-only: %d %v", code, m)
	}
	// SP promo_excluded -> 422 PROMO_EXCLUDED_PRODUCT (cả điều kiện lẫn quà)
	ex := e.seed(50000, 5)
	e.q1(`UPDATE products SET promo_excluded = true WHERE id=$1 RETURNING id`, ex.id)
	for name, body := range map[string]string{
		"excluded condition": promoBody("x", "["+cond(ex.lon, 1)+"]", "["+gift(g.lon, 1)+"]", ""),
		"excluded gift":      promoBody("x", "["+cond(a.lon, 1)+"]", "["+gift(ex.lon, 1)+"]", ""),
	} {
		if code, m := e.create(body); code != 422 || m["code"] != "PROMO_EXCLUDED_PRODUCT" {
			t.Errorf("%s: %d %v", name, code, m)
		}
	}

	// GET / list / filter
	if code, m = e.call(auth.RoleOwner, http.MethodGet, fmt.Sprintf("/admin/gift-promotions/%d", id), ""); code != 200 || m["name"] != "Mua 2 tặng 1" {
		t.Fatalf("get %d %v", code, m)
	}
	code, m = e.call(auth.RoleOwner, http.MethodGet, "/admin/gift-promotions?status=ACTIVE&q=tặng", "")
	if code != 200 || len(m["items"].([]any)) < 1 {
		t.Fatalf("list %d %v", code, m)
	}
	if code, _ = e.call(auth.RoleOwner, http.MethodGet, "/admin/gift-promotions?status=BOGUS", ""); code != 422 {
		t.Fatalf("bad status %d", code)
	}
	// PUT thay toàn bộ
	code, m = e.call(auth.RoleOwner, http.MethodPut, fmt.Sprintf("/admin/gift-promotions/%d", id),
		promoBody("Mua 3 tặng 1", "["+cond(a.lon, 3)+"]", "["+gift(g.lon, 1)+"]", `,"on_gift_out":"BLOCK"`))
	if code != 200 || m["name"] != "Mua 3 tặng 1" || m["on_gift_out"] != "BLOCK" || m["buy_conditions"].([]any)[0].(map[string]any)["min_qty"].(float64) != 3 {
		t.Fatalf("put %d %v", code, m)
	}
	// pause / resume
	if code, m = e.call(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/admin/gift-promotions/%d/pause", id), ""); code != 200 || m["is_active"] != false {
		t.Fatalf("pause %d %v", code, m)
	}
	// các CT khác tạo ở trên cũng đang chạy: tạm dừng hết để chỉ kiểm CT đang test
	e.q1(`UPDATE promotions SET is_active = false WHERE id <> $1 RETURNING id`, id)
	if _, q := e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":3}]`, a.lon)); len(gifts(q)) != 0 {
		t.Fatalf("paused promo must not give gifts: %v", q)
	}
	if code, m = e.call(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/admin/gift-promotions/%d/resume", id), ""); code != 200 || m["is_active"] != true {
		t.Fatalf("resume %d %v", code, m)
	}
	// stats
	if code, m = e.call(auth.RoleOwner, http.MethodGet, fmt.Sprintf("/admin/gift-promotions/%d/stats", id), ""); code != 200 || m["gift_given"].(float64) != 0 || m["cost_vnd"].(float64) != 0 || m["orders_count"].(float64) != 0 {
		t.Fatalf("stats %d %v", code, m)
	}
	// DELETE: đã có dòng quà -> 409 PROMOTION_IN_USE; chưa có -> 204
	oid := e.q1(`INSERT INTO orders (code,channel,status,fulfillment,subtotal,total) VALUES ('SM-T1','POS','COMPLETED','IN_STORE',0,0) RETURNING id`)
	e.q1(`INSERT INTO order_items (order_id,product_id,unit_id,product_name,unit_name,factor,qty,unit_price,line_total,promotion_id,is_gift)
	      VALUES ($1,$2,$3,'g','Lon',1,1,0,0,$4,true) RETURNING id`, oid, g.id, g.lon, id)
	if code, m = e.call(auth.RoleOwner, http.MethodDelete, fmt.Sprintf("/admin/gift-promotions/%d", id), ""); code != 409 || m["code"] != "PROMOTION_IN_USE" {
		t.Fatalf("in use: %d %v", code, m)
	}
	other := int64(m0(e.create(promoBody("Xóa được", "["+cond(a.lon, 1)+"]", "["+gift(g.lon, 1)+"]", ""))))
	if code, _ = e.call(auth.RoleOwner, http.MethodDelete, fmt.Sprintf("/admin/gift-promotions/%d", other), ""); code != 204 {
		t.Fatalf("delete %d", code)
	}
	if code, _ = e.call(auth.RoleOwner, http.MethodGet, fmt.Sprintf("/admin/gift-promotions/%d", other), ""); code != 404 {
		t.Fatalf("deleted still visible: %d", code)
	}
}

func m0(_ int, m map[string]any) float64 { return m["id"].(float64) }

func TestEngine_ANDThresholdMultiplierMax(t *testing.T) {
	e := newEnv(t)
	a, b, g := e.seed(100000, 100), e.seed(50000, 100), e.seed(10000, 100)
	// AND: 2 a + 1 b -> 1 g
	e.create(promoBody("and", "["+cond(a.lon, 2)+","+cond(b.lon, 1)+"]", "["+gift(g.lon, 1)+"]", ""))
	if _, q := e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":2}]`, a.lon)); len(gifts(q)) != 0 || len(q["hints"].([]any)) != 1 {
		t.Fatalf("only a: %v", q)
	}
	_, q := e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":2},{"unit_id":%d,"qty":1}]`, a.lon, b.lon))
	if gifts(q)[g.lon] != 1 || q["subtotal"].(float64) != 250000 {
		t.Fatalf("AND both: %v", q)
	}
	// không repeatable: mua gấp 5 vẫn 1
	_, q = e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":10},{"unit_id":%d,"qty":5}]`, a.lon, b.lon))
	if gifts(q)[g.lon] != 1 {
		t.Fatalf("non-repeatable caps at 1: %v", q)
	}
}

func TestEngine_RepeatableAndThreshold(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed(100000, 100), e.seed(10000, 100)
	// ngưỡng tiền 500k, nhân bội tối đa 3, quà 2 lon
	if code, m := e.create(promoBody("ngưỡng", "[]", "["+gift(g.lon, 2)+"]", `,"min_order_amount":500000,"repeatable":true,"max_repeat":3`)); code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	for qty, want := range map[int]float64{4: 0, 5: 2, 9: 2, 10: 4, 40: 6} {
		_, q := e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":%d}]`, a.lon, qty))
		if got := gifts(q)[g.lon]; got != want {
			t.Errorf("qty %d: gifts %v want %v (%v)", qty, got, want, q["hints"])
		}
	}
	// gợi ý mua thêm khi 4 lon (400k)
	_, q := e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":4}]`, a.lon))
	h := q["hints"].([]any)
	if len(h) != 1 || h[0].(map[string]any)["missing_amount"].(float64) != 100000 {
		t.Fatalf("hint %v", h)
	}
}

func TestEngine_SamePriorityConflictAndStacking(t *testing.T) {
	e := newEnv(t)
	a, b, g1, g2 := e.seed(100000, 100), e.seed(100000, 100), e.seed(10000, 100), e.seed(20000, 100)
	// 2 KM cùng điều kiện unit a: priority cao thắng
	e.create(promoBody("low", "["+cond(a.lon, 1)+"]", "["+gift(g1.lon, 1)+"]", `,"priority":1`))
	e.create(promoBody("high", "["+cond(a.lon, 1)+"]", "["+gift(g2.lon, 1)+"]", `,"priority":5`))
	// KM khác unit điều kiện: cộng dồn
	e.create(promoBody("other", "["+cond(b.lon, 1)+"]", "["+gift(g1.lon, 2)+"]", `,"priority":0`))
	_, q := e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":1},{"unit_id":%d,"qty":1}]`, a.lon, b.lon))
	got := gifts(q)
	if got[g2.lon] != 1 || got[g1.lon] != 2 {
		t.Fatalf("priority/stacking: %v (want g2=1 from high, g1=2 from other, none from low)", got)
	}
}

func TestEngine_OutOfStockSkipBlockAndQuota(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed(100000, 100), e.seed(10000, 1)
	id := int64(m0(e.create(promoBody("skip", "["+cond(a.lon, 1)+"]", "["+gift(g.lon, 2)+"]", ""))))
	_, q := e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon))
	w := q["warnings"].([]any)
	if len(gifts(q)) != 0 || len(w) != 1 || w[0].(map[string]any)["code"] != "GIFT_OUT" {
		t.Fatalf("SKIP stock out: %v", q)
	}
	e.call(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/admin/gift-promotions/%d/pause", id), "")
	e.create(promoBody("block", "["+cond(a.lon, 1)+"]", "["+gift(g.lon, 2)+"]", `,"on_gift_out":"BLOCK"`))
	code, m := e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon))
	if code != 409 || m["code"] != "GIFT_OUT_OF_STOCK" {
		t.Fatalf("BLOCK: %d %v", code, m)
	}
}

func TestEngine_PromoExcludedAndGiftOnly(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed(100000, 100), e.seed(10000, 10)
	e.create(promoBody("km", "["+cond(a.lon, 1)+"]", "["+gift(g.lon, 1)+"]", ""))
	// đánh dấu quà chỉ làm quà: vẫn tặng được nhưng không bán lẻ qua quote POS
	e.q1(`UPDATE products SET is_gift_only = true WHERE id=$1 RETURNING id`, g.id)
	_, q := e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, a.lon))
	if gifts(q)[g.lon] != 1 {
		t.Fatalf("gift-only still given: %v", q)
	}
	if code, _ := e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, g.lon)); code != 422 {
		t.Fatalf("gift-only retail quote must be rejected: %d", code)
	}
	// SP điều kiện bị promo_excluded sau khi tạo KM: không còn tính vào điều kiện
	e.q1(`UPDATE products SET promo_excluded = true WHERE id=$1 RETURNING id`, a.id)
	if _, q = e.quote(fmt.Sprintf(`[{"unit_id":%d,"qty":3}]`, a.lon)); len(gifts(q)) != 0 {
		t.Fatalf("excluded product must not earn gifts: %v", q)
	}
}

func TestCatalog_PatchProductFlags(t *testing.T) {
	e := newEnv(t)
	a, g := e.seed(100000, 10), e.seed(10000, 10)
	if code, m := e.call(auth.RoleOwner, http.MethodPatch, fmt.Sprintf("/products/%d", g.id), `{"is_gift_only":true}`); code != 200 || m["is_gift_only"] != true || m["promo_excluded"] != false {
		t.Fatalf("patch gift-only %d %v", code, m)
	}
	if code, _ := e.call(auth.RoleStaff, http.MethodPatch, fmt.Sprintf("/products/%d", g.id), `{"is_gift_only":false}`); code != 403 {
		t.Fatalf("STAFF patch: %d", code)
	}
	if code, _ := e.call(auth.RoleOwner, http.MethodPatch, fmt.Sprintf("/products/%d", g.id), `{}`); code != 422 {
		t.Fatalf("empty patch: %d", code)
	}
	// POS lookup ẩn hàng chỉ làm quà
	if _, err := e.app.Pool.Exec(context.Background(), `INSERT INTO barcodes (code, unit_id) VALUES ('8935000000011', $1)`, g.lon); err != nil {
		t.Fatal(err)
	}
	if code, _ := e.call(auth.RoleStaff, http.MethodGet, "/pos/lookup?barcode=8935000000011", ""); code != 404 {
		t.Fatalf("gift-only barcode in POS lookup: %d", code)
	}
	// bật promo_excluded khi đang nằm trong KM quà hoạt động -> 409
	e.create(promoBody("km", "["+cond(a.lon, 1)+"]", "["+gift(g.lon, 1)+"]", ""))
	if code, m := e.call(auth.RoleOwner, http.MethodPatch, fmt.Sprintf("/products/%d", a.id), `{"promo_excluded":true}`); code != 409 {
		t.Fatalf("exclude product in active promo: %d %v", code, m)
	}
}
