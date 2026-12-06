package catalog_test

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/platform/auth"
)

func order(out map[string]any) string {
	var r []string
	for _, it := range out["items"].([]any) {
		r = append(r, it.(map[string]any)["product_name"].(string))
	}
	return strings.Join(r, "|")
}

func TestB24Ranking(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	slow := seedProduct(t, e, "RA", "Sữa Rank Alpha", true, 1000, 5, 0)
	hot := seedProduct(t, e, "RB", "Sữa Rank Beta", true, 1000, 5, 0)
	oos := seedProduct(t, e, "RC", "Sữa Rank Hot Het Hang", true, 1000, 5, 5) // available = 0
	mj0 := seedProduct(t, e, "MJ0", "Sữa Meiji số 0", true, 1000, 5, 0)
	seedProduct(t, e, "MJ9", "Sữa Meiji số 9", true, 1000, 5, 0)

	var cust int64
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO customers(phone,name) VALUES('84900000001','K') RETURNING id`).Scan(&cust); err != nil {
		t.Fatal(err)
	}
	sell := func(code, status string, p seeded, qty, factor int, ageDays int) {
		var oid int64
		if err := e.app.Pool.QueryRow(ctx, `INSERT INTO orders(code,channel,status,fulfillment,customer_id,subtotal,total,completed_at)
			VALUES($1,'POS',$2::order_status,'IN_STORE',$3,1000,1000, now() - $4::int * interval '1 day') RETURNING id`, code, status, cust, ageDays).Scan(&oid); err != nil {
			t.Fatal(err)
		}
		if _, err := e.app.Pool.Exec(ctx, `INSERT INTO order_items(order_id,product_id,unit_id,product_name,unit_name,factor,qty,unit_price,line_total)
			VALUES($1,$2,$3,'n','x',$4,$5,1,1)`, oid, p.product, p.base, factor, qty); err != nil {
			t.Fatal(err)
		}
	}
	sell("R1", "COMPLETED", hot, 2, 6, 1)     // 12 base
	sell("R2", "COMPLETED", slow, 1, 1, 2)    // 1
	sell("R3", "COMPLETED", oos, 100, 1, 1)   // rất chạy nhưng hết tồn
	sell("R4", "CANCELLED", slow, 500, 1, 1)  // không tính
	sell("R5", "COMPLETED", slow, 500, 1, 45) // ngoài 30 ngày

	stat := func() map[int64]int {
		rows, err := e.app.Pool.Query(ctx, `SELECT product_id, qty_30d FROM product_stats`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		m := map[int64]int{}
		for rows.Next() {
			var id int64
			var q int
			if err := rows.Scan(&id, &q); err != nil {
				t.Fatal(err)
			}
			m[id] = q
		}
		return m
	}

	t.Run("AC3 refresh idempotent", func(t *testing.T) {
		for i := 0; i < 2; i++ {
			if _, err := catalog.RefreshProductStats(ctx, e.app.Pool); err != nil {
				t.Fatal(err)
			}
			m := stat()
			if m[hot.product] != 12 || m[slow.product] != 1 || m[oos.product] != 100 {
				t.Fatalf("run %d stats %v", i, m)
			}
		}
	})

	t.Run("AC3/AC4 bán chạy lên trước, hết tồn cuối", func(t *testing.T) {
		_, out := getLookup(t, e, auth.RoleStaff, "q="+url.QueryEscape("sua rank"))
		if got := order(out); got != "Sữa Rank Beta|Sữa Rank Alpha|Sữa Rank Hot Het Hang" {
			t.Fatalf("got %s", got)
		}
	})

	t.Run("AC3 khớp nguyên cụm trước bán chạy", func(t *testing.T) {
		// "rank alpha" là cụm liền chỉ ở Alpha; Beta bán chạy hơn nhưng không khớp cụm → bị loại bởi regex token (alpha).
		_, out := getLookup(t, e, auth.RoleStaff, "q="+url.QueryEscape("rank alpha"))
		if got := order(out); !strings.HasPrefix(got, "Sữa Rank Alpha") {
			t.Fatalf("got %s", got)
		}
		// Meiji 9 bán chạy hơn Meiji 0: "meiji" khớp cụm cả hai → bán chạy thắng.
		sell("R6", "COMPLETED", seeded{product: mustID(t, e, "MJ9"), base: mustUnit(t, e, "MJ9")}, 3, 1, 1)
		if _, err := catalog.RefreshProductStats(ctx, e.app.Pool); err != nil {
			t.Fatal(err)
		}
		_, out = getLookup(t, e, auth.RoleStaff, "q=meiji")
		if got := order(out); got != "Sữa Meiji số 9|Sữa Meiji số 0" {
			t.Fatalf("got %s", got)
		}
	})

	t.Run("AC4 mej 0 không hồi quy", func(t *testing.T) {
		_, out := getLookup(t, e, auth.RoleStaff, "q="+url.QueryEscape("mej 0"))
		if got := names(out); len(got) != 1 || got[0] != "Sữa Meiji số 0" {
			t.Fatalf("got %v", got)
		}
		_ = mj0
	})

	t.Run("AC3 hết cửa sổ về 0", func(t *testing.T) {
		if _, err := e.app.Pool.Exec(ctx, `UPDATE orders SET completed_at = now() - interval '40 days' WHERE code='R2'`); err != nil {
			t.Fatal(err)
		}
		if _, err := catalog.RefreshProductStats(ctx, e.app.Pool); err != nil {
			t.Fatal(err)
		}
		if m := stat(); m[slow.product] != 0 {
			t.Fatalf("stale stat %v", m)
		}
	})

	t.Run("AC5 auth và không lộ giá vốn", func(t *testing.T) {
		if code, _ := getLookup(t, e, "", "q=rank"); code != 401 {
			t.Fatalf("%d", code)
		}
		for _, r := range []auth.Role{auth.RoleOwner, auth.RoleStaff} {
			code, out := e.do(t, r, "GET", "/v1/pos/lookup?q=rank", nil)
			if code != 200 {
				t.Fatalf("%s %d", r, code)
			}
			for _, k := range []string{"unit_cost", "cost", "cogs_amount", "cost_price"} {
				if _, ok := out["items"].([]any)[0].(map[string]any)[k]; ok {
					t.Fatalf("leak %s", k)
				}
			}
		}
	})
}

func mustID(t *testing.T, e env, sku string) int64 {
	t.Helper()
	var id int64
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT id FROM products WHERE sku=$1`, sku).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func mustUnit(t *testing.T, e env, sku string) int64 {
	t.Helper()
	var id int64
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku=$1 AND u.is_base`, sku).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// B-03 review: q rất dài / nhiều token không được làm hỏng truy vấn.
func TestB03LongQuery(t *testing.T) {
	e := newEnv(t)
	seedProduct(t, e, "LQ1", "Sữa Long Query", true, 1000, 5, 0)
	for _, q := range []string{strings.Repeat("a", 5000), strings.Repeat("sua long ", 600), strings.Repeat("ữ", 5000), "a b c d e f g h i j sua"} {
		code, out := getLookup(t, e, auth.RoleStaff, "q="+url.QueryEscape(q))
		if code != 200 && code != 422 {
			t.Fatalf("len=%d: %d %v", len(q), code, out)
		}
	}
	// q dài nhưng 5 token đầu khớp: vẫn tìm được (cắt ở 40 ký tự).
	_, out := getLookup(t, e, auth.RoleStaff, "q="+url.QueryEscape("sua long query"+strings.Repeat(" ", 4000)+"x"))
	if got := order(out); got != "Sữa Long Query" {
		t.Fatalf("got %q", got)
	}
}
