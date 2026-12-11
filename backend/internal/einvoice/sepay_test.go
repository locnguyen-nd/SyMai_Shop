package einvoice

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeSePay struct {
	t         *testing.T
	tokens    int32
	creates   []map[string]any
	issues    int32
	draft     bool // create trả hóa đơn nháp -> cần issue
	createErr int
	errBody   string
	checks    map[string]int
}

func (f *fakeSePay) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/token", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&f.tokens, 1)
		u, p, ok := r.BasicAuth()
		if !ok || u != "cid" || p != "sec" {
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"access_token":"tok","token_type":"Bearer","expires_in":86400}}`))
	})
	mux.HandleFunc("/v1/invoices/create", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		f.creates = append(f.creates, m)
		if f.createErr != 0 {
			w.WriteHeader(f.createErr)
			_, _ = w.Write([]byte(f.errBody))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"tracking_code":"T1","tracking_url":"x"}}`))
	})
	mux.HandleFunc("/v1/invoices/create/check/T1", func(w http.ResponseWriter, r *http.Request) {
		f.checks["create"]++
		if f.draft {
			_, _ = w.Write([]byte(`{"success":true,"data":{"status":"Success","invoice":{"status":"draft","invoice_number":""}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"status":"Success","invoice":{"status":"issued","invoice_number":"589","invoice_series":"C26MAA","pdf_url":"http://p/1.pdf"}}}`))
	})
	mux.HandleFunc("/v1/invoices/issue", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&f.issues, 1)
		_, _ = w.Write([]byte(`{"success":true,"data":{"tracking_code":"I1"}}`))
	})
	mux.HandleFunc("/v1/invoices/issue/check/I1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":{"status":"Success","invoice":{"status":"issued","invoice_number":590,"pdf_url":"http://p/2.pdf"}}}`))
	})
	mux.HandleFunc("/v1/usage", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"quota_remaining":"534"}}`))
	})
	return mux
}

func newFake(t *testing.T) (*fakeSePay, *SePay) {
	f := &fakeSePay{t: t, checks: map[string]int{}}
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	p := &SePay{BaseURL: srv.URL, ClientID: "cid", ClientSecret: "sec", AccountID: "acc", TemplateCode: "2", Series: "C25MAA",
		Now: func() time.Time { return time.Date(2027, 1, 10, 9, 0, 0, 0, vn) }}
	return f, p
}

func sampleReq() SubmitReq {
	return SubmitReq{Kind: KindIssue, Reference: "SM2701100001", Total: 49000, PaymentMethod: "TM",
		Lines: []Line{{Code: "A", Name: "Sữa", Unit: "Lon", Qty: 2, UnitPrice: 25000, Discount: 1000, Amount: 49000}, {Code: "G", Name: "Quà", Unit: "Cái", Qty: 1, Promo: true}}}
}

func TestSePay_IssueDirect(t *testing.T) {
	f, p := newFake(t)
	ctx := context.Background()
	h, err := p.Submit(ctx, sampleReq())
	if err != nil || h.Tracking != "T1" || h.Stage != "create" {
		t.Fatalf("submit %v %v", h, err)
	}
	c := f.creates[0]
	if c["invoice_series"] != "C27MAA" { // đổi theo năm 2027
		t.Fatalf("series %v", c["invoice_series"])
	}
	if c["is_draft"] != false || c["total_amount"].(float64) != 49000 || c["template_code"] != "2" || c["issued_date"] != "2027-01-10 09:00:00" {
		t.Fatalf("body %v", c)
	}
	if b := c["buyer"].(map[string]any); b["name"] != ConsumerName {
		t.Fatalf("buyer %v", b)
	}
	items := c["items"].([]any)
	if items[1].(map[string]any)["line_type"].(float64) != 2 || items[0].(map[string]any)["discount_amount"].(float64) != 1000 {
		t.Fatalf("items %v", items)
	}
	res, err := p.Check(ctx, &h, sampleReq())
	if err != nil || !res.Done || res.Failed || res.InvoiceNo != "589" || res.Series != "C26MAA" {
		t.Fatalf("check %+v %v", res, err)
	}
	if atomic.LoadInt32(&f.tokens) != 1 {
		t.Fatalf("token cached: %d", f.tokens)
	}
}

func TestSePay_DraftThenIssue(t *testing.T) {
	f, p := newFake(t)
	f.draft = true
	ctx := context.Background()
	h, _ := p.Submit(ctx, sampleReq())
	res, err := p.Check(ctx, &h, sampleReq())
	if err != nil || res.Done || h.Stage != "issue" || h.Tracking != "I1" || f.issues != 1 {
		t.Fatalf("expected issue stage: %+v %+v %v", res, h, err)
	}
	res, err = p.Check(ctx, &h, sampleReq())
	if err != nil || !res.Done || res.InvoiceNo != "590" {
		t.Fatalf("issue check %+v %v", res, err)
	}
}

func TestSePay_Errors(t *testing.T) {
	f, p := newFake(t)
	ctx := context.Background()
	cases := []struct {
		status int
		body   string
		dup    bool
		code   string
		perm   bool
	}{
		{409, `{"success":false,"error":{"code":"EINVOICE_DOCUMENT_EXISTED","message":"x"}}`, true, "", false},
		{500, `{"success":false,"error":{"code":"QUOTA_HAS_BEEN_USERD_UP","message":"hết gói"}}`, false, CodeQuota, true},
		{422, `{"success":false,"error":{"code":"REGISTRATION_NOT_TAX_APPROVED","message":"chưa duyệt"}}`, false, CodeNotRegistered, true},
		{400, `{"success":false,"error":{"code":"ISSUED_DATE_INVALID","message":"ngày"}}`, false, "ISSUED_DATE_INVALID", true},
		{502, `bad gateway`, false, CodeNetwork, false},
	}
	for _, c := range cases {
		f.createErr, f.errBody = c.status, c.body
		_, err := p.Submit(ctx, sampleReq())
		if c.dup {
			if err != ErrDuplicate {
				t.Fatalf("%d: want duplicate, got %v", c.status, err)
			}
			continue
		}
		pe, ok := err.(*ProviderError)
		if !ok || pe.Code != c.code || pe.Permanent != c.perm {
			t.Fatalf("%d: got %#v", c.status, err)
		}
	}
}

func TestSePay_AuthFailureAndQuota(t *testing.T) {
	_, p := newFake(t)
	q, err := p.Quota(context.Background())
	if err != nil || q != 534 {
		t.Fatalf("quota %d %v", q, err)
	}
	p.ClientSecret = "wrong"
	p.token = ""
	_, err = p.Submit(context.Background(), sampleReq())
	if pe, ok := err.(*ProviderError); !ok || pe.Code != CodeAuth || !pe.Permanent {
		t.Fatalf("auth err %#v", err)
	}
	if !strings.HasPrefix(p.seriesNow(), "C27") {
		t.Fatal("series year")
	}
}

func TestAllocate(t *testing.T) {
	lines := []Line{{Qty: 1, UnitPrice: 10000, Amount: 10000}, {Qty: 1, UnitPrice: 20000, Amount: 20000}, {Promo: true, Qty: 1}}
	if err := allocate(lines, 29000); err != nil { // giảm cấp đơn 1000
		t.Fatal(err)
	}
	if sumLines(lines) != 29000 {
		t.Fatalf("sum %d", sumLines(lines))
	}
	if lines[2].Discount != 0 || lines[2].Amount != 0 {
		t.Fatal("promo line must stay 0")
	}
	if err := allocate([]Line{{Amount: 100}}, 200); err == nil {
		t.Fatal("expected mismatch when target > sum")
	}
	odd := []Line{{Qty: 1, UnitPrice: 3333, Amount: 3333}, {Qty: 1, UnitPrice: 3333, Amount: 3333}, {Qty: 1, UnitPrice: 3334, Amount: 3334}}
	if err := allocate(odd, 9000); err != nil || sumLines(odd) != 9000 {
		t.Fatalf("odd %v sum %d", err, sumLines(odd))
	}
}
