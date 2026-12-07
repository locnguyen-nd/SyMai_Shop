package customer_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

type seedProd struct{ id, unit int64 }

func (e *env) prod(sku, name string) seedProd {
	e.t.Helper()
	var p seedProd
	ctx := context.Background()
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO products(sku,name,slug,base_unit_name) VALUES($1,$2,$1,'Lon') RETURNING id`, sku, name).Scan(&p.id); err != nil {
		e.t.Fatal(err)
	}
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO product_units(product_id,name,factor,is_base,price) VALUES($1,'Lon',1,true,1000) RETURNING id`, p.id).Scan(&p.unit); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *env) order(cust int64, code, status string, items map[seedProd]int) int64 {
	e.t.Helper()
	ctx := context.Background()
	var total int64
	for _, q := range items {
		total += int64(q) * 1000
	}
	var id int64
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO orders(code,channel,status,fulfillment,customer_id,subtotal,total,completed_at)
		VALUES($1,'POS',$2::order_status,'IN_STORE',$3,$4,$4, CASE WHEN $2='COMPLETED' THEN now() END) RETURNING id`, code, status, cust, total).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	for p, q := range items {
		if _, err := e.app.Pool.Exec(ctx, `INSERT INTO order_items(order_id,product_id,unit_id,product_name,unit_name,factor,qty,unit_price,line_total)
			VALUES($1,$2,$3,'n','Lon',1,$4,1000,$4*1000)`, id, p.id, p.unit, q); err != nil {
			e.t.Fatal(err)
		}
	}
	return id
}

func TestB24CustomerLookupHistory(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a := e.mk("Khách A", "0901234567", 1_000_000)
	b := e.mk("Khách B", "0907654321", 0)
	p := make([]seedProd, 7)
	for i := range p {
		p[i] = e.prod(fmt.Sprintf("P%d", i), fmt.Sprintf("SP %d", i))
	}
	e.order(a, "A1", "COMPLETED", map[seedProd]int{p[0]: 5, p[1]: 1})
	e.order(a, "A2", "COMPLETED", map[seedProd]int{p[0]: 2, p[2]: 4, p[3]: 3, p[4]: 2, p[5]: 1, p[6]: 1})
	e.order(a, "A3", "CANCELLED", map[seedProd]int{p[6]: 100})
	e.order(a, "A4", "NEW", map[seedProd]int{p[1]: 1})
	e.order(a, "A5", "COMPLETED", map[seedProd]int{p[1]: 1})
	e.order(a, "A6", "COMPLETED", map[seedProd]int{p[1]: 1})
	e.order(b, "B1", "COMPLETED", map[seedProd]int{p[0]: 9})
	if err := e.seedDebt(a, 300_000, 1_000_000); err != nil {
		t.Fatal(err)
	}

	t.Run("AC1 lookup formats and summary", func(t *testing.T) {
		for _, ph := range []string{"0901234567", "%2B84901234567", "84901234567", "0901%20234%20567"} {
			code, m := e.do(auth.RoleStaff, "GET", "/customers/lookup?phone="+ph, "", "")
			if code != 200 || int64(m["id"].(float64)) != a {
				t.Fatalf("%s: %d %v", ph, code, m)
			}
		}
		_, m := e.do(auth.RoleOwner, "GET", "/customers/lookup?phone=0901234567", "", "")
		if m["debt"].(float64) != 300000 || m["order_count"].(float64) != 4 {
			t.Fatalf("debt/order_count: %v", m)
		}
		// A1 6000 + A2 13000 + A5 1000 + A6 1000 = 21000 (bỏ CANCELLED/NEW)
		if m["total_spent"].(float64) != 21000 || m["last_order_at"] == nil {
			t.Fatalf("spent/last: %v", m)
		}
		if _, err := time.Parse(time.RFC3339, m["last_order_at"].(string)); err != nil || !strings.HasSuffix(m["last_order_at"].(string), "+07:00") {
			t.Fatalf("last_order_at %v", m["last_order_at"])
		}
		top := m["top_products"].([]any)
		if len(top) != 5 {
			t.Fatalf("top len %d", len(top))
		}
		first := top[0].(map[string]any)
		if int64(first["product_id"].(float64)) != p[0].id || first["qty"].(float64) != 7 {
			t.Fatalf("top[0]=%v", first) // p0: 5+2
		}
		if n := len(m["recent_orders"].([]any)); n != 5 {
			t.Fatalf("recent %d", n)
		}
		if _, leak := m["recent_orders"].([]any)[0].(map[string]any)["cogs_amount"]; leak {
			t.Fatal("cogs leaked")
		}
	})

	t.Run("AC1 not found and invalid", func(t *testing.T) {
		if code, m := e.do(auth.RoleStaff, "GET", "/customers/lookup?phone=0911111111", "", ""); code != 404 {
			t.Fatalf("%d %v", code, m)
		}
		if code, _ := e.do(auth.RoleStaff, "GET", "/customers/lookup?phone=abc", "", ""); code != 422 {
			t.Fatalf("invalid: %d", code)
		}
		if code, _ := e.do(auth.RoleStaff, "GET", "/customers/lookup", "", ""); code != 422 {
			t.Fatalf("missing: %d", code)
		}
	})

	t.Run("AC2 history keyset only own orders", func(t *testing.T) {
		var codes []string
		cursor := ""
		for pages := 0; pages < 10; pages++ {
			path := fmt.Sprintf("/customers/%d/history?limit=2", a)
			if cursor != "" {
				path += "&cursor=" + cursor
			}
			code, m := e.do(auth.RoleStaff, "GET", path, "", "")
			if code != 200 {
				t.Fatalf("%d %v", code, m)
			}
			items := m["items"].([]any)
			if len(items) > 2 {
				t.Fatalf("page size %d", len(items))
			}
			for _, it := range items {
				o := it.(map[string]any)
				codes = append(codes, o["code"].(string))
				if len(o["items"].([]any)) == 0 || o["total"] == nil || o["status"] == nil || o["created_at"] == nil {
					t.Fatalf("order fields %v", o)
				}
			}
			if m["next_cursor"] == nil {
				break
			}
			cursor = m["next_cursor"].(string)
		}
		want := []string{"A6", "A5", "A4", "A3", "A2", "A1"}
		if strings.Join(codes, ",") != strings.Join(want, ",") {
			t.Fatalf("got %v want %v", codes, want)
		}
		if code, _ := e.do(auth.RoleStaff, "GET", "/customers/999999/history", "", ""); code != 404 {
			t.Fatalf("unknown customer %d", code)
		}
		if code, _ := e.do(auth.RoleStaff, "GET", fmt.Sprintf("/customers/%d/history?cursor=x", a), "", ""); code != 422 {
			t.Fatalf("bad cursor %d", code)
		}
		_, m := e.do(auth.RoleOwner, "GET", fmt.Sprintf("/customers/%d/history", b), "", "")
		if items := m["items"].([]any); len(items) != 1 || items[0].(map[string]any)["code"] != "B1" {
			t.Fatalf("b history %v", m)
		}
	})

	t.Run("AC5 auth", func(t *testing.T) {
		for _, path := range []string{"/customers/lookup?phone=0901234567", fmt.Sprintf("/customers/%d/history", a)} {
			if code, _ := e.do("", "GET", path, "", ""); code != 401 {
				t.Fatalf("%s no token: %d", path, code)
			}
			for _, r := range []auth.Role{auth.RoleOwner, auth.RoleStaff} {
				if code, _ := e.do(r, "GET", path, "", ""); code != 200 {
					t.Fatalf("%s %s: %d", path, r, code)
				}
			}
		}
	})

	t.Run("AC1 p95 with 5k customers", func(t *testing.T) {
		if _, err := e.app.Pool.Exec(ctx, `INSERT INTO customers(phone,name) SELECT '8493'||lpad(g::text,7,'0'), 'KH '||g FROM generate_series(1,5000) g`); err != nil {
			t.Fatal(err)
		}
		if _, err := e.app.Pool.Exec(ctx, `ANALYZE`); err != nil {
			t.Fatal(err)
		}
		var ds []time.Duration
		for i := 0; i < 100; i++ {
			req := httptest.NewRequest("GET", fmt.Sprintf("/v1/customers/lookup?phone=093%07d", 1+i*37), nil)
			req.Header.Set("Authorization", "Bearer "+e.tok[auth.RoleStaff])
			rec := httptest.NewRecorder()
			st := time.Now()
			e.app.Router.ServeHTTP(rec, req)
			ds = append(ds, time.Since(st))
			if rec.Code != http.StatusOK {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
		}
		sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
		t.Logf("lookup p95=%s max=%s", ds[94], ds[99])
		if os.Getenv("BENCH_STRICT") == "1" && ds[94] >= 50*time.Millisecond {
			t.Fatalf("p95 %s >= 50ms", ds[94])
		}
	})
}

// B-24 AC5: lịch sử/tóm tắt không lộ giá vốn dưới mọi role.
func TestB24NoCostLeak(t *testing.T) {
	e := newEnv(t)
	a := e.mk("Khách C", "0905555555", 0)
	p := e.prod("NC1", "SP NC")
	oid := e.order(a, "C1", "COMPLETED", map[seedProd]int{p: 2})
	if _, err := e.app.Pool.Exec(context.Background(), `UPDATE orders SET cogs_amount=987654 WHERE id=$1`, oid); err != nil {
		t.Fatal(err)
	}
	for _, r := range []auth.Role{auth.RoleOwner, auth.RoleStaff} {
		for _, path := range []string{fmt.Sprintf("/customers/%d/history", a), "/customers/lookup?phone=0905555555"} {
			_, m := e.do(r, "GET", path, "", "")
			s := fmt.Sprint(m)
			for _, k := range []string{"cogs", "unit_cost", "cost", "987654"} {
				if strings.Contains(s, k) {
					t.Fatalf("%s %s leaks %q: %s", r, path, k, s)
				}
			}
		}
	}
}
