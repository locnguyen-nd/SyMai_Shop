package report_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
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

func (e *env) get(role auth.Role, path string) (int, []byte, http.Header) {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/v1"+path, nil)
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes(), rec.Header()
}

func (e *env) q1(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

// seed: 1 SP, 2 lô (giá vốn 1000 và 3000), bán 10 từ lô 1 (giá 2000) và 5 từ lô 2 (giá 2000 => lỗ).
func (e *env) seed() (pid int64) {
	e.t.Helper()
	pid = e.q1(`INSERT INTO products(sku,name,slug,base_unit_name) VALUES ('R1','SP R1','r1','Lon') RETURNING id`)
	unit := e.q1(`INSERT INTO product_units(product_id,name,factor,is_base,price) VALUES ($1,'Lon',1,true,2000) RETURNING id`, pid)
	b1 := e.q1(`INSERT INTO stock_batches(product_id,batch_code,expiry_date,unit_cost,qty_received,qty_on_hand) VALUES ($1,'L1', current_date+60,1000,100,90) RETURNING id`, pid)
	b2 := e.q1(`INSERT INTO stock_batches(product_id,batch_code,expiry_date,unit_cost,qty_received,qty_on_hand) VALUES ($1,'L2', current_date+10,3000,50,45) RETURNING id`, pid)
	for i, x := range []struct{ batch, qty, cost int64 }{{b1, 10, 1000}, {b2, 5, 3000}} {
		oid := e.q1(`INSERT INTO orders(code,channel,status,fulfillment,subtotal,total,completed_at)
		             VALUES ($1,'POS','COMPLETED','IN_STORE',$2,$2,now()) RETURNING id`, "SMR"+string(rune('A'+i)), x.qty*2000)
		iid := e.q1(`INSERT INTO order_items(order_id,product_id,unit_id,product_name,unit_name,factor,qty,unit_price,line_total)
		             VALUES ($1,$2,$3,'SP R1','Lon',1,$4,2000,$5) RETURNING id`, oid, pid, unit, x.qty, x.qty*2000)
		if _, err := e.app.Pool.Exec(context.Background(),
			`INSERT INTO order_item_batches(order_item_id,batch_id,base_qty,unit_cost) VALUES ($1,$2,$3,$4)`, iid, x.batch, x.qty, x.cost); err != nil {
			e.t.Fatal(err)
		}
	}
	return pid
}

func TestBatchProfit(t *testing.T) {
	e := newEnv(t)
	e.seed()
	day := time.Now().In(time.FixedZone("ICT", 7*3600)).Format("2006-01-02")
	q := "?from=" + day + "&to=" + day

	if code, _, _ := e.get(auth.RoleStaff, "/reports/batch-profit"+q); code != 403 {
		t.Fatalf("staff: %d", code)
	}
	if code, _, _ := e.get(auth.RoleOwner, "/reports/batch-profit"); code != 422 {
		t.Fatalf("missing range: %d", code)
	}
	code, body, _ := e.get(auth.RoleOwner, "/reports/batch-profit"+q)
	var res struct {
		Totals map[string]float64
		Rows   []map[string]any
	}
	_ = json.Unmarshal(body, &res)
	if code != 200 || len(res.Rows) != 2 || res.Totals["revenue"] != 30000 || res.Totals["cogs"] != 25000 || res.Totals["gross_profit"] != 5000 {
		t.Fatalf("batch: %d %s", code, body)
	}
	_, body, _ = e.get(auth.RoleOwner, "/reports/batch-profit"+q+"&negative_only=true")
	_ = json.Unmarshal(body, &res)
	if len(res.Rows) != 1 || res.Rows[0]["batch_code"] != "L2" || res.Rows[0]["gross_profit"].(float64) != -5000 {
		t.Fatalf("negative: %s", body)
	}
	for _, g := range []string{"product", "brand", "supplier", "channel", "promotion"} {
		_, body, _ = e.get(auth.RoleOwner, "/reports/batch-profit"+q+"&group_by="+g)
		_ = json.Unmarshal(body, &res)
		if len(res.Rows) != 1 || res.Rows[0]["revenue"].(float64) != 30000 {
			t.Fatalf("group %s: %s", g, body)
		}
	}
	if code, _, _ := e.get(auth.RoleOwner, "/reports/batch-profit"+q+"&group_by=zzz"); code != 422 {
		t.Fatalf("bad group: %d", code)
	}
	code, body, h := e.get(auth.RoleOwner, "/reports/batch-profit"+q+"&format=xlsx")
	if code != 200 || !strings.Contains(h.Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("xlsx: %d %s", code, h.Get("Content-Type"))
	}
	if _, err := zip.NewReader(bytes.NewReader(body), int64(len(body))); err != nil {
		t.Fatalf("xlsx not a zip: %v", err)
	}
}

func TestStockValue(t *testing.T) {
	e := newEnv(t)
	e.seed() // tồn: 90*1000 + 45*3000 = 225000
	if code, _, _ := e.get(auth.RoleStaff, "/reports/stock-value"); code != 403 {
		t.Fatalf("staff: %d", code)
	}
	for _, g := range []string{"category", "brand", "supplier", "expiry_bucket"} {
		code, body, _ := e.get(auth.RoleOwner, "/reports/stock-value?group_by="+g)
		var res struct {
			TotalValue float64          `json:"total_value"`
			Rows       []map[string]any `json:"rows"`
			SlowItems  []map[string]any `json:"slow_items"`
		}
		_ = json.Unmarshal(body, &res)
		if code != 200 || res.TotalValue != 225000 || len(res.Rows) == 0 || len(res.SlowItems) != 1 {
			t.Fatalf("%s: %d %s", g, code, body)
		}
	}
	// as_of quá khứ: lô nhập hôm nay chưa tồn tại.
	past := time.Now().AddDate(0, 0, -3).Format("2006-01-02")
	_, body, _ := e.get(auth.RoleOwner, "/reports/stock-value?as_of="+past)
	var res struct {
		TotalValue float64 `json:"total_value"`
	}
	_ = json.Unmarshal(body, &res)
	if res.TotalValue != 0 {
		t.Fatalf("as_of past: %s", body)
	}
	fut := time.Now().AddDate(0, 0, 5).Format("2006-01-02")
	if code, _, _ := e.get(auth.RoleOwner, "/reports/stock-value?as_of="+fut); code != 422 {
		t.Fatalf("future: %d", code)
	}
	if code, _, _ := e.get(auth.RoleOwner, "/reports/stock-value?group_by=x"); code != 422 {
		t.Fatalf("bad group: %d", code)
	}
}

// limit/cursor chỉ cắt rows; totals vẫn của toàn bộ dòng; không limit → như cũ (không next_cursor).
func TestBatchProfitPaging(t *testing.T) {
	e := newEnv(t)
	e.seed()
	day := time.Now().In(time.FixedZone("ICT", 7*3600)).Format("2006-01-02")
	q := "?from=" + day + "&to=" + day
	type page struct {
		Totals     map[string]float64
		Rows       []map[string]any
		NextCursor *string `json:"next_cursor"`
	}
	var p1, p2 page
	code, body, _ := e.get(auth.RoleOwner, "/reports/batch-profit"+q+"&limit=1")
	_ = json.Unmarshal(body, &p1)
	if code != 200 || len(p1.Rows) != 1 || p1.NextCursor == nil || *p1.NextCursor != "1" || p1.Totals["revenue"] != 30000 {
		t.Fatalf("page1: %d %s", code, body)
	}
	_, body, _ = e.get(auth.RoleOwner, "/reports/batch-profit"+q+"&limit=1&cursor="+*p1.NextCursor)
	_ = json.Unmarshal(body, &p2)
	if len(p2.Rows) != 1 || p2.NextCursor != nil || p2.Rows[0]["key"] == p1.Rows[0]["key"] {
		t.Fatalf("page2: %s", body)
	}
	if code, _, _ := e.get(auth.RoleOwner, "/reports/batch-profit"+q+"&limit=501"); code != 422 {
		t.Fatalf("limit too big: %d", code)
	}
	var all page
	_, body, _ = e.get(auth.RoleOwner, "/reports/batch-profit"+q)
	_ = json.Unmarshal(body, &all)
	if len(all.Rows) != 2 || all.NextCursor != nil {
		t.Fatalf("legacy: %s", body)
	}
}
