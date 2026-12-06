package bank_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/testutil"
)

func TestWebhookHMACOnly(t *testing.T) {
	t.Setenv("SEPAY_API_KEY", "")
	t.Setenv("SEPAY_HMAC_SECRET", "topsecret")
	e3 := newEnvKeepEnv(t)
	body := `{"id":5,"transactionDate":"2026-12-06 14:02:37","content":"x","transferType":"in","transferAmount":1000}`
	post := func(sig string) int {
		req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/bank/sepay", strings.NewReader(body))
		if sig != "" {
			req.Header.Set("X-Signature", sig)
		}
		rec := httptest.NewRecorder()
		e3.app.Router.ServeHTTP(rec, req)
		return rec.Code
	}
	m := hmac.New(sha256.New, []byte("topsecret"))
	m.Write([]byte(body))
	good := "sha256=" + hex.EncodeToString(m.Sum(nil))
	if c := post(""); c != 401 {
		t.Errorf("missing sig => %d", c)
	}
	if c := post("sha256=deadbeef"); c != 401 {
		t.Errorf("bad sig => %d", c)
	}
	if n := e3.count(`SELECT count(*) FROM bank_transactions`); n != 0 {
		t.Fatalf("bad signature stored %d rows", n)
	}
	if c := post(good); c != 200 {
		t.Errorf("good sig => %d", c)
	}
}

// newEnvKeepEnv dựng app với env hiện tại (không đặt SEPAY_API_KEY).
func newEnvKeepEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, app: testutil.NewApp(t)}
	if err := e.app.Pool.QueryRow(context.Background(),
		`INSERT INTO users (username, full_name, password_hash, role) VALUES ('cashier','c','x','CASHIER') RETURNING id`).Scan(&e.user); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestWebhookNotConfiguredFailsClosed(t *testing.T) {
	t.Setenv("SEPAY_API_KEY", "")
	t.Setenv("SEPAY_HMAC_SECRET", "")
	e := newEnvKeepEnv(t)
	if c, _ := e.hook("Apikey anything", `{"id":1,"transactionDate":"2026-12-06 14:02:37","content":"x","transferType":"in","transferAmount":1}`); c != 503 {
		t.Fatalf("unconfigured => %d want 503", c)
	}
}

func TestWebhookInvalidAmounts(t *testing.T) {
	e := newEnv(t)
	e.order("SM2612060050", 10000)
	for i, amt := range []string{"0", "-5000", `"abc"`} {
		body := fmt.Sprintf(`{"id":%d,"transactionDate":"2026-12-06 14:02:37","content":"SM2612060050","transferType":"in","transferAmount":%s}`, 100+i, amt)
		c, _ := e.hook("Apikey "+apiKey, body)
		if c < 400 || c >= 500 {
			t.Errorf("amount %s => %d want 4xx", amt, c)
		}
	}
	if n := e.count(`SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments=%d want 0", n)
	}
	if paid, st, _ := e.orderState("SM2612060050"); paid != 0 || st != "UNPAID" {
		t.Fatalf("order changed: %d %s", paid, st)
	}
}

func TestWebhookNoOrderCodeInContent(t *testing.T) {
	e := newEnv(t)
	e.order("SM2612060060", 10000)
	for i, c := range []string{"", "chuyen tien an trua", "SM123", "ABC2612060060"} {
		if code, _ := e.send(200+i, c, 10000); code != 200 {
			t.Fatalf("content %q => %d", c, code)
		}
	}
	if n := e.count(`SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments=%d want 0", n)
	}
	if n := e.count(`SELECT count(*) FROM bank_transactions WHERE matched_order_id IS NULL`); n != 4 {
		t.Fatalf("unmatched=%d want 4", n)
	}
	if paid, _, _ := e.orderState("SM2612060060"); paid != 0 {
		t.Fatalf("paid=%d", paid)
	}
}

func TestWebhookConcurrentDistinctTxnSameOrder(t *testing.T) {
	e := newEnv(t)
	e.order("SM2612060070", 100000)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if c, b := e.send(5000+i, "SM2612060070", 5000); c != 200 {
				t.Errorf("code %d %s", c, b)
			}
		}(i)
	}
	wg.Wait()
	if paid, st, _ := e.orderState("SM2612060070"); paid != 100000 || st != "PAID" {
		t.Fatalf("paid=%d %s want 100000 PAID", paid, st)
	}
	if n := e.count(`SELECT count(*) FROM payments`); n != 20 {
		t.Fatalf("payments=%d want 20", n)
	}
}

func TestPaidOrderOverpaymentNote(t *testing.T) {
	e := newEnv(t)
	e.order("SM2612060080", 20000)
	e.send(300, "SM2612060080", 20000)
	e.send(301, "SM2612060080", 5000) // đơn đã PAID, thừa toàn bộ
	paid, st, note := e.orderState("SM2612060080")
	if paid != 25000 || st != "PAID" || !strings.Contains(note, "thừa 5000") {
		t.Fatalf("%d %s %q", paid, st, note)
	}
}
