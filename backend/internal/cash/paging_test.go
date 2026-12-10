package cash_test

import (
	"fmt"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// GET /cash/entries: không limit/cursor → mảng như cũ; có limit → {items,next_cursor}, không trùng/sót.
func TestEntriesCursorPaging(t *testing.T) {
	e := newEnv(t)
	body := fmt.Sprintf(`{"direction":"OUT","category_id":%d,"amount":1000,"account":"BANK"}`, e.cat("Tiền điện"))
	for i := 0; i < 5; i++ {
		if c, m := e.post("/cash/entries", body); c != 201 {
			t.Fatalf("create %d %v", c, m)
		}
	}
	c, v := e.call(auth.RoleOwner, "GET", "/cash/entries", "")
	if arr, ok := v.([]any); c != 200 || !ok || len(arr) != 5 {
		t.Fatalf("legacy array: %d %v", c, v)
	}
	seen := map[float64]bool{}
	var last float64 = 1 << 60
	path := "/cash/entries?limit=2"
	pages := 0
	for {
		c, v := e.call(auth.RoleOwner, "GET", path, "")
		m, ok := v.(map[string]any)
		if c != 200 || !ok {
			t.Fatalf("page %d %v", c, v)
		}
		pages++
		for _, it := range m["items"].([]any) {
			id := it.(map[string]any)["id"].(float64)
			if seen[id] || id >= last {
				t.Fatalf("dup/order id=%v last=%v", id, last)
			}
			seen[id], last = true, id
		}
		nc, _ := m["next_cursor"].(string)
		if nc == "" {
			break
		}
		path = "/cash/entries?limit=2&cursor=" + nc
	}
	if len(seen) != 5 || pages != 3 {
		t.Fatalf("seen=%d pages=%d", len(seen), pages)
	}
	if c, _ := e.call(auth.RoleOwner, "GET", "/cash/entries?limit=500", ""); c != 422 {
		t.Fatalf("limit too big: %d", c)
	}
}
