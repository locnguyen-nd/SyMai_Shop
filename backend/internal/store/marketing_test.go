package store_test

import (
	"fmt"
	"strings"
	"testing"
)

func arr(m map[string]any, k string) []any {
	v, _ := m[k].([]any)
	return v
}

func TestMarketing_HomeAndPromotions(t *testing.T) {
	e := newEnv(t)
	a := e.seed("sua-a", 100)
	b := e.seed("sua-b", 100)
	// banner: 1 hiện, 1 hết hạn, 1 tắt, 1 sai vị trí
	e.exec(`INSERT INTO banners (title, image_key, placement, sort_order) VALUES ('Hero 1','b/1.webp','HOME_HERO',1)`)
	e.exec(`INSERT INTO banners (title, image_key, placement, ends_at, starts_at) VALUES ('Hết hạn','b/2.webp','HOME_HERO', now() - interval '1 day', now() - interval '3 day')`)
	e.exec(`INSERT INTO banners (title, image_key, placement, is_active) VALUES ('Tắt','b/3.webp','HOME_HERO', false)`)
	e.exec(`INSERT INTO banners (title, image_key, placement) VALUES ('Strip','b/4.webp','HOME_STRIP')`)
	// flash sale đang chạy + combo + KM đã hết hạn + KM chỉ POS
	fid := e.one(`INSERT INTO promotions (slug,name,type,starts_at,ends_at,priority) VALUES ('flash-1','Flash trưa','FLASH_SALE', now() - interval '1 hour', now() + interval '2 hour', 5) RETURNING id`)
	e.exec(`INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, sold_qty) VALUES ($1,$2,250000,10,3)`, fid, a.thung)
	cid := e.one(`INSERT INTO promotions (slug,name,type,starts_at,ends_at) VALUES ('combo-1','Combo 2 thùng','BUNDLE', now() - interval '1 hour', now() + interval '1 day') RETURNING id`)
	e.exec(`INSERT INTO promotion_items (promotion_id, unit_id, sale_price) VALUES ($1,$2,500000)`, cid, b.thung)
	e.exec(`INSERT INTO promotions (slug,name,type,starts_at,ends_at) VALUES ('cu','Hết hạn','ITEM_PRICE', now() - interval '3 day', now() - interval '1 day')`)
	e.exec(`INSERT INTO promotions (slug,name,type,starts_at,ends_at,channels) VALUES ('pos-only','Chỉ POS','ITEM_PRICE', now() - interval '1 hour', now() + interval '1 day', '{POS}')`)
	gid := e.one(`INSERT INTO promotions (slug,name,type,starts_at,ends_at) VALUES ('qua-tang','Tặng bỉm','GIFT', now() - interval '1 hour', now() + interval '1 day') RETURNING id`)
	e.exec(`INSERT INTO promotion_items (promotion_id, unit_id, gift_unit_id, gift_qty) VALUES ($1,$2,$3,2)`, gid, a.lon, b.lon)
	// bán chạy
	e.exec(`INSERT INTO product_stats (product_id, qty_30d) VALUES ($1,50), ($2,10)`, b.id, a.id)
	// voucher công khai / riêng tư / hết lượt
	e.exec(`INSERT INTO vouchers (code,name,kind,value,usage_limit,used_count,starts_at,ends_at) VALUES ('MOI50','Giảm 50k','AMOUNT',50000,100,40, now() - interval '1 day', now() + interval '5 day')`)
	e.exec(`INSERT INTO vouchers (code,name,kind,value,is_public,starts_at,ends_at) VALUES ('RIENG','Riêng','AMOUNT',1000,false, now() - interval '1 day', now() + interval '5 day')`)
	e.exec(`INSERT INTO vouchers (code,name,kind,value,usage_limit,used_count,starts_at,ends_at) VALUES ('HET','Hết','AMOUNT',1000,5,5, now() - interval '1 day', now() + interval '5 day')`)
	// bài viết
	e.exec(`INSERT INTO posts (slug,title,body_md,status,published_at) VALUES ('bai-1','Bài 1','x','PUBLISHED', now() - interval '1 day'), ('nhap','Nháp','x','DRAFT',NULL)`)

	code, m, hdr := e.getJSON("/store/home")
	if code != 200 || hdr.Get("Cache-Control") != "public, s-maxage=60, stale-while-revalidate=300" {
		t.Fatalf("home %d %v", code, hdr)
	}
	hero := arr(m, "hero_banners")
	if len(hero) != 1 || hero[0].(map[string]any)["image_url"] != "https://img.test/b/1.webp" || len(arr(m, "strip_banners")) != 1 {
		t.Fatalf("banners %v", m["hero_banners"])
	}
	fl, _ := m["flash_sale"].(map[string]any)
	if fl == nil || fl["slug"] != "flash-1" || len(arr(fl, "items")) != 1 || fl["items"].([]any)[0].(map[string]any)["sale_price"].(float64) != 250000 {
		t.Fatalf("flash %v", m["flash_sale"])
	}
	if c := arr(m, "combos"); len(c) != 1 || c[0].(map[string]any)["slug"] != "sua-b" {
		t.Fatalf("combos %v", m["combos"])
	}
	if bs := arr(m, "best_sellers"); len(bs) != 2 || bs[0].(map[string]any)["slug"] != "sua-b" {
		t.Fatalf("best %v", m["best_sellers"])
	}
	if lp := arr(m, "latest_posts"); len(lp) != 1 || lp[0].(map[string]any)["slug"] != "bai-1" {
		t.Fatalf("posts %v", m["latest_posts"])
	}

	// /store/promotions: chỉ KM đang chạy trên WEB + voucher công khai còn lượt
	code, m, _ = e.getJSON("/store/promotions")
	if code != 200 || len(arr(m, "promotions")) != 3 {
		t.Fatalf("promotions %d %v", code, m)
	}
	vs := arr(m, "vouchers")
	if len(vs) != 1 || vs[0].(map[string]any)["code"] != "MOI50" || vs[0].(map[string]any)["remaining"].(float64) != 60 {
		t.Fatalf("vouchers %v", vs)
	}
	code, m, _ = e.getJSON("/store/promotions?type=GIFT")
	g := arr(m, "promotions")
	if code != 200 || len(g) != 1 || g[0].(map[string]any)["items"].([]any)[0].(map[string]any)["gift"].(map[string]any)["qty"].(float64) != 2 {
		t.Fatalf("gift %v", m)
	}
	if code, _, _ = e.getJSON("/store/promotions?type=XX"); code != 422 {
		t.Fatalf("bad type %d", code)
	}
	if code, m, _ = e.getJSON("/store/promotions/flash-1"); code != 200 || m["name"] != "Flash trưa" || m["server_now"] == nil {
		t.Fatalf("detail %d %v", code, m)
	}
	for _, s := range []string{"cu", "pos-only", "khong-co"} {
		if code, _, _ = e.getJSON("/store/promotions/" + s); code != 404 {
			t.Fatalf("%s -> %d", s, code)
		}
	}
}

func TestMarketing_PostsPagesMarkdown(t *testing.T) {
	e := newEnv(t)
	p := e.seed("sua-c", 10)
	cat := e.one(`INSERT INTO post_categories (name, slug) VALUES ('Dinh dưỡng','dinh-duong') RETURNING id`)
	for i := 1; i <= 5; i++ {
		e.exec(`INSERT INTO posts (slug,title,body_md,status,published_at,category_id,reading_minutes,age_ranges) VALUES ($1,$2,'nội dung','PUBLISHED', now() - ($3 || ' hour')::interval, $4, 3, '{6_12M}')`,
			fmt.Sprintf("bai-%d", i), fmt.Sprintf("Cách pha sữa %d", i), fmt.Sprint(i), cat)
	}
	e.exec(`INSERT INTO posts (slug,title,body_md,status,published_at) VALUES ('tuong-lai','Chưa đăng','x','PUBLISHED', now() + interval '1 day'), ('nhap','Nháp','x','DRAFT',NULL)`)
	body := "## Mở đầu\n\nSữa **tốt** cho *bé* <script>alert(1)</script>\n\n- ý một\n- ý hai\n\n### Chi tiết\n[mua](https://shop.test/x) [bad](javascript:alert(1))\n"
	pid := e.one(`INSERT INTO posts (slug,title,body_md,status,published_at,seo_title) VALUES ('chi-tiet','Chi tiết',$1,'PUBLISHED', now() - interval '10 day','SEO') RETURNING id`, body)
	e.exec(`INSERT INTO post_products (post_id, product_id) VALUES ($1,$2)`, pid, p.id)

	// phân trang cursor: 3 + 3, không trùng, không có nháp/bài hẹn giờ
	code, m, _ := e.getJSON("/store/posts?limit=3")
	items := arr(m, "items")
	if code != 200 || len(items) != 3 || m["next_cursor"] == nil {
		t.Fatalf("page1 %d %v", code, m)
	}
	seen := map[string]bool{}
	for _, it := range items {
		seen[it.(map[string]any)["slug"].(string)] = true
	}
	cur := m["next_cursor"].(string)
	code, m, _ = e.getJSON("/store/posts?limit=3&cursor=" + cur)
	items = arr(m, "items")
	if code != 200 || len(items) != 3 || m["next_cursor"] != nil {
		t.Fatalf("page2 %d %v", code, m)
	}
	for _, it := range items {
		s := it.(map[string]any)["slug"].(string)
		if seen[s] || s == "tuong-lai" || s == "nhap" {
			t.Fatalf("dup/hidden %s", s)
		}
	}
	if code, _, _ = e.getJSON("/store/posts?cursor=abc"); code != 422 {
		t.Fatalf("bad cursor %d", code)
	}
	if code, _, _ = e.getJSON("/store/posts?limit=0"); code != 422 {
		t.Fatalf("bad limit %d", code)
	}
	// lọc category / q (không dấu) / age
	if _, m, _ = e.getJSON("/store/posts?category=dinh-duong&limit=50"); len(arr(m, "items")) != 5 {
		t.Fatalf("category %v", m)
	}
	if _, m, _ = e.getJSON("/store/posts?q=cach+pha+sua+3"); len(arr(m, "items")) != 1 {
		t.Fatalf("q %v", m)
	}
	if _, m, _ = e.getJSON("/store/posts?age=6_12M&limit=50"); len(arr(m, "items")) != 5 {
		t.Fatalf("age %v", m)
	}
	// chi tiết: HTML an toàn + mục lục + sản phẩm gắn
	code, m, _ = e.getJSON("/store/posts/chi-tiet")
	h, _ := m["html"].(string)
	if code != 200 || strings.Contains(h, "<script>") || !strings.Contains(h, "&lt;script&gt;") || !strings.Contains(h, "<strong>tốt</strong>") ||
		!strings.Contains(h, `<a href="https://shop.test/x"`) || strings.Contains(h, `href="javascript`) || !strings.Contains(h, "<li>ý một</li>") {
		t.Fatalf("html %d %q", code, h)
	}
	toc := arr(m, "toc")
	if len(toc) != 2 || toc[0].(map[string]any)["id"] != "mo-dau" || m["seo_title"] != "SEO" || len(arr(m, "products")) != 1 {
		t.Fatalf("toc/products %v", m)
	}
	for _, s := range []string{"tuong-lai", "nhap", "khong-co"} {
		if code, _, _ = e.getJSON("/store/posts/" + s); code != 404 {
			t.Fatalf("%s -> %d", s, code)
		}
	}
	// trang tĩnh
	e.exec(`INSERT INTO pages (slug,title,body_md) VALUES ('gioi-thieu','Giới thiệu','# Sỹ Mai Shop\n\nChuyên sữa & bỉm') ON CONFLICT (slug) DO UPDATE SET body_md = excluded.body_md`)
	code, m, _ = e.getJSON("/store/pages/gioi-thieu")
	if code != 200 || m["title"] != "Giới thiệu" || !strings.Contains(m["html"].(string), "<h1") || !strings.Contains(m["html"].(string), "sữa &amp; bỉm") {
		t.Fatalf("page %d %v", code, m)
	}
	if code, _, _ = e.getJSON("/store/pages/khong-co"); code != 404 {
		t.Fatalf("page 404 %d", code)
	}
}
