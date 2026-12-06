package customer_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// AC1: nhiều định dạng SĐT qua API đều chuẩn hóa về 84xxxxxxxxx; định dạng sai -> 422.
func TestCustomerPhoneFormatsAPI(t *testing.T) {
	e := newEnv(t)
	for i, in := range []string{"0912345671", "+84912345672", "84 912 345 673", "091.234.5674", "+84-912-345-675", "0 912 345 676"} {
		code, m := e.create(auth.RoleStaff, fmt.Sprintf(`{"name":"K%d","phone":%q}`, i, in))
		want := fmt.Sprintf("8491234567%d", i+1)
		if code != 201 || m["phone"] != want {
			t.Errorf("%q -> %d %v want %s", in, code, m["phone"], want)
		}
	}
	for _, in := range []string{"0212345678", "091234567", "+1 912 345 678", "09123456789", "abcdefghij", ""} {
		if code, m := e.create(auth.RoleStaff, fmt.Sprintf(`{"name":"X","phone":%q}`, in)); code != 422 {
			t.Errorf("%q: %d %v", in, code, m)
		}
	}
}

// AC5 (v0.5): STAFF được dùng mọi endpoint khách (không 403); chưa đăng nhập 401.
func TestCustomerStaffAllowedAnonDenied(t *testing.T) {
	e := newEnv(t)
	id := e.mk("Khách", "0912345678", 0)
	for _, c := range []struct{ m, p, b string }{
		{"GET", "/customers", ""},
		{"POST", "/customers", `{"name":"A","phone":"0912345679"}`},
		{"GET", fmt.Sprintf("/customers/%d/debt", id), ""},
		{"POST", fmt.Sprintf("/customers/%d/debt-payments", id), `{"method":"CASH","amount":1}`},
	} {
		if code, _ := e.do(auth.RoleStaff, c.m, c.p, c.b, uuid.NewString()); code == 403 || code == 401 {
			t.Errorf("staff %s %s: %d", c.m, c.p, code)
		}
		if code, _ := e.do("", c.m, c.p, c.b, uuid.NewString()); code != 401 {
			t.Errorf("anon %s %s: %d", c.m, c.p, code)
		}
	}
}

// AC3 + AC6: cùng Idempotency-Key gửi đồng thời -> chỉ ghi 1 lần; khác body cùng key không ghi thêm.
func TestCustomerPayIdempotentConcurrent(t *testing.T) {
	e := newEnv(t)
	id := e.mk("Khách", "0912345678", 1000000)
	if err := e.seedDebt(id, 500000, 500000); err != nil {
		t.Fatal(err)
	}
	key := uuid.NewString()
	path := fmt.Sprintf("/customers/%d/debt-payments", id)
	var wg sync.WaitGroup
	codes := make([]int, 8)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = e.do(auth.RoleStaff, http.MethodPost, path, `{"method":"CASH","amount":100000}`, key)
		}()
	}
	wg.Wait()
	if b := e.balance(id); b != 400000 {
		t.Fatalf("balance=%d codes=%v (want debited once)", b, codes)
	}
	if code, _ := e.do(auth.RoleStaff, http.MethodPost, path, `{"method":"CASH","amount":200000}`, key); code == 201 && e.balance(id) != 400000 {
		t.Fatalf("same key different body re-applied: %d", e.balance(id))
	}
}
