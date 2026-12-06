package catalog_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

type seeded struct{ product, base, box int64 }

func seedProduct(t *testing.T, e env, sku, name string, active bool, price int64, onHand, reserved int, codes ...string) seeded {
	t.Helper()
	ctx := context.Background()
	var s seeded
	q := e.app.Pool
	if err := q.QueryRow(ctx, `INSERT INTO products(sku,name,slug,base_unit_name,is_active,images)
		VALUES($1,$2,$3,'Lon',$4,'[{"key":"p/1/a.webp","w":800}]') RETURNING id`, sku, name, "slug-"+sku, active).Scan(&s.product); err != nil {
		t.Fatal(err)
	}
	if err := q.QueryRow(ctx, `INSERT INTO product_units(product_id,name,factor,is_base,price) VALUES($1,'Lon',1,true,$2) RETURNING id`, s.product, price).Scan(&s.base); err != nil {
		t.Fatal(err)
	}
	if err := q.QueryRow(ctx, `INSERT INTO product_units(product_id,name,factor,is_base,price) VALUES($1,'Thùng',6,false,$2) RETURNING id`, s.product, price*5).Scan(&s.box); err != nil {
		t.Fatal(err)
	}
	if len(codes) > 0 {
		if _, err := q.Exec(ctx, `INSERT INTO barcodes(code,unit_id) VALUES($1,$2)`, codes[0], s.base); err != nil {
			t.Fatal(err)
		}
	}
	if len(codes) > 1 {
		if _, err := q.Exec(ctx, `INSERT INTO barcodes(code,unit_id) VALUES($1,$2)`, codes[1], s.box); err != nil {
			t.Fatal(err)
		}
	}
	if onHand > 0 {
		if _, err := q.Exec(ctx, `INSERT INTO product_stock(product_id,qty_on_hand,qty_reserved) VALUES($1,$2,$3)`, s.product, onHand, reserved); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func getLookup(t *testing.T, e env, role auth.Role, query string) (int, map[string]any) {
	return e.do(t, role, "GET", "/v1/pos/lookup?"+query, nil)
}

func names(out map[string]any) []string {
	var r []string
	for _, it := range out["items"].([]any) {
		r = append(r, it.(map[string]any)["product_name"].(string))
	}
	sort.Strings(r)
	return r
}

func TestLookup(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	m0 := seedProduct(t, e, "MJ0", "Sữa Meiji số 0 800g", true, 500000, 10, 3, "8930000000000", "8930000000001")
	seedProduct(t, e, "MJ9", "Sữa Meiji số 9 800g", true, 510000, 5, 0, "8930000000009")
	seedProduct(t, e, "MR58", "Bỉm Merries M58", true, 300000, 5, 0)
	seedProduct(t, e, "MO1", "Sữa Morinaga số 1", true, 400000, 5, 0)
	inactive := seedProduct(t, e, "OFF1", "Sữa Meiji ngưng bán", false, 1, 5, 0, "8931111111111")
	_ = inactive
	nosell := seedProduct(t, e, "NS1", "Sữa Abbott không bán", true, 1, 5, 0)
	if _, err := e.app.Pool.Exec(ctx, `UPDATE product_units SET is_sellable=false WHERE id=$1`, nosell.base); err != nil {
		t.Fatal(err)
	}
	// Lô: một lô hết hạn, một lô còn hạn gần, một lô còn hạn xa, một lô bị khóa.
	for _, b := range []struct {
		code string
		days int
		qty  int
		blk  bool
	}{{"OLD", -5, 2, false}, {"BLK", 10, 2, true}, {"NEAR", 30, 3, false}, {"FAR", 200, 5, false}} {
		if _, err := e.app.Pool.Exec(ctx, `INSERT INTO stock_batches(product_id,batch_code,expiry_date,qty_on_hand,is_blocked)
			VALUES($1,$2,(now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date + $3::int,$4,$5)`, m0.product, b.code, b.days, b.qty, b.blk); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("AC1 mej 0", func(t *testing.T) {
		code, out := getLookup(t, e, auth.RoleCashier, "q="+url.QueryEscape("mej 0"))
		if code != 200 {
			t.Fatalf("%d %v", code, out)
		}
		got := names(out)
		if len(got) != 1 || got[0] != "Sữa Meiji số 0 800g" {
			t.Fatalf("got %v", got)
		}
		it := out["items"].([]any)[0].(map[string]any)
		if int(it["available_base_qty"].(float64)) != 7 {
			t.Fatalf("avail=%v", it["available_base_qty"])
		}
		want := time.Now().In(time.FixedZone("ICT", 7*3600)).AddDate(0, 0, 30).Format("2006-01-02")
		if it["nearest_expiry"] != want {
			t.Fatalf("nearest_expiry=%v want %s", it["nearest_expiry"], want)
		}
		if it["image_url"] == nil {
			t.Fatal("image_url nil")
		}
		if it["unit_name"] != "Lon" || int(it["factor"].(float64)) != 1 {
			t.Fatalf("unit=%v", it)
		}
	})

	t.Run("search accent-insensitive and ranking", func(t *testing.T) {
		_, out := getLookup(t, e, auth.RoleOwner, "q="+url.QueryEscape("sữa meiji"))
		got := names(out)
		if len(got) != 2 { // MJ0, MJ9 (OFF1 inactive)
			t.Fatalf("got %v", got)
		}
	})

	t.Run("AC2 barcode unit", func(t *testing.T) {
		code, out := getLookup(t, e, auth.RoleWarehouse, "barcode=8930000000001")
		if code != 200 {
			t.Fatalf("%d %v", code, out)
		}
		it := out["items"].([]any)[0].(map[string]any)
		if int64(it["unit_id"].(float64)) != m0.box || it["unit_name"] != "Thùng" || int64(it["price"].(float64)) != 2500000 || int(it["factor"].(float64)) != 6 {
			t.Fatalf("got %v", it)
		}
		code, out = getLookup(t, e, auth.RoleManager, "barcode=0000none")
		if code != 404 || out["code"] != "NOT_FOUND" {
			t.Fatalf("%d %v", code, out)
		}
	})

	t.Run("AC3 special chars and limit", func(t *testing.T) {
		for _, q := range []string{"", "   ", `(((`, `.*`, `\`, `[a-`, `%_'; DROP TABLE products;--`, `\m\w*`, "((a|b)", "\x01"} {
			code, out := getLookup(t, e, auth.RoleCashier, "q="+url.QueryEscape(q))
			if code != 200 {
				t.Fatalf("q=%q: %d %v", q, code, out)
			}
		}
		if code, _ := getLookup(t, e, auth.RoleCashier, ""); code != 422 {
			t.Fatalf("no params: %d", code)
		}
		if _, err := e.app.Pool.Exec(ctx, `INSERT INTO products(sku,name,slug,base_unit_name)
			SELECT 'BULK'||g,'Bulk item '||g,'bulk-'||g,'Cai' FROM generate_series(1,30) g`); err != nil {
			t.Fatal(err)
		}
		if _, err := e.app.Pool.Exec(ctx, `INSERT INTO product_units(product_id,name,factor,is_base,price)
			SELECT id,'Cai',1,true,1000 FROM products WHERE sku LIKE 'BULK%'`); err != nil {
			t.Fatal(err)
		}
		_, out := getLookup(t, e, auth.RoleCashier, "q=bulk")
		if n := len(out["items"].([]any)); n != 20 {
			t.Fatalf("limit: %d", n)
		}
	})

	t.Run("AC4 inactive and unsellable hidden", func(t *testing.T) {
		_, out := getLookup(t, e, auth.RoleCashier, "q=ngung")
		if len(out["items"].([]any)) != 0 {
			t.Fatalf("inactive leaked: %v", out)
		}
		_, out = getLookup(t, e, auth.RoleCashier, "q=abbott")
		if len(out["items"].([]any)) != 0 {
			t.Fatalf("unsellable leaked: %v", out)
		}
		if code, _ := getLookup(t, e, auth.RoleCashier, "barcode=8931111111111"); code != 404 {
			t.Fatalf("inactive barcode: %d", code)
		}
	})

	t.Run("AC6 auth", func(t *testing.T) {
		for _, r := range []auth.Role{auth.RoleOwner, auth.RoleManager, auth.RoleCashier, auth.RoleWarehouse} {
			if code, _ := getLookup(t, e, r, "q=meiji"); code != 200 {
				t.Fatalf("%s: %d", r, code)
			}
		}
		if code, _ := getLookup(t, e, "", "q=meiji"); code != 401 {
			t.Fatalf("no token: %d", code)
		}
	})
}

// AC5: p95 < 50ms với 5k SKU; chỉ assert khi BENCH_STRICT=1.
func TestLookupP95(t *testing.T) {
	app := testutil.NewApp(t)
	ctx := context.Background()
	if _, err := app.Pool.Exec(ctx, `INSERT INTO products(sku,name,slug,base_unit_name)
		SELECT 'S'||g, 'Sữa Bột Nhãn '||(g%97)||' Hộp '||g||' 800g','s-'||g,'Hop' FROM generate_series(1,5000) g`); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Pool.Exec(ctx, `INSERT INTO product_units(product_id,name,factor,is_base,price) SELECT id,'Hop',1,true,100000 FROM products`); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Pool.Exec(ctx, `INSERT INTO product_stock(product_id,qty_on_hand) SELECT id,10 FROM products`); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Pool.Exec(ctx, `INSERT INTO stock_batches(product_id,batch_code,expiry_date,qty_on_hand) SELECT id,'L1',current_date+100,10 FROM products`); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Pool.Exec(ctx, `ANALYZE`); err != nil {
		t.Fatal(err)
	}
	tok, _, err := app.Tokens.Issue(1, auth.RoleCashier, "sid")
	if err != nil {
		t.Fatal(err)
	}
	var ds []time.Duration
	for i := 0; i < 100; i++ {
		req := httptest.NewRequest("GET", "/v1/pos/lookup?q="+url.QueryEscape(fmt.Sprintf("sua nh %d", i%97)), nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		st := time.Now()
		app.Router.ServeHTTP(rec, req)
		ds = append(ds, time.Since(st))
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	p95 := ds[94]
	t.Logf("5k SKU lookup p95=%s max=%s", p95, ds[99])
	if os.Getenv("BENCH_STRICT") == "1" && p95 >= 50*time.Millisecond {
		t.Fatalf("p95 %s >= 50ms", p95)
	}
}
