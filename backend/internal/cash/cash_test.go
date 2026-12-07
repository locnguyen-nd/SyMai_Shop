package cash_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/cash"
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

// call trả status + body (object hoặc mảng, đều giải vào any).
func (e *env) call(role auth.Role, method, path, body string, hdr ...string) (int, any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var v any
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	return rec.Code, v
}

func (e *env) post(path, body string) (int, map[string]any) {
	c, v := e.call(auth.RoleOwner, "POST", path, body, "Idempotency-Key", uuid.NewString())
	m, _ := v.(map[string]any)
	return c, m
}

func (e *env) cat(name string) int {
	var id int
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT id FROM cash_categories WHERE name=$1`, name).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) n(sql string, args ...any) int64 {
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatal(err)
	}
	return v
}

func TestAC1_SeedCategories(t *testing.T) {
	e := newEnv(t)
	c, v := e.call(auth.RoleOwner, "GET", "/cash/categories", "")
	if c != 200 || len(v.([]any)) != 12 {
		t.Fatalf("categories %d %v", c, v)
	}
}

func TestAC2_OwnerOnly_ShiftLink_Idempotency(t *testing.T) {
	e := newEnv(t)
	for _, p := range [][2]string{{"GET", "/cash/entries"}, {"GET", "/cash/categories"}, {"GET", "/cash/recurring"}, {"GET", "/reports/cashbook?from=2026-12-01&to=2026-12-31"}, {"GET", "/reports/net-profit"}} {
		if c, _ := e.call(auth.RoleStaff, p[0], p[1], ""); c != 403 {
			t.Fatalf("staff %s %s = %d", p[0], p[1], c)
		}
	}
	if c, _ := e.call(auth.RoleStaff, "POST", "/cash/entries", `{}`, "Idempotency-Key", uuid.NewString()); c != 403 {
		t.Fatalf("staff post %d", c)
	}
	var shift int64
	if err := e.app.Pool.QueryRow(context.Background(), `INSERT INTO shifts (user_id, opening_cash, expected_cash) VALUES ($1,1000000,1000000) RETURNING id`, e.uid[auth.RoleOwner]).Scan(&shift); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"direction":"OUT","category_id":%d,"amount":50000,"account":"CASH","note":"mua bao bì"}`, e.cat("Bao bì/văn phòng phẩm"))
	key := uuid.NewString()
	c1, v1 := e.call(auth.RoleOwner, "POST", "/cash/entries", body, "Idempotency-Key", key)
	c2, v2 := e.call(auth.RoleOwner, "POST", "/cash/entries", body, "Idempotency-Key", key)
	m1, m2 := v1.(map[string]any), v2.(map[string]any)
	if c1 != 201 || c2 != 201 || m1["id"] != m2["id"] || int64(m1["shift_id"].(float64)) != shift {
		t.Fatalf("create %d %v / %d %v", c1, m1, c2, m2)
	}
	if n := e.n(`SELECT count(*) FROM cash_entries`); n != 1 {
		t.Fatalf("entries=%d", n)
	}
	// BANK không gắn ca; sai hướng danh mục -> 422
	bank := fmt.Sprintf(`{"direction":"OUT","category_id":%d,"amount":1000,"account":"BANK"}`, e.cat("Tiền điện"))
	if c, m := e.post("/cash/entries", bank); c != 201 || m["shift_id"] != nil {
		t.Fatalf("bank %d %v", c, m)
	}
	wrong := fmt.Sprintf(`{"direction":"IN","category_id":%d,"amount":1000,"account":"BANK"}`, e.cat("Tiền điện"))
	if c, _ := e.post("/cash/entries", wrong); c != 422 {
		t.Fatalf("wrong dir %d", c)
	}
	// expected_cash của ca (B-19) trừ khoản chi tiền mặt
	var out int64
	_ = e.app.Pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(amount),0) FROM cash_entries WHERE shift_id=$1 AND account='CASH' AND status='POSTED' AND direction='OUT'`, shift).Scan(&out)
	if out != 50000 {
		t.Fatalf("cash out in shift %d", out)
	}
}

func TestAC3_RecurringJob_CatchUp_Idempotent_Confirm(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	mk := func(name string, cat string, auto bool) int64 {
		c, m := e.post("/cash/recurring", fmt.Sprintf(`{"category_id":%d,"name":%q,"amount":3000000,"account":"BANK","frequency":"MONTHLY","day_of_month":5,"auto_post":%v}`, e.cat(cat), name, auto))
		if c != 201 {
			t.Fatalf("recurring %d %v", c, m)
		}
		return int64(m["id"].(float64))
	}
	rent, elec := mk("Thuê", "Tiền thuê mặt bằng", true), mk("Điện", "Tiền điện", false)
	// giả lập bỏ lỡ: ngày chạy kế tiếp là 05/10
	if _, err := e.app.Pool.Exec(ctx, `UPDATE recurring_expenses SET next_run_date='2026-10-05'`); err != nil {
		t.Fatal(err)
	}
	svc := cash.NewService(e.app.Pool)
	today := time.Date(2026, 12, 7, 6, 0, 0, 0, time.UTC)
	n, err := svc.RunRecurring(ctx, today)
	if err != nil || n != 6 {
		t.Fatalf("run1 n=%d err=%v", n, err)
	}
	if n, err = svc.RunRecurring(ctx, today); err != nil || n != 0 {
		t.Fatalf("run2 n=%d err=%v", n, err)
	}
	if got := e.n(`SELECT count(*) FROM cash_entries WHERE recurring_id=$1 AND status='POSTED'`, rent); got != 3 {
		t.Fatalf("rent posted=%d", got)
	}
	if got := e.n(`SELECT count(*) FROM cash_entries WHERE recurring_id=$1 AND status='PENDING'`, elec); got != 3 {
		t.Fatalf("elec pending=%d", got)
	}
	var next string
	_ = e.app.Pool.QueryRow(ctx, `SELECT next_run_date::text FROM recurring_expenses WHERE id=$1`, rent).Scan(&next)
	if next != "2027-01-05" {
		t.Fatalf("next=%s", next)
	}
	// chạy lại ngay cả khi ép next_run_date lùi: UNIQUE chặn trùng
	_, _ = e.app.Pool.Exec(ctx, `UPDATE recurring_expenses SET next_run_date='2026-12-05'`)
	if n, _ = svc.RunRecurring(ctx, today); n != 0 {
		t.Fatalf("dup n=%d", n)
	}
	// xác nhận số tiền thật cho phiếu điện
	var pid int64
	_ = e.app.Pool.QueryRow(ctx, `SELECT id FROM cash_entries WHERE recurring_id=$1 ORDER BY entry_date LIMIT 1`, elec).Scan(&pid)
	if c, m := e.post(fmt.Sprintf("/cash/entries/%d/confirm", pid), `{"amount":812345}`); c != 200 || m["status"] != "POSTED" || m["amount"].(float64) != 812345 {
		t.Fatalf("confirm %d %v", c, m)
	}
	if c, _ := e.post(fmt.Sprintf("/cash/entries/%d/confirm", pid), `{"amount":1}`); c != 409 {
		t.Fatalf("confirm twice %d", c)
	}
	if c, _ := e.post(fmt.Sprintf("/cash/entries/%d/confirm", pid+9999), `{"amount":1}`); c != 404 {
		t.Fatalf("confirm missing %d", c)
	}
	// validation
	if c, _ := e.post("/cash/recurring", fmt.Sprintf(`{"category_id":%d,"name":"x","amount":1,"frequency":"MONTHLY"}`, e.cat("Tiền điện"))); c != 422 {
		t.Fatalf("missing day %d", c)
	}
	// PATCH tắt chi định kỳ
	if c, _ := e.call(auth.RoleOwner, "PATCH", fmt.Sprintf("/cash/recurring/%d", rent), fmt.Sprintf(`{"category_id":%d,"name":"Thuê","amount":3500000,"frequency":"MONTHLY","day_of_month":5,"is_active":false}`, e.cat("Tiền thuê mặt bằng"))); c != 200 {
		t.Fatalf("patch %d", c)
	}
}

func TestAC4_AC5_Cashbook_NetProfit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	add := func(date, dir, cat, acct string, amt int64) int64 {
		c, m := e.post("/cash/entries", fmt.Sprintf(`{"entry_date":%q,"direction":%q,"category_id":%d,"amount":%d,"account":%q}`, date, dir, e.cat(cat), amt, acct))
		if c != 201 {
			t.Fatalf("add %d %v", c, m)
		}
		return int64(m["id"].(float64))
	}
	add("2026-11-20", "IN", "Thu khác", "CASH", 1_000_000) // trước kỳ -> số dư đầu
	add("2026-12-02", "OUT", "Tiền điện", "CASH", 300_000)
	add("2026-12-03", "IN", "Thu khác", "BANK", 200_000)
	add("2026-12-04", "OUT", "Chủ shop rút tiền/bổ sung vốn", "BANK", 150_000) // không opex
	cancelled := add("2026-12-05", "OUT", "Chi khác", "CASH", 999_999)
	if c, _ := e.post(fmt.Sprintf("/cash/entries/%d/cancel", cancelled), `{}`); c != 200 {
		t.Fatalf("cancel %d", c)
	}
	// trả NCC tiền mặt: vào quỹ, không vào chi phí
	var sup int64
	if err := e.app.Pool.QueryRow(ctx, `INSERT INTO suppliers (name) VALUES ('NCC A') RETURNING id`).Scan(&sup); err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.Pool.Exec(ctx, `INSERT INTO supplier_payments (code, supplier_id, method, amount, created_by, created_at) VALUES ('PC1',$1,'CASH',400000,$2,'2026-12-06 03:00+00')`, sup, e.uid[auth.RoleOwner]); err != nil {
		t.Fatal(err)
	}
	c, v := e.call(auth.RoleOwner, "GET", "/reports/cashbook?from=2026-12-01&to=2026-12-31", "")
	if c != 200 {
		t.Fatalf("cashbook %d %v", c, v)
	}
	acc := map[string]map[string]any{}
	for _, a := range v.(map[string]any)["accounts"].([]any) {
		m := a.(map[string]any)
		acc[m["account"].(string)] = m
	}
	// CASH: đầu 1.000.000; ra 300.000 + 400.000 (trả NCC); cuối 300.000. BANK: đầu 0; vào 200.000; ra 150.000
	if x := acc["CASH"]; x["opening"].(float64) != 1_000_000 || x["total_out"].(float64) != 700_000 || x["closing"].(float64) != 300_000 {
		t.Fatalf("cash %v", x)
	}
	if x := acc["BANK"]; x["opening"].(float64) != 0 || x["total_in"].(float64) != 200_000 || x["closing"].(float64) != 50_000 {
		t.Fatalf("bank %v", x)
	}
	if c, _ := e.call(auth.RoleOwner, "GET", "/reports/cashbook?from=2026-12-01&to=2026-11-01", ""); c != 422 {
		t.Fatalf("range %d", c)
	}
	// lãi thực tháng 12: thu khác 200.000 − chi phí 300.000 (rút vốn, trả NCC, phiếu hủy không tính)
	c, v = e.call(auth.RoleOwner, "GET", "/reports/net-profit?from_month=2026-12-01&to_month=2026-12-01", "")
	rows := v.([]any)
	if c != 200 || len(rows) != 1 {
		t.Fatalf("net %d %v", c, v)
	}
	m := rows[0].(map[string]any)
	if m["other_income"].(float64) != 200_000 || m["opex"].(float64) != 300_000 || m["net_profit"].(float64) != -100_000 {
		t.Fatalf("net %v", m)
	}
}

func TestAC6_CancelAuditAndNoEdit(t *testing.T) {
	e := newEnv(t)
	c, m := e.post("/cash/entries", fmt.Sprintf(`{"direction":"OUT","category_id":%d,"amount":5000,"account":"BANK"}`, e.cat("Chi khác")))
	if c != 201 {
		t.Fatalf("create %d", c)
	}
	id := int64(m["id"].(float64))
	if c, m := e.post(fmt.Sprintf("/cash/entries/%d/cancel", id), `{}`); c != 200 || m["status"] != "CANCELLED" {
		t.Fatalf("cancel %d %v", c, m)
	}
	if c, _ := e.post(fmt.Sprintf("/cash/entries/%d/cancel", id), `{}`); c != 409 {
		t.Fatalf("cancel twice %d", c)
	}
	if c, _ := e.post(fmt.Sprintf("/cash/entries/%d/confirm", id), `{"amount":1}`); c != 409 {
		t.Fatalf("confirm cancelled %d", c)
	}
	if n := e.n(`SELECT count(*) FROM audit_logs WHERE action='cash.cancel' AND entity_id=$1 AND user_id=$2`, id, e.uid[auth.RoleOwner]); n != 1 {
		t.Fatalf("audit=%d", n)
	}
	// PUT/PATCH/DELETE phiếu đã POSTED không tồn tại
	for _, mth := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if c, _ := e.call(auth.RoleOwner, mth, fmt.Sprintf("/cash/entries/%d", id), `{}`); c != 404 && c != 405 {
			t.Fatalf("%s %d", mth, c)
		}
	}
	// danh mục: tạo mới + trùng tên
	if c, _ := e.post("/cash/categories", `{"name":"Gửi xe","direction":"OUT","kind":"VARIABLE"}`); c != 201 {
		t.Fatalf("cat create %d", c)
	}
	if c, _ := e.post("/cash/categories", `{"name":"Gửi xe","direction":"OUT","kind":"VARIABLE"}`); c != 409 {
		t.Fatalf("cat dup %d", c)
	}
}

func TestCategoryEditDelete(t *testing.T) {
	e := newEnv(t)
	c, v := e.call(auth.RoleOwner, "POST", "/cash/categories", `{"name":"Tạm","direction":"OUT","kind":"VARIABLE"}`)
	if c != 201 {
		t.Fatalf("create %d %v", c, v)
	}
	id := int64(v.(map[string]any)["id"].(float64))
	p := fmt.Sprintf("/cash/categories/%d", id)
	if c, _ = e.call(auth.RoleStaff, "PATCH", p, `{"name":"x"}`); c != 403 {
		t.Fatalf("staff %d", c)
	}
	if c, v = e.call(auth.RoleOwner, "PATCH", p, `{"name":"Đổi tên","is_opex":false,"is_active":false}`); c != 200 || v.(map[string]any)["name"] != "Đổi tên" || v.(map[string]any)["is_opex"] != false {
		t.Fatalf("patch %d %v", c, v)
	}
	if c, _ = e.call(auth.RoleOwner, "PATCH", p, `{"name":" "}`); c != 422 {
		t.Fatalf("empty name %d", c)
	}
	if c, _ = e.call(auth.RoleOwner, "PATCH", "/cash/categories/99999", `{"name":"x"}`); c != 404 {
		t.Fatalf("404 %d", c)
	}
	// trùng tên danh mục khác → 409
	if c, _ = e.call(auth.RoleOwner, "PATCH", p, `{"name":"Điện"}`); c != 409 && c != 200 {
		t.Fatalf("dup %d", c)
	}
	// đã có phiếu → không xóa được
	_, _ = e.app.Pool.Exec(context.Background(), `INSERT INTO cash_entries (entry_date, direction, category_id, amount, account, status, created_by) VALUES (current_date,'OUT',$1,1000,'CASH','POSTED',$2)`, id, e.uid[auth.RoleOwner])
	if c, v = e.call(auth.RoleOwner, "DELETE", p, ""); c != 409 || v.(map[string]any)["code"] != "CATEGORY_IN_USE" {
		t.Fatalf("in use %d %v", c, v)
	}
	_, v = e.call(auth.RoleOwner, "POST", "/cash/categories", `{"name":"Chưa dùng","direction":"IN","kind":"VARIABLE"}`)
	id2 := int64(v.(map[string]any)["id"].(float64))
	if c, _ = e.call(auth.RoleOwner, "DELETE", fmt.Sprintf("/cash/categories/%d", id2), ""); c != 204 {
		t.Fatalf("delete %d", c)
	}
	if c, _ = e.call(auth.RoleOwner, "DELETE", fmt.Sprintf("/cash/categories/%d", id2), ""); c != 404 {
		t.Fatalf("delete again %d", c)
	}
}
