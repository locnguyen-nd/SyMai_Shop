package customer_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// GET /customers phân trang theo cursor (next_cursor) theo thứ tự (tên, id), không trùng/sót.
func TestListCursorPaging(t *testing.T) {
	e := newEnv(t)
	e.reset()
	names := []string{"An", "Bình", "Chi", "Dung", "Em"}
	for i, n := range names {
		e.mk(n, fmt.Sprintf("09123456%02d", i), 0)
	}
	var got []string
	path := "/customers?limit=2"
	for pages := 0; pages < 10; pages++ {
		code, m := e.do(auth.RoleStaff, http.MethodGet, path, "", "")
		if code != 200 {
			t.Fatalf("%d %v", code, m)
		}
		for _, it := range m["items"].([]any) {
			got = append(got, it.(map[string]any)["name"].(string))
		}
		nc, _ := m["next_cursor"].(string)
		if nc == "" {
			break
		}
		path = "/customers?limit=2&cursor=" + nc
	}
	if len(got) != len(names) {
		t.Fatalf("got %v", got)
	}
	for i := range names {
		if got[i] != names[i] {
			t.Fatalf("order: %v", got)
		}
	}
	if code, _ := e.do(auth.RoleStaff, http.MethodGet, "/customers?cursor=abc", "", ""); code != 422 {
		t.Fatalf("bad cursor: %d", code)
	}
}
