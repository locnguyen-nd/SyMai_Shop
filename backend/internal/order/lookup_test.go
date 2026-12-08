package order_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// GET /orders/lookup không bị /orders/{id} nuốt; Order trả returned_qty theo dòng.
func TestOrdersLookup_AndReturnedQty(t *testing.T) {
	e := newEnv(t)
	oid, item, _, _, _ := e.sellSplit("LK1", cash)
	if code, m := e.ret(auth.RoleStaff, oid, "lk", retBody(item, 2, "CASH", `,"reason":"x"`)); code != 201 {
		t.Fatalf("return %d %v", code, m)
	}
	var orderCode string
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT code FROM orders WHERE id=$1`, oid).Scan(&orderCode); err != nil {
		t.Fatal(err)
	}
	lookup := func(qs string) (int, []map[string]any) {
		req := httptest.NewRequest(http.MethodGet, "/v1/orders/lookup"+qs, nil)
		req.Header.Set("Authorization", "Bearer "+e.tok[auth.RoleStaff])
		rec := httptest.NewRecorder()
		e.app.Router.ServeHTTP(rec, req)
		var out []map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	c, out := lookup("?q=" + orderCode)
	if c != 200 || len(out) != 1 {
		t.Fatalf("lookup q: %d %v", c, out)
	}
	it := out[0]["items"].([]any)[0].(map[string]any)
	if it["returned_qty"].(float64) != 2 {
		t.Fatalf("returned_qty=%v", it["returned_qty"])
	}
	if c, _ := lookup(""); c != 422 {
		t.Fatalf("no criteria: %d", c)
	}
	if c, _ := lookup("?date=bad"); c != 422 {
		t.Fatalf("bad date: %d", c)
	}
	if c, out := lookup("?q=%25"); c != 200 || len(out) != 0 {
		t.Fatalf("escape: %d %d", c, len(out))
	}
	c2, d := e.call(auth.RoleStaff, "GET", fmt.Sprintf("/orders/%d", oid), "")
	if c2 != 200 || d["items"].([]any)[0].(map[string]any)["returned_qty"].(float64) != 2 {
		t.Fatalf("get detail %d %v", c2, d)
	}
}
