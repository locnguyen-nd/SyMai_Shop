package store_test

import (
	"context"
	"fmt"
	"testing"
)

func TestStoreOrder_EinvoiceRequest(t *testing.T) {
	e := newEnv(t)
	p := e.seed("einv1", 50)
	phone := nextPhone()
	body := func(extra string) string {
		return fmt.Sprintf(`{"turnstile_token":"x","name":"Lan","phone":%q,"fulfillment":"PICKUP","payment_method":"COD","items":[{"unit_id":%d,"qty":1}],"einvoice":%s}`, phone, p.lon, extra)
	}
	// MST sai → 422
	if code, m := e.order(body(`{"wanted":true,"buyer_name":"Cty A","tax_code":"123"}`), "10.1.1.1"); code != 422 {
		t.Fatalf("bad tax code: %d %v", code, m)
	}
	code, m := e.order(body(`{"wanted":true,"buyer_name":"Cty A","tax_code":"0312345678","address":"HCM","email":"a@b.vn"}`), "10.1.1.2")
	if code != 201 {
		t.Fatalf("create: %d %v", code, m)
	}
	oc := m["code"].(string)
	var wanted bool
	var name string
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT einvoice_wanted, einvoice_buyer->>'tax_code' FROM orders WHERE code=$1`, oc).Scan(&wanted, &name); err != nil || !wanted || name != "0312345678" {
		t.Fatalf("saved: %v %v %q", err, wanted, name)
	}
	// tra cứu: chưa có hóa đơn → einvoice null, requested true
	last4 := phone[len(phone)-4:]
	code, lm, _ := e.getJSON("/store/orders/lookup?code=" + oc + "&phone_last4=" + last4)
	if code != 200 || lm["einvoice_requested"] != true || lm["einvoice"] != nil {
		t.Fatalf("lookup before: %d %v", code, lm)
	}
	e.exec(`INSERT INTO einvoices (order_id, kind, status, provider, reference_code, series, invoice_no, lookup_url, total_amount)
	        SELECT id,'ISSUE','ISSUED','mock',code,'C27TYY','12',$2,total FROM orders WHERE code=$1`, oc, "https://tracuu.test/x")
	_, lm, _ = e.getJSON("/store/orders/lookup?code=" + oc + "&phone_last4=" + last4)
	ev, _ := lm["einvoice"].(map[string]any)
	if ev == nil || ev["status"] != "ISSUED" || ev["invoice_no"] != "12" || ev["lookup_url"] != "https://tracuu.test/x" {
		t.Fatalf("lookup after: %v", lm)
	}
}
