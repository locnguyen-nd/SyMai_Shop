package inventory_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// walk đi hết các trang của path (đã có ?limit=...), trả mọi item theo thứ tự; kiểm tra cursor kết thúc.
func (e *env) walk(role auth.Role, path string) []map[string]any {
	e.t.Helper()
	var all []map[string]any
	cur := path
	for i := 0; i < 50; i++ {
		code, m := e.callH(role, http.MethodGet, cur, "")
		if code != 200 {
			e.t.Fatalf("%s: %d %v", cur, code, m)
		}
		for _, it := range m["items"].([]any) {
			all = append(all, it.(map[string]any))
		}
		nc, _ := m["next_cursor"].(string)
		if nc == "" {
			return all
		}
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		cur = path + sep + "cursor=" + nc
	}
	e.t.Fatalf("paging did not terminate: %s", path)
	return nil
}

// GET /inventory/batches: có limit → {items,next_cursor}, giữ thứ tự FEFO, không trùng/sót; không limit → như cũ.
func TestBatchesCursorPaging(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("PGB", true, 0)
	q := e.seedProduct("PGB2", true, 0)
	for i, d := range []int{50, 10, 30} {
		e.batch(p, fmt.Sprintf("P%d", i), d, 5)
	}
	e.batch(q, "Q0", 20, 5)
	e.batch(q, "Q1", 40, 5)

	_, full := e.callH(auth.RoleOwner, http.MethodGet, "/inventory/batches", "")
	want := full["items"].([]any)
	if len(want) != 5 {
		t.Fatalf("legacy: %d", len(want))
	}
	got := e.walk(auth.RoleOwner, "/inventory/batches?limit=2")
	if len(got) != 5 {
		t.Fatalf("paged: %d", len(got))
	}
	for i := range got {
		if num(got[i], "id") != num(want[i].(map[string]any), "id") {
			t.Fatalf("order mismatch at %d: %v vs %v", i, got[i], want[i])
		}
	}
	if code, _ := e.callH(auth.RoleOwner, http.MethodGet, "/inventory/batches?limit=201", ""); code != 422 {
		t.Fatalf("limit too big: %d", code)
	}
}

// GET /inventory/stocktakes và /variance: limit/cursor, summary vẫn là toàn phiên.
func TestStocktakeListAndVariancePaging(t *testing.T) {
	e := newEnv(t)
	var brands []int64
	for i := 0; i < 3; i++ {
		b := e.brand(fmt.Sprintf("PG%d", i))
		brands = append(brands, b)
		pr := e.seedProduct(fmt.Sprintf("PGS%d", i), true, 0)
		e.setBrand(pr, b)
		e.batch(pr, "L1", 30, 4)
		e.batch(pr, "L2", 60, 6)
		if code, r := e.callH(auth.RoleStaff, http.MethodPost, "/inventory/stocktakes", fmt.Sprintf(`{"name":"K%d","scope":{"brand_ids":[%d]}}`, i, b)); code != 201 {
			t.Fatalf("create: %d %v", code, r)
		}
	}
	all := e.walk(auth.RoleStaff, "/inventory/stocktakes?limit=2")
	if len(all) != 3 || num(all[0], "id") <= num(all[2], "id") {
		t.Fatalf("stocktakes paging: %v", all)
	}
	_, legacy := e.callH(auth.RoleStaff, http.MethodGet, "/inventory/stocktakes", "")
	if len(legacy["items"].([]any)) != 3 {
		t.Fatalf("legacy list: %v", legacy)
	}
	if code, _ := e.callH(auth.RoleStaff, http.MethodGet, "/inventory/stocktakes?limit=0", ""); code != 422 {
		t.Fatalf("limit 0: %d", code)
	}

	// Phiên phạm vi tất cả sau khi hủy các phiên cũ: 6 lô.
	for _, s := range all {
		if code, r := e.callH(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/inventory/stocktakes/%d/cancel", num(s, "id")), ""); code != 200 {
			t.Fatalf("cancel: %d %v", code, r)
		}
	}
	code, st := e.callH(auth.RoleStaff, http.MethodPost, "/inventory/stocktakes", `{"name":"All","scope":{"all":true}}`)
	if code != 201 {
		t.Fatalf("create all: %d %v", code, st)
	}
	path := fmt.Sprintf("/inventory/stocktakes/%d/variance", num(st, "id"))
	code, whole := e.callH(auth.RoleOwner, http.MethodGet, path, "")
	if code != 200 || len(whole["items"].([]any)) != 6 {
		t.Fatalf("variance whole: %d %v", code, whole)
	}
	if _, has := whole["next_cursor"]; has {
		t.Fatalf("unpaged variance must not carry next_cursor: %v", whole)
	}
	code, first := e.callH(auth.RoleOwner, http.MethodGet, path+"?limit=4", "")
	if code != 200 || len(first["items"].([]any)) != 4 || first["next_cursor"] != "4" {
		t.Fatalf("first page: %d %v", code, first)
	}
	if num(first["summary"].(map[string]any), "lines") != 6 {
		t.Fatalf("summary must cover whole session: %v", first["summary"])
	}
	got := e.walk(auth.RoleOwner, path+"?limit=4&filter=uncounted")
	if len(got) != 6 {
		t.Fatalf("variance paged: %d", len(got))
	}
}
