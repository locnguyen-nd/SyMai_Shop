package customer_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/customer"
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
	for _, r := range []auth.Role{auth.RoleOwner, auth.RoleManager, auth.RoleCashier, auth.RoleWarehouse} {
		var id int64
		if err := e.app.Pool.QueryRow(context.Background(),
			`INSERT INTO users (username, full_name, password_hash, role) VALUES ($1,$3,'x',$2::user_role) RETURNING id`,
			strings.ToLower(string(r)), string(r), string(r)).Scan(&id); err != nil {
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

func (e *env) do(role auth.Role, method, path, body, idemKey string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	if role != "" {
		req.Header.Set("Authorization", "Bearer "+e.tok[role])
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *env) create(role auth.Role, body string) (int, map[string]any) {
	return e.do(role, http.MethodPost, "/customers", body, "")
}

func (e *env) mk(name, phone string, limit int64) int64 {
	e.t.Helper()
	code, m := e.create(auth.RoleOwner, fmt.Sprintf(`{"name":%q,"phone":%q,"debt_limit":%d}`, name, phone, limit))
	if code != 201 {
		e.t.Fatalf("create %d %v", code, m)
	}
	return int64(m["id"].(float64))
}

// seedDebt ghi nợ qua API dùng chung của B-05.
func (e *env) seedDebt(id, amount, limitCheck int64) error {
	ctx := context.Background()
	tx, err := e.app.Pool.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := customer.CheckDebtLimit(ctx, tx, id, limitCheck); err != nil {
		return err
	}
	if _, err := customer.AddDebt(ctx, tx, id, 0, amount, 0, "test"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (e *env) balance(id int64) int64 {
	e.t.Helper()
	var b int64
	if err := e.app.Pool.QueryRow(context.Background(),
		`SELECT COALESCE(SUM(amount),0) FROM customer_debt_ledger WHERE customer_id=$1`, id).Scan(&b); err != nil {
		e.t.Fatal(err)
	}
	return b
}

func errCode(m map[string]any) string { s, _ := m["code"].(string); return s }

func TestNormalizePhone(t *testing.T) {
	ok := map[string]string{
		"0912345678": "84912345678", "+84 912 345 678": "84912345678", "84912345678": "84912345678",
		"091.234.5678": "84912345678", " 0912-345-678 ": "84912345678",
	}
	for in, want := range ok {
		if got, o := customer.NormalizePhone(in); !o || got != want {
			t.Errorf("%q -> %q,%v want %q", in, got, o, want)
		}
	}
	for _, in := range []string{"", "0212345678", "091234567", "09123456789", "abc", "0912a45678", "+0912345678x", "1912345678"} {
		if _, o := customer.NormalizePhone(in); o {
			t.Errorf("%q should be invalid", in)
		}
	}
}

// AC1
func testCreateAndPhone(t *testing.T, e *env) {
	e.reset()
	code, m := e.create(auth.RoleCashier, `{"name":"Chị Lan","phone":"0912 345.678","address":"HN","child_birthday":"2024-05-01"}`)
	if code != 201 || m["phone"] != "84912345678" || m["code"] == "" || m["debt_limit"].(float64) != 0 {
		t.Fatalf("%d %v", code, m)
	}
	for _, p := range []string{"+84912345678", "84912345678", "0912345678"} {
		code, m = e.create(auth.RoleCashier, fmt.Sprintf(`{"name":"Dup","phone":%q}`, p))
		if code != 409 || errCode(m) != "PHONE_EXISTS" {
			t.Fatalf("dup %s: %d %v", p, code, m)
		}
	}
	for _, body := range []string{`{"name":"A","phone":"12345"}`, `{"name":"","phone":"0912345679"}`, `{"name":"A","phone":"0912345679","child_birthday":"x"}`, `{"name":"A","phone":"0912345679","debt_limit":-1}`} {
		code, m = e.create(auth.RoleCashier, body)
		if code != 422 {
			t.Fatalf("%s: %d %v", body, code, m)
		}
	}
	if code, _ = e.do("", http.MethodPost, "/customers", `{"name":"A","phone":"0912345679"}`, ""); code != 401 {
		t.Fatalf("unauth %d", code)
	}
	if code, _ = e.create(auth.RoleWarehouse, `{"name":"A","phone":"0912345679"}`); code != 403 {
		t.Fatalf("warehouse %d", code)
	}
}

func testListSearch(t *testing.T, e *env) {
	e.reset()
	a := e.mk("Nguyễn Thị Hoa", "0912345678", 0)
	e.mk("Trần Văn Bình", "0987654321", 0)
	search := func(q string) int {
		code, m := e.do(auth.RoleCashier, http.MethodGet, "/customers?q="+url.QueryEscape(q), "", "")
		if code != 200 {
			t.Fatalf("%d %v", code, m)
		}
		return len(m["items"].([]any))
	}
	if search("nguyen hoa") != 1 || search("0912345678") != 1 || search("84987") != 1 || search("0987") != 1 || search("zzz") != 0 || search("100%") != 0 {
		t.Fatal("search results unexpected")
	}
	if search("") != 2 {
		t.Fatal("list all")
	}
	// has_debt
	if err := e.seedDebt(a, 50000, 50000); err == nil {
		t.Fatal("limit 0 must reject debt")
	}
	code, _ := e.do(auth.RoleOwner, http.MethodGet, "/customers?has_debt=true", "", "")
	if code != 200 {
		t.Fatal(code)
	}
}

// AC2 + AC4
func testDebtLedgerAndLimit(t *testing.T, e *env) {
	e.reset()
	id := e.mk("Khách nợ", "0912345678", 100000)
	if err := e.seedDebt(id, 60000, 60000); err != nil {
		t.Fatal(err)
	}
	if err := e.seedDebt(id, 50000, 50000); !errors.Is(err, customer.ErrDebtLimitExceeded) {
		t.Fatalf("want limit exceeded, got %v", err)
	}
	if err := e.seedDebt(id, 40000, 40000); err != nil { // đúng bằng hạn mức
		t.Fatal(err)
	}
	if e.balance(id) != 100000 {
		t.Fatal(e.balance(id))
	}
	code, m := e.do(auth.RoleCashier, http.MethodGet, fmt.Sprintf("/customers/%d/debt?limit=1", id), "", "")
	if code != 200 || m["balance"].(float64) != 100000 || m["debt_limit"].(float64) != 100000 {
		t.Fatalf("%d %v", code, m)
	}
	if len(m["entries"].([]any)) != 1 || m["next_before_id"] == nil {
		t.Fatalf("paging %v", m)
	}
	code, m = e.do(auth.RoleCashier, http.MethodGet, fmt.Sprintf("/customers/%d/debt?before_id=%v", id, m["next_before_id"]), "", "")
	if code != 200 || len(m["entries"].([]any)) != 1 || m["next_before_id"] != nil {
		t.Fatalf("page2 %d %v", code, m)
	}
	if code, _ = e.do(auth.RoleCashier, http.MethodGet, "/customers/999999/debt", "", ""); code != 404 {
		t.Fatal(code)
	}

	// không SĐT -> không ghi nợ (BR-06); bản ghi cũ KiotViet có thể thiếu SĐT
	var nophone int64
	if err := e.app.Pool.QueryRow(context.Background(),
		`INSERT INTO customers (name, debt_limit) VALUES ('Khách lẻ', 1000000) RETURNING id`).Scan(&nophone); err != nil {
		t.Fatal(err)
	}
	if err := e.seedDebt(nophone, 1000, 1000); !errors.Is(err, customer.ErrNoPhone) {
		t.Fatalf("want ErrNoPhone, got %v", err)
	}
	if err := e.seedDebt(424242, 1000, 1000); !errors.Is(err, customer.ErrCustomerNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

// AC5
func testDebtLimitPermission(t *testing.T, e *env) {
	e.reset()
	code, m := e.create(auth.RoleCashier, `{"name":"A","phone":"0912345678","debt_limit":500000}`)
	if code != 403 {
		t.Fatalf("cashier set limit: %d %v", code, m)
	}
	if code, m = e.create(auth.RoleCashier, `{"name":"A","phone":"0912345678","debt_limit":0}`); code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	if code, m = e.create(auth.RoleManager, `{"name":"B","phone":"0912345679","debt_limit":500000}`); code != 201 || m["debt_limit"].(float64) != 500000 {
		t.Fatalf("%d %v", code, m)
	}
	if code, _ = e.create(auth.RoleOwner, `{"name":"C","phone":"0912345670","debt_limit":1}`); code != 201 {
		t.Fatal(code)
	}
	if code, _ = e.do(auth.RoleCashier, http.MethodGet, "/customers", "", ""); code != 200 {
		t.Fatal(code)
	}
}

// AC3
func testPayDebt(t *testing.T, e *env) {
	e.reset()
	id := e.mk("Khách", "0912345678", 1000000)
	if err := e.seedDebt(id, 300000, 300000); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/customers/%d/debt-payments", id)
	pay := func(role auth.Role, body, key string) (int, map[string]any) {
		return e.do(role, http.MethodPost, path, body, key)
	}
	if code, _ := pay(auth.RoleCashier, `{"method":"CASH","amount":1000}`, ""); code != 422 {
		t.Fatalf("missing key %d", code)
	}
	for _, b := range []string{`{"method":"CASH","amount":0}`, `{"method":"CASH","amount":-5}`, `{"method":"DEBT","amount":5}`, `{"method":"CASH"}`} {
		if code, m := pay(auth.RoleCashier, b, uuid.NewString()); code != 422 {
			t.Fatalf("%s: %d %v", b, code, m)
		}
	}
	if code, m := pay(auth.RoleCashier, `{"method":"CASH","amount":300001}`, uuid.NewString()); code != 409 || errCode(m) != "AMOUNT_EXCEEDS_DEBT" {
		t.Fatalf("%d %v", code, m)
	}
	if code, _ := pay(auth.RoleWarehouse, `{"method":"CASH","amount":1}`, uuid.NewString()); code != 403 {
		t.Fatal(code)
	}
	if code, _ := e.do(auth.RoleCashier, http.MethodPost, "/customers/999999/debt-payments", `{"method":"CASH","amount":1}`, uuid.NewString()); code != 404 {
		t.Fatal(code)
	}
	key := uuid.NewString()
	code, m := pay(auth.RoleCashier, `{"method":"BANK_TRANSFER","amount":100000,"note":"CK"}`, key)
	if code != 201 || m["balance_after"].(float64) != 200000 {
		t.Fatalf("%d %v", code, m)
	}
	// replay cùng key: không ghi lần 2
	if code, m = pay(auth.RoleCashier, `{"method":"BANK_TRANSFER","amount":100000,"note":"CK"}`, key); code != 201 {
		t.Fatalf("replay %d %v", code, m)
	}
	if e.balance(id) != 200000 {
		t.Fatalf("balance %d", e.balance(id))
	}
	var n, nullOrder int
	_ = e.app.Pool.QueryRow(context.Background(),
		`SELECT count(*), count(*) FILTER (WHERE order_id IS NULL AND customer_id=$1) FROM payments`, id).Scan(&n, &nullOrder)
	if n != 1 || nullOrder != 1 {
		t.Fatalf("payments %d/%d", n, nullOrder)
	}
	// trả hết
	if code, m = pay(auth.RoleManager, `{"method":"CASH","amount":200000}`, uuid.NewString()); code != 201 || m["balance_after"].(float64) != 0 {
		t.Fatalf("%d %v", code, m)
	}
	if code, m = pay(auth.RoleManager, `{"method":"CASH","amount":1}`, uuid.NewString()); code != 409 {
		t.Fatalf("%d %v", code, m)
	}
	// không có API ghi đè số dư
	if code, _ = e.do(auth.RoleOwner, http.MethodPut, fmt.Sprintf("/customers/%d/debt", id), `{"balance":5}`, ""); code == 200 || code == 201 {
		t.Fatal("balance override must not exist")
	}
}

// AC6
func testPayDebtConcurrent(t *testing.T, e *env) {
	e.reset()
	id := e.mk("Khách", "0912345678", 1000000)
	if err := e.seedDebt(id, 100000, 100000); err != nil {
		t.Fatal(err)
	}
	const workers = 10 // 10 x 30.000 = 300.000 > 100.000 -> tối đa 3 request thành công
	var wg sync.WaitGroup
	codes := make([]int, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = e.do(auth.RoleCashier, http.MethodPost, fmt.Sprintf("/customers/%d/debt-payments", id),
				`{"method":"CASH","amount":30000}`, uuid.NewString())
		}()
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		switch c {
		case 201:
			ok++
		case 409:
		default:
			t.Fatalf("unexpected %v", codes)
		}
	}
	if ok != 3 || e.balance(id) != 10000 {
		t.Fatalf("ok=%d balance=%d codes=%v", ok, e.balance(id), codes)
	}
}

func testConcurrentDebtLimit(t *testing.T, e *env) {
	e.reset()
	id := e.mk("Khách", "0912345678", 100000)
	var wg sync.WaitGroup
	res := make([]error, 8)
	for i := range res {
		wg.Add(1)
		go func() { defer wg.Done(); res[i] = e.seedDebt(id, 30000, 30000) }()
	}
	wg.Wait()
	ok := 0
	for _, err := range res {
		if err == nil {
			ok++
		} else if !errors.Is(err, customer.ErrDebtLimitExceeded) {
			t.Fatal(err)
		}
	}
	if ok != 3 || e.balance(id) != 90000 {
		t.Fatalf("ok=%d balance=%d", ok, e.balance(id))
	}
}

// TestCustomer dùng chung 1 DB (tạo DB + migrate chậm); mỗi subtest reset dữ liệu khách.
func TestCustomer(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct {
		name string
		fn   func(*testing.T, *env)
	}{
		{"CreateAndPhone", testCreateAndPhone},
		{"ListSearch", testListSearch},
		{"DebtLedgerAndLimit", testDebtLedgerAndLimit},
		{"DebtLimitPermission", testDebtLimitPermission},
		{"PayDebt", testPayDebt},
		{"PayDebtConcurrent", testPayDebtConcurrent},
		{"ConcurrentDebtLimit", testConcurrentDebtLimit},
	} {
		t.Run(c.name, func(t *testing.T) { e.t = t; c.fn(t, e) })
	}
}

func (e *env) reset() {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(),
		`TRUNCATE customer_debt_ledger, payments, customers RESTART IDENTITY CASCADE`); err != nil {
		e.t.Fatal(err)
	}
}
