package supplier_test

import (
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// GET /suppliers: limit/cursor phân trang theo (tên, id); không gửi → toàn bộ như cũ.
func TestSupplierListCursorPaging(t *testing.T) {
	e := newEnv(t)
	for _, n := range []string{"NCC A", "NCC B", "NCC C", "NCC D", "NCC E"} {
		e.exec(`INSERT INTO suppliers(name) VALUES ($1)`, n)
	}
	c, m := e.call(auth.RoleOwner, "GET", "/suppliers", "")
	if c != 200 || len(m["items"].([]any)) != 5 || m["next_cursor"] != nil {
		t.Fatalf("legacy %d %v", c, m)
	}
	var got []string
	path := "/suppliers?limit=2"
	for i := 0; i < 10; i++ {
		c, m := e.call(auth.RoleOwner, "GET", path, "")
		if c != 200 {
			t.Fatalf("page %d %v", c, m)
		}
		for _, it := range m["items"].([]any) {
			got = append(got, it.(map[string]any)["name"].(string))
		}
		nc, _ := m["next_cursor"].(string)
		if nc == "" {
			break
		}
		path = "/suppliers?limit=2&cursor=" + nc
	}
	want := []string{"NCC A", "NCC B", "NCC C", "NCC D", "NCC E"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order %v", got)
		}
	}
	if c, _ := e.call(auth.RoleOwner, "GET", "/suppliers?limit=0", ""); c != 422 {
		t.Fatalf("limit 0: %d", c)
	}
}
