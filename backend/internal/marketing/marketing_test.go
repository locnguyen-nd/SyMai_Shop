package marketing_test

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
	if role != "" {
		req.Header.Set("Authorization", "Bearer "+e.tok[role])
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *env) owner(method, path, body string) (int, map[string]any) {
	e.t.Helper()
	return e.call(auth.RoleOwner, method, path, body)
}

func (e *env) q1(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) unit(sku string) int64 {
	e.t.Helper()
	pid := e.q1(`INSERT INTO products (sku,name,slug,base_unit_name) VALUES ($1::text,$1::text,$1::text,'Lon') RETURNING id`, sku)
	return e.q1(`INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Lon',1,true,25000) RETURNING id`, pid)
}

func ts(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }

func TestMarketing_RBAC(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/admin/banners", "/admin/promotions", "/admin/flash-sales", "/admin/vouchers", "/admin/posts", "/admin/pages"} {
		if c, _ := e.call(auth.RoleStaff, "GET", p, ""); c != 403 {
			t.Fatalf("%s staff %d", p, c)
		}
		if c, _ := e.call("", "GET", p, ""); c != 401 {
			t.Fatalf("%s anon %d", p, c)
		}
	}
}

func TestBanners_CRUD_SoftDelete_StoreVisibility(t *testing.T) {
	e := newEnv(t)
	c, m := e.owner("POST", "/admin/banners", `{"title":"Hero","image_key":"b/1.webp","placement":"HOME_HERO","link_url":"/khuyen-mai"}`)
	if c != 201 {
		t.Fatalf("create %d %v", c, m)
	}
	id := int64(m["id"].(float64))
	if c, _ := e.owner("POST", "/admin/banners", `{"title":"x","image_key":"b/1.webp","placement":"HOME_HERO","link_url":"javascript:alert(1)"}`); c != 422 {
		t.Fatalf("unsafe link %d", c)
	}
	if c, _ := e.owner("POST", "/admin/banners", `{"title":"x","image_key":"b/1.webp","placement":"NOPE"}`); c != 422 {
		t.Fatalf("bad placement %d", c)
	}
	home := func() int {
		_, hm := e.call("", "GET", "/store/home", "")
		a, _ := hm["hero_banners"].([]any)
		return len(a)
	}
	if home() != 1 {
		t.Fatal("banner must show on storefront")
	}
	if c, _ := e.owner("PUT", fmt.Sprintf("/admin/banners/%d", id), `{"title":"Hero 2","image_key":"b/2.webp","placement":"HOME_HERO"}`); c != 200 {
		t.Fatalf("put %d", c)
	}
	if c, _ := e.owner("DELETE", fmt.Sprintf("/admin/banners/%d", id), ""); c != 204 {
		t.Fatalf("delete %d", c)
	}
	if home() != 0 {
		t.Fatal("deleted banner must be hidden")
	}
	if c, m := e.owner("GET", fmt.Sprintf("/admin/banners/%d", id), ""); c != 200 || m["is_active"] != false {
		t.Fatalf("soft deleted banner must remain readable: %d %v", c, m)
	}
	if c, _ := e.owner("GET", "/admin/banners/99999", ""); c != 404 {
		t.Fatalf("missing %d", c)
	}
}

func TestPromotions_Overlap_InUse_Delete(t *testing.T) {
	e := newEnv(t)
	u := e.unit("P1")
	body := func(name string, from, to time.Duration, price int) string {
		return fmt.Sprintf(`{"name":%q,"type":"ITEM_PRICE","starts_at":%q,"ends_at":%q,"priority":1,"items":[{"unit_id":%d,"sale_price":%d}]}`, name, ts(from), ts(to), u, price)
	}
	c, m := e.owner("POST", "/admin/promotions", body("KM 1", -time.Hour, 48*time.Hour, 20000))
	if c != 201 {
		t.Fatalf("create %d %v", c, m)
	}
	id := int64(m["id"].(float64))
	if c, m := e.owner("POST", "/admin/promotions", body("KM 2", time.Hour, 72*time.Hour, 19000)); c != 409 || m["code"] != "PROMOTION_OVERLAP" {
		t.Fatalf("overlap %d %v", c, m)
	}
	// khác priority thì được
	if c, _ := e.owner("POST", "/admin/promotions", strings.Replace(body("KM 3", time.Hour, 72*time.Hour, 19000), `"priority":1`, `"priority":2`, 1)); c != 201 {
		t.Fatalf("different priority %d", c)
	}
	// storefront thấy KM đang chạy
	if _, pm := e.call("", "GET", "/store/promotions", ""); len(pm) == 0 {
		t.Fatal("storefront promotions empty")
	}
	// chưa có đơn: đổi giá được
	if c, _ := e.owner("PUT", fmt.Sprintf("/admin/promotions/%d", id), body("KM 1", -time.Hour, 48*time.Hour, 21000)); c != 200 {
		t.Fatalf("put free %d", c)
	}
	// có đơn: khóa giá, cho gia hạn
	oid := e.q1(`INSERT INTO orders (code,channel,status,fulfillment,subtotal,total) VALUES ('SMX1','WEB','NEW','PICKUP',1,1) RETURNING id`)
	pid := e.q1(`SELECT product_id FROM product_units WHERE id=$1`, u)
	e.exec(`INSERT INTO order_items (order_id,product_id,unit_id,product_name,unit_name,factor,qty,unit_price,line_total,promotion_id) VALUES ($1,$2,$3,'p','Lon',1,1,21000,21000,$4)`, oid, pid, u, id)
	if c, m := e.owner("PUT", fmt.Sprintf("/admin/promotions/%d", id), body("KM 1", -time.Hour, 48*time.Hour, 15000)); c != 409 || m["code"] != "PROMOTION_IN_USE" {
		t.Fatalf("locked price %d %v", c, m)
	}
	if c, _ := e.owner("PUT", fmt.Sprintf("/admin/promotions/%d", id), body("KM 1", -time.Hour, 96*time.Hour, 21000)); c != 200 {
		t.Fatalf("extend %d", c)
	}
	// xóa: đã có đơn → kết thúc, vẫn còn bản ghi
	if c, _ := e.owner("DELETE", fmt.Sprintf("/admin/promotions/%d", id), ""); c != 204 {
		t.Fatalf("delete used %d", c)
	}
	if e.q1(`SELECT count(*) FROM promotions WHERE id=$1 AND ends_at <= now() + interval '1 second'`, id) != 1 {
		t.Fatal("used promotion must be ended, not deleted")
	}
	// chưa có đơn → xóa hẳn
	_, m2 := e.owner("POST", "/admin/promotions", body("KM 4", 200*time.Hour, 300*time.Hour, 1000))
	id2 := int64(m2["id"].(float64))
	if c, _ := e.owner("DELETE", fmt.Sprintf("/admin/promotions/%d", id2), ""); c != 204 || e.q1(`SELECT count(*) FROM promotions WHERE id=$1`, id2) != 0 {
		t.Fatal("unused promotion must be deleted")
	}
}

func TestFlashSale_FlagWarningAndLimits(t *testing.T) {
	e := newEnv(t)
	u := e.unit("F1")
	pid := e.q1(`SELECT product_id FROM product_units WHERE id=$1`, u)
	e.exec(`INSERT INTO stock_batches (product_id,batch_code,expiry_date,unit_cost,qty_received,qty_on_hand) VALUES ($1,'A',current_date+90,10000,5,5)`, pid)
	body := fmt.Sprintf(`{"name":"Flash trưa","starts_at":%q,"ends_at":%q,"items":[{"unit_id":%d,"sale_price":9000,"qty_limit":10}]}`, ts(time.Hour), ts(3*time.Hour), u)
	if c, _ := e.owner("POST", "/admin/flash-sales", body); c != 404 {
		t.Fatalf("flag off %d", c)
	}
	e.exec(`INSERT INTO settings (key,value) VALUES ('feature_flags','{"flash_sale":true}') ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`)
	c, m := e.owner("POST", "/admin/flash-sales", body)
	if c != 201 || m["type"] != "FLASH_SALE" {
		t.Fatalf("create %d %v", c, m)
	}
	if w, _ := m["warnings"].([]any); len(w) != 1 {
		t.Fatalf("below cost warning expected: %v", m["warnings"])
	}
	id := int64(m["id"].(float64))
	if c, _ := e.owner("POST", "/admin/flash-sales", strings.Replace(body, `"qty_limit":10`, `"qty_limit":0`, 1)); c != 422 {
		t.Fatalf("qty 0 %d", c)
	}
	if c, m := e.owner("GET", "/admin/flash-sales", ""); c != 200 || len(m["items"].([]any)) != 1 {
		t.Fatalf("list %d %v", c, m)
	}
	// đã bắt đầu: không đổi giá, chỉ tăng suất
	e.exec(`UPDATE promotions SET starts_at = now() - interval '1 minute' WHERE id=$1`, id)
	up := fmt.Sprintf(`{"name":"Flash trưa","starts_at":%q,"ends_at":%q,"items":[{"unit_id":%d,"sale_price":8000,"qty_limit":20}]}`, ts(-time.Minute), ts(3*time.Hour), u)
	if c, _ := e.owner("PUT", fmt.Sprintf("/admin/flash-sales/%d", id), up); c != 409 {
		t.Fatalf("price change after start %d", c)
	}
}

func TestVouchers_Rules(t *testing.T) {
	e := newEnv(t)
	body := fmt.Sprintf(`{"code":"moi50","name":"Giảm 50k","kind":"AMOUNT","value":50000,"total_limit":10,"starts_at":%q,"ends_at":%q}`, ts(-time.Hour), ts(48*time.Hour))
	c, m := e.owner("POST", "/admin/vouchers", body)
	if c != 201 || m["code"] != "MOI50" {
		t.Fatalf("create %d %v", c, m)
	}
	id := int64(m["id"].(float64))
	if c, m := e.owner("POST", "/admin/vouchers", body); c != 409 || m["code"] != "CODE_EXISTS" {
		t.Fatalf("dup %d %v", c, m)
	}
	if c, _ := e.owner("POST", "/admin/vouchers", strings.Replace(body, `"AMOUNT"`, `"PERCENT"`, 1)); c != 422 {
		t.Fatalf("percent>100 %d", c)
	}
	// chưa dùng: xóa hẳn
	_, m2 := e.owner("POST", "/admin/vouchers", strings.Replace(body, "moi50", "TMP1", 1))
	id2 := int64(m2["id"].(float64))
	if c, _ := e.owner("DELETE", fmt.Sprintf("/admin/vouchers/%d", id2), ""); c != 204 || e.q1(`SELECT count(*) FROM vouchers WHERE id=$1`, id2) != 0 {
		t.Fatal("unused voucher must be deleted")
	}
	// đã dùng: khóa mã/loại, không giảm limit dưới used_count, DELETE chỉ vô hiệu
	e.exec(`UPDATE vouchers SET used_count=4 WHERE id=$1`, id)
	if c, m := e.owner("PUT", fmt.Sprintf("/admin/vouchers/%d", id), strings.Replace(body, `"total_limit":10`, `"total_limit":3`, 1)); c != 409 || m["code"] != "LIMIT_BELOW_USED" {
		t.Fatalf("limit below used %d %v", c, m)
	}
	if c, m := e.owner("PUT", fmt.Sprintf("/admin/vouchers/%d", id), strings.Replace(body, "moi50", "KHAC", 1)); c != 409 || m["code"] != "VOUCHER_IN_USE" {
		t.Fatalf("code change %d %v", c, m)
	}
	if c, _ := e.owner("PUT", fmt.Sprintf("/admin/vouchers/%d", id), strings.Replace(body, `"total_limit":10`, `"total_limit":20`, 1)); c != 200 {
		t.Fatalf("raise limit %d", c)
	}
	if c, _ := e.owner("DELETE", fmt.Sprintf("/admin/vouchers/%d", id), ""); c != 204 {
		t.Fatalf("disable %d", c)
	}
	if e.q1(`SELECT count(*) FROM vouchers WHERE id=$1 AND NOT is_active`, id) != 1 {
		t.Fatal("used voucher must be disabled, not deleted")
	}
}

func TestPosts_Publish_Schedule_Archive_Pages(t *testing.T) {
	e := newEnv(t)
	c, m := e.owner("POST", "/admin/posts", `{"title":"Cách chọn sữa","body_md":"# Xin chào\n\nNội dung","tags":["sua"],"age_ranges":["0_6M"]}`)
	if c != 201 || m["status"] != "DRAFT" || m["slug"] != "cach-chon-sua" {
		t.Fatalf("create %d %v", c, m)
	}
	id := int64(m["id"].(float64))
	if c, _ := e.call("", "GET", "/store/posts/cach-chon-sua", ""); c != 404 {
		t.Fatalf("draft visible %d", c)
	}
	if c, m := e.owner("POST", fmt.Sprintf("/admin/posts/%d/publish", id), `{}`); c != 200 || m["status"] != "PUBLISHED" {
		t.Fatalf("publish %d %v", c, m)
	}
	if c, _ := e.call("", "GET", "/store/posts/cach-chon-sua", ""); c != 200 {
		t.Fatalf("published not visible %d", c)
	}
	if c, m := e.owner("POST", fmt.Sprintf("/admin/posts/%d/publish", id), fmt.Sprintf(`{"publish_at":%q}`, ts(24*time.Hour))); c != 200 || m["status"] != "SCHEDULED" {
		t.Fatalf("schedule %d %v", c, m)
	}
	if c, _ := e.call("", "GET", "/store/posts/cach-chon-sua", ""); c != 404 {
		t.Fatalf("scheduled visible %d", c)
	}
	e.exec(`UPDATE posts SET published_at = now() - interval '1 minute' WHERE id=$1`, id)
	if c, m := e.owner("PUT", fmt.Sprintf("/admin/posts/%d", id), `{"title":"Cách chọn sữa","body_md":"mới","status":"PUBLISHED"}`); c != 200 || m["status"] != "PUBLISHED" {
		t.Fatalf("put publish %d %v", c, m)
	}
	if c, _ := e.owner("POST", "/admin/posts", `{"title":"Cách chọn sữa","slug":"cach-chon-sua","body_md":"x"}`); c != 409 {
		t.Fatalf("slug dup %d", c)
	}
	if c, _ := e.owner("DELETE", fmt.Sprintf("/admin/posts/%d", id), ""); c != 204 {
		t.Fatalf("archive %d", c)
	}
	if c, _ := e.call("", "GET", "/store/posts/cach-chon-sua", ""); c != 404 {
		t.Fatalf("archived visible %d", c)
	}
	if e.q1(`SELECT count(*) FROM posts WHERE id=$1 AND status='ARCHIVED'`, id) != 1 {
		t.Fatal("must be ARCHIVED, not deleted")
	}
	// trang tĩnh
	if c, _ := e.owner("PUT", "/admin/pages/gioi-thieu", `{"title":"Giới thiệu","body_md":"Sỹ Mai Shop"}`); c != 200 {
		t.Fatalf("page put %d", c)
	}
	if c, m := e.call("", "GET", "/store/pages/gioi-thieu", ""); c != 200 || m["title"] != "Giới thiệu" {
		t.Fatalf("store page %d %v", c, m)
	}
	if c, _ := e.owner("PUT", "/admin/pages/Bad_Slug", `{"title":"x","body_md":"y"}`); c != 404 {
		t.Fatalf("bad slug %d", c)
	}
}

func TestUploadPresignAndPostCategories(t *testing.T) {
	t.Setenv("R2_ENDPOINT", "https://acc.r2.cloudflarestorage.com")
	t.Setenv("R2_BUCKET", "bkt")
	t.Setenv("R2_ACCESS_KEY_ID", "ak")
	t.Setenv("R2_SECRET_ACCESS_KEY", "sk")
	t.Setenv("R2_PUBLIC_BASE_URL", "https://cdn.example.com")
	e := newEnv(t)

	// presign: banner/post, đúng thư mục + content-type
	code, r := e.owner("POST", "/admin/uploads/presign", `{"purpose":"banner","content_type":"image/webp","size":1000}`)
	key, _ := r["key"].(string)
	if code != 200 || !strings.HasPrefix(key, "banners/") || !strings.HasSuffix(key, ".webp") || r["image_key"] != key ||
		!strings.Contains(fmt.Sprint(r["put_url"]), "X-Amz-Signature=") || !strings.HasPrefix(fmt.Sprint(r["public_url"]), "https://cdn.example.com/banners/") {
		t.Fatalf("banner presign %d %v", code, r)
	}
	if code, r = e.owner("POST", "/admin/uploads/presign", `{"purpose":"post","content_type":"image/jpeg"}`); code != 200 || !strings.HasPrefix(fmt.Sprint(r["key"]), "posts/") {
		t.Fatalf("post presign %d %v", code, r)
	}
	for _, body := range []string{
		`{"purpose":"avatar","content_type":"image/webp"}`,
		`{"purpose":"banner","content_type":"image/gif"}`,
		`{"purpose":"banner","content_type":"image/webp","size":99999999}`,
	} {
		if code, _ = e.owner("POST", "/admin/uploads/presign", body); code != 422 && code != 400 {
			t.Fatalf("want validation error for %s got %d", body, code)
		}
	}
	if code, _ = e.call(auth.RoleStaff, "POST", "/admin/uploads/presign", `{"purpose":"banner","content_type":"image/webp"}`); code != 403 {
		t.Fatalf("staff want 403 got %d", code)
	}

	// danh mục bài viết
	code, c := e.owner("POST", "/admin/post-categories", `{"name":"Dinh dưỡng","sort_order":2}`)
	if code != 201 || c["slug"] != "dinh-duong" {
		t.Fatalf("create cat %d %v", code, c)
	}
	cid := int64(c["id"].(float64))
	if code, _ = e.owner("POST", "/admin/post-categories", `{"name":"Khác","slug":"dinh-duong"}`); code != 409 {
		t.Fatalf("dup slug want 409 got %d", code)
	}
	if code, c = e.owner("PUT", fmt.Sprintf("/admin/post-categories/%d", cid), `{"name":"Dinh dưỡng bé","slug":"dinh-duong","sort_order":1}`); code != 200 || c["name"] != "Dinh dưỡng bé" {
		t.Fatalf("put cat %d %v", code, c)
	}

	// bài viết nhận/trả category, lọc theo category_id
	code, p := e.owner("POST", "/admin/posts", fmt.Sprintf(`{"title":"Ăn dặm","body_md":"nội dung","category_id":%d}`, cid))
	if code != 201 || p["category_slug"] != "dinh-duong" || int64(p["category_id"].(float64)) != cid {
		t.Fatalf("post with category %d %v", code, p)
	}
	if code, _ = e.owner("POST", "/admin/posts", `{"title":"Không danh mục","body_md":"x"}`); code != 201 {
		t.Fatalf("post w/o category %d", code)
	}
	code, l := e.owner("GET", fmt.Sprintf("/admin/posts?category_id=%d", cid), "")
	if items, _ := l["items"].([]any); code != 200 || len(items) != 1 {
		t.Fatalf("filter %d %v", code, l)
	}
	code, l = e.owner("GET", "/admin/post-categories", "")
	items, _ := l["items"].([]any)
	if code != 200 || len(items) != 1 || items[0].(map[string]any)["post_count"].(float64) != 1 {
		t.Fatalf("list cats %d %v", code, l)
	}

	// xóa: còn bài → 409; hết bài (xóa cứng bài) → 204
	if code, _ = e.owner("DELETE", fmt.Sprintf("/admin/post-categories/%d", cid), ""); code != 409 {
		t.Fatalf("in-use want 409 got %d", code)
	}
	e.exec(`UPDATE posts SET category_id = NULL`)
	if code, _ = e.owner("DELETE", fmt.Sprintf("/admin/post-categories/%d", cid), ""); code != 204 {
		t.Fatalf("delete want 204 got %d", code)
	}
	if code, _ = e.owner("DELETE", fmt.Sprintf("/admin/post-categories/%d", cid), ""); code != 404 {
		t.Fatalf("delete again want 404 got %d", code)
	}
}
