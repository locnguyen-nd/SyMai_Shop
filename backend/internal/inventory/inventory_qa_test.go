package inventory_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// QA bổ sung: nhập hàng và kiểm kê đồng thời trên cùng lô -> bất bội Σ movements = qty_on_hand,
// product_stock = Σ lô, không deadlock; unit_cost trong alerts chỉ OWNER/MANAGER.
func TestQA_ConcurrentReceiptAndAdjustmentSameBatch(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("SKUQA", true, 0)
	exp := ds(today().AddDate(1, 0, 0))
	r := e.receiptAndComplete(fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":10,"unit_cost":1000,"batch_code":"Q","expiry_date":%q}]}`, p.baseUnit, exp))
	bid := num(r["items"].([]any)[0].(map[string]any), "batch_id")

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			e.receiptAndComplete(fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"unit_cost":1000,"batch_code":"Q","expiry_date":%q}]}`, p.baseUnit, exp))
		}()
		go func(i int) {
			defer wg.Done()
			code, a := e.call(auth.RoleOwner, http.MethodPost, "/inventory/adjustments",
				fmt.Sprintf(`{"kind":"STOCKTAKE","reason":"qa","items":[{"batch_id":%d,"actual_qty":%d}]}`, bid, 5+i))
			if code != 201 {
				t.Errorf("create adj %d", code)
				return
			}
			if code, _ = e.call(auth.RoleOwner, http.MethodPost, fmt.Sprintf("/inventory/adjustments/%d/complete", num(a, "id")), ""); code != 200 {
				t.Errorf("complete adj %d", code)
			}
		}(i)
	}
	wg.Wait()
	e.invariants()
}

func TestQA_AlertsUnitCostByRole(t *testing.T) {
	e := newEnv(t)
	p := e.seedProduct("SKUQB", true, 0)
	e.receiptAndComplete(fmt.Sprintf(`{"items":[{"unit_id":%d,"qty":1,"unit_cost":1000,"batch_code":"E","expiry_date":%q}]}`, p.baseUnit, ds(today().AddDate(0, 0, 10))))
	for role, want := range map[auth.Role]bool{auth.RoleOwner: true, auth.RoleManager: true, auth.RoleCashier: false, auth.RoleWarehouse: false} {
		code, r := e.call(role, http.MethodGet, "/inventory/alerts", "")
		if code != 200 {
			t.Fatalf("%s %d", role, code)
		}
		items := r["near_expiry"].([]any)
		if len(items) != 1 {
			t.Fatalf("%s: %v", role, items)
		}
		if _, has := items[0].(map[string]any)["unit_cost"]; has != want {
			t.Errorf("%s: unit_cost present=%v want %v", role, has, want)
		}
	}
}
