package supplier_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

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

func (e *env) call(role auth.Role, method, path, body string, hdr ...string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tok[role])
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) q1(sql string, args ...any) int64 {
	e.t.Helper()
	var v int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func (e *env) seedDebt() int64 {
	e.t.Helper()
	sid := e.q1(`INSERT INTO suppliers(name) VALUES ('NCC A') RETURNING id`)
	e.exec(`INSERT INTO supplier_debt_ledger(supplier_id,type,amount,created_at) VALUES
	  ($1,'OPENING',1000000, now() - interval '90 days'),
	  ($1,'ADJUST',500000, now() - interval '40 days'),
	  ($1,'ADJUST',200000, now())`, sid)
	return sid
}

func TestSupplierDebtAndPayment(t *testing.T) {
	e := newEnv(t)
	sid := e.seedDebt()
	path := fmt.Sprintf("/suppliers/%d", sid)

	code, d := e.call(auth.RoleOwner, http.MethodGet, path+"/debt", "")
	if code != 200 || int64(d["balance"].(float64)) != 1700000 {
		t.Fatalf("debt: %d %v", code, d)
	}
	ag := d["aging"].(map[string]any)
	if ag["over_60"].(float64) != 1000000 || ag["d31_60"].(float64) != 500000 || ag["d0_30"].(float64) != 200000 {
		t.Fatalf("aging: %v", ag)
	}
	if code, _ := e.call(auth.RoleStaff, http.MethodGet, path+"/debt", ""); code != 403 {
		t.Fatalf("staff debt: %d", code)
	}

	k := uuid.NewString()
	body := `{"method":"CASH","amount":1000000,"note":"tra dot 1"}`
	if code, _ := e.call(auth.RoleOwner, http.MethodPost, path+"/payments", body); code != 422 {
		t.Fatalf("no key: %d", code)
	}
	if code, r := e.call(auth.RoleOwner, http.MethodPost, path+"/payments", body, "Idempotency-Key", k); code != 201 || r["balance_after"].(float64) != 700000 {
		t.Fatalf("pay: %d %v", code, r)
	}
	if code, _ := e.call(auth.RoleOwner, http.MethodPost, path+"/payments", body, "Idempotency-Key", k); code != 201 { // phát lại
		t.Fatalf("replay: %d", code)
	}
	if n := e.q1(`SELECT count(*) FROM supplier_payments`); n != 1 {
		t.Fatalf("payments=%d", n)
	}
	// FIFO: khoản cũ nhất được trừ trước.
	_, d = e.call(auth.RoleOwner, http.MethodGet, path+"/debt", "")
	ag = d["aging"].(map[string]any)
	if ag["over_60"].(float64) != 0 || ag["d31_60"].(float64) != 500000 || ag["d0_30"].(float64) != 200000 {
		t.Fatalf("aging after pay: %v", ag)
	}
	if n := e.q1(`SELECT count(*) FROM v_cashbook WHERE source='SUPPLIER_PAYMENT'`); n != 1 {
		t.Fatalf("cashbook rows=%d", n)
	}
	if code, r := e.call(auth.RoleOwner, http.MethodPost, path+"/payments", `{"method":"BANK_TRANSFER","amount":700001}`, "Idempotency-Key", uuid.NewString()); code != 422 || r["code"] != "AMOUNT_EXCEEDS_DEBT" {
		t.Fatalf("exceed: %d %v", code, r)
	}
	if code, _ := e.call(auth.RoleOwner, http.MethodPost, path+"/payments", `{"method":"DEBT","amount":10}`, "Idempotency-Key", uuid.NewString()); code != 422 {
		t.Fatalf("bad method: %d", code)
	}
	if code, _ := e.call(auth.RoleOwner, http.MethodGet, "/suppliers/9999/debt", ""); code != 404 {
		t.Fatalf("404: %d", code)
	}
}

func TestSupplierConcurrentPayments(t *testing.T) {
	e := newEnv(t)
	sid := e.seedDebt() // 1.700.000
	var wg sync.WaitGroup
	codes := make([]int, 5)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], _ = e.call(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/suppliers/%d/payments", sid),
				`{"method":"CASH","amount":400000}`, "Idempotency-Key", uuid.NewString())
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		if c == 201 {
			ok++
		} else if c != 422 {
			t.Fatalf("unexpected %d", c)
		}
	}
	if ok != 4 {
		t.Fatalf("ok=%d want 4", ok)
	}
	if n := e.q1(`SELECT SUM(amount) FROM supplier_debt_ledger WHERE supplier_id=$1`, sid); n != 100000 {
		t.Fatalf("balance=%d", n)
	}
}
