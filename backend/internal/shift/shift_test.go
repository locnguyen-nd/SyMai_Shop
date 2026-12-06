package shift_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
	"github.com/symaishop/symaishop/internal/shift"
)

type env struct {
	t     *testing.T
	app   *testutil.App
	tok   map[string]string
	uid   map[string]int64
	owner string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, app: testutil.NewApp(t), tok: map[string]string{}, uid: map[string]int64{}}
	for _, u := range []struct {
		name string
		role auth.Role
	}{{"owner", auth.RoleOwner}, {"staff1", auth.RoleStaff}, {"staff2", auth.RoleStaff}} {
		var id int64
		if err := e.app.Pool.QueryRow(context.Background(),
			`INSERT INTO users (username, full_name, password_hash, role) VALUES ($1,$3,'x',$2::user_role) RETURNING id`,
			u.name, string(u.role), u.name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		tok, _, err := e.app.Tokens.Issue(id, u.role, "s-"+u.name)
		if err != nil {
			t.Fatal(err)
		}
		e.tok[u.name], e.uid[u.name] = tok, id
	}
	return e
}

func (e *env) do(who, method, path, body string, hdr ...string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	if who != "" {
		req.Header.Set("Authorization", "Bearer "+e.tok[who])
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (e *env) open(who string, cash int64) int64 {
	e.t.Helper()
	code, m := e.do(who, "POST", "/pos/shifts/open", `{"opening_cash":`+itoa(cash)+`}`)
	if code != 201 {
		e.t.Fatalf("open %d %v", code, m)
	}
	return int64(m["id"].(float64))
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.app.Pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) pay(shiftID int64, method string, amount int64) {
	e.exec(`INSERT INTO payments (method, amount, shift_id) VALUES ($1::payment_method,$2,$3)`, method, amount, shiftID)
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func num(m map[string]any, k string) int64 {
	f, _ := m[k].(float64)
	return int64(f)
}

func TestShift(t *testing.T) {
	e := newEnv(t)

	t.Run("AC1 one open shift per user", func(t *testing.T) {
		id := e.open("staff2", 100_000)
		code, m := e.do("staff2", "POST", "/pos/shifts/open", `{"opening_cash":5}`)
		if code != 409 || m["code"] != shift.CodeShiftOpen {
			t.Fatalf("got %d %v", code, m)
		}
		if c, _ := e.do("staff2", "GET", "/pos/shifts/current", ""); c != 200 {
			t.Fatalf("current %d", c)
		}
		if c, _ := e.do("staff2", "POST", "/pos/shifts/open", `{"opening_cash":-1}`); c != 422 {
			t.Fatalf("neg opening %d", c)
		}
		// đóng để dọn
		e.do("staff2", "POST", "/pos/shifts/"+itoa(id)+"/close", `{"closing_cash":100000}`)
		if c, _ := e.do("staff2", "GET", "/pos/shifts/current", ""); c != 404 {
			t.Fatalf("current after close %d", c)
		}
		// mở lại sau khi đóng được
		e.open("staff2", 1)
		// unauthenticated
		if c, _ := e.do("", "POST", "/pos/shifts/open", `{"opening_cash":1}`); c != 401 {
			t.Fatalf("unauth %d", c)
		}
	})

	var s1 int64
	t.Run("AC2 expected_cash and AC5 cash entries", func(t *testing.T) {
		s1 = e.open("staff1", 500_000)
		e.pay(s1, "CASH", 300_000)
		e.pay(s1, "CASH", -50_000)          // hoàn tiền mặt
		e.pay(s1, "BANK_TRANSFER", 700_000) // không tính vào két
		e.pay(s1, "DEBT", 100_000)          // không tính

		// chi 120k có lý do; thu 20k
		code, m := e.do("staff1", "POST", "/cash-entries", `{"direction":"OUT","category_id":1,"amount":120000,"account":"CASH","note":"mua văn phòng phẩm"}`,
			"Idempotency-Key", uuid.NewString())
		if code != 201 || int64(m["shift_id"].(float64)) != s1 {
			t.Fatalf("out %d %v", code, m)
		}
		if code, m = e.do("staff1", "POST", "/cash-entries", `{"direction":"IN","category_id":2,"amount":20000,"account":"CASH","note":"khách gửi"}`,
			"Idempotency-Key", uuid.NewString()); code != 201 {
			t.Fatalf("in %d %v", code, m)
		}
		// thiếu lý do OUT, sai category hướng, amount <= 0
		for _, body := range []string{
			`{"direction":"OUT","category_id":1,"amount":1000,"account":"CASH"}`,
			`{"direction":"OUT","category_id":2,"amount":1000,"account":"CASH","note":"x"}`,
			`{"direction":"OUT","category_id":1,"amount":0,"account":"CASH","note":"x"}`,
		} {
			if c, _ := e.do("staff1", "POST", "/cash-entries", body, "Idempotency-Key", uuid.NewString()); c != 422 {
				t.Fatalf("expect 422 for %s got %d", body, c)
			}
		}
		// idempotent replay không ghi 2 lần
		key := uuid.NewString()
		body := `{"direction":"OUT","category_id":1,"amount":5000,"account":"CASH","note":"nước"}`
		e.do("staff1", "POST", "/cash-entries", body, "Idempotency-Key", key)
		e.do("staff1", "POST", "/cash-entries", body, "Idempotency-Key", key)
		// expected = 500000 + 300000 - 50000 + 20000 - 120000 - 5000 = 645000
		code, m = e.do("staff1", "GET", "/pos/shifts/current", "")
		if code != 200 || num(m, "expected_cash") != 645_000 {
			t.Fatalf("expected_cash %d %v", code, m)
		}
		// STAFF không ghi BANK; staff khác không có ca mở thì 409
		if c, _ := e.do("staff1", "POST", "/cash-entries", `{"direction":"OUT","category_id":1,"amount":1000,"account":"BANK","note":"x"}`, "Idempotency-Key", uuid.NewString()); c != 403 {
			t.Fatalf("staff bank %d", c)
		}
	})

	t.Run("AC7 authz", func(t *testing.T) {
		if c, _ := e.do("staff2", "GET", "/pos/shifts/"+itoa(s1), ""); c != 403 {
			t.Fatalf("other staff report %d", c)
		}
		if c, _ := e.do("staff2", "POST", "/pos/shifts/"+itoa(s1)+"/close", `{"closing_cash":1}`); c != 403 {
			t.Fatalf("other staff close %d", c)
		}
		if c, _ := e.do("staff2", "GET", "/cash-entries?shift_id="+itoa(s1), ""); c != 403 {
			t.Fatalf("other staff entries %d", c)
		}
		if c, _ := e.do("owner", "GET", "/pos/shifts/"+itoa(s1), ""); c != 200 {
			t.Fatalf("owner report %d", c)
		}
		if c, _ := e.do("owner", "POST", "/pos/shifts/"+itoa(s1)+"/close", `{"closing_cash":1}`); c != 403 {
			t.Fatalf("owner close other %d", c)
		}
		c, m := e.do("staff1", "GET", "/pos/shifts", "")
		if c != 200 || len(m["items"].([]any)) != 1 {
			t.Fatalf("staff list %d %v", c, m)
		}
		c, m = e.do("owner", "GET", "/pos/shifts", "")
		if c != 200 || len(m["items"].([]any)) < 2 {
			t.Fatalf("owner list %d %v", c, m)
		}
	})

	t.Run("AC3/AC4/AC6 close", func(t *testing.T) {
		path := "/pos/shifts/" + itoa(s1) + "/close"
		// sai tổng mệnh giá -> 422
		if c, _ := e.do("staff1", "POST", path, `{"closing_cash":645000,"cash_count":{"500000":1,"100000":1}}`); c != 422 {
			t.Fatalf("count mismatch %d", c)
		}
		if c, _ := e.do("staff1", "POST", path, `{"cash_count":{"123":1}}`); c != 422 {
			t.Fatalf("bad denom %d", c)
		}
		// lệch (-5000) thiếu lý do -> 422, ca vẫn mở
		body := `{"cash_count":{"500000":1,"100000":1,"20000":2,"5000":1}}` // = 645000? 500+100+40+5 = 645000
		code, m := e.do("staff1", "POST", path, `{"cash_count":{"500000":1,"100000":1,"20000":2}}`)
		if code != 422 {
			t.Fatalf("variance without reason %d %v", code, m)
		}
		if e.count(`SELECT count(*) FROM shifts WHERE id=$1 AND closed_at IS NULL`, s1) != 1 {
			t.Fatal("shift must still be open")
		}
		// đóng đồng thời 2 request -> đúng 1 thành công, 1 là 409
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i := range codes {
			wg.Add(1)
			go func() {
				defer wg.Done()
				codes[i], _ = e.do("staff1", "POST", path, body)
			}()
		}
		wg.Wait()
		if !((codes[0] == 200 && codes[1] == 409) || (codes[0] == 409 && codes[1] == 200)) {
			t.Fatalf("concurrent close codes %v", codes)
		}
		if n := e.count(`SELECT count(*) FROM outbox_events WHERE event_type='shift.closed' AND payload->>'shift_id'=$1 AND channel IN ('zalo_bot','sse')`, itoa(s1)); n != 2 {
			t.Fatalf("outbox %d", n)
		}
		var exp, closing, variance int64
		if err := e.app.Pool.QueryRow(context.Background(), `SELECT expected_cash, closing_cash, variance FROM shifts WHERE id=$1`, s1).Scan(&exp, &closing, &variance); err != nil {
			t.Fatal(err)
		}
		if exp != 645_000 || closing != 645_000 || variance != 0 {
			t.Fatalf("closed values %d %d %d", exp, closing, variance)
		}
		// ca đã đóng: không đóng lại (409), không ghi cash entry vào ca đóng
		if c, mm := e.do("staff1", "POST", path, body); c != 409 || mm["code"] != shift.CodeShiftClosed {
			t.Fatalf("reclose %d %v", c, mm)
		}
		if c, mm := e.do("staff1", "POST", "/cash-entries", `{"direction":"OUT","category_id":1,"amount":1000,"account":"CASH","note":"x"}`, "Idempotency-Key", uuid.NewString()); c != 409 || mm["code"] != shift.CodeNoOpenShift {
			t.Fatalf("entry after close %d %v", c, mm)
		}
	})

	t.Run("AC3 variance with reason and AC6 report", func(t *testing.T) {
		id := e.open("owner", 200_000)
		e.pay(id, "CASH", 100_000)
		e.pay(id, "BANK_TRANSFER", 50_000)
		e.exec(`INSERT INTO orders (code, channel, status, fulfillment, subtotal, total, shift_id, created_by) VALUES
		        ('T1','POS','COMPLETED','IN_STORE',1,1,$1,$2), ('T2','POS','CANCELLED','IN_STORE',1,1,$1,$2)`, id, e.uid["owner"])
		path := "/pos/shifts/" + itoa(id) + "/close"
		code, m := e.do("owner", "POST", path, `{"closing_cash":310000,"variance_reason":"thừa tiền lẻ"}`)
		if code != 200 || num(m, "diff") != 10_000 || num(m, "expected_cash") != 300_000 || num(m, "variance") != 10_000 {
			t.Fatalf("close %d %v", code, m)
		}
		code, m = e.do("owner", "GET", "/pos/shifts/"+itoa(id), "")
		rev := m["revenue_by_method"].(map[string]any)
		if code != 200 || num(m, "order_count") != 1 || int64(rev["CASH"].(float64)) != 100_000 || int64(rev["BANK_TRANSFER"].(float64)) != 50_000 || m["variance_reason"] != "thừa tiền lẻ" {
			t.Fatalf("report %d %v", code, m)
		}
		code, m = e.do("owner", "GET", "/pos/shifts?has_variance=true", "")
		if code != 200 || len(m["items"].([]any)) != 1 {
			t.Fatalf("variance list %d %v", code, m)
		}
	})

	t.Run("order links open shift", func(t *testing.T) {
		// B-05 gắn shift_id: kiểm câu truy vấn dùng chung (ca mở của user)
		if n := e.count(`SELECT count(*) FROM shifts WHERE user_id=$1 AND closed_at IS NULL`, e.uid["staff2"]); n != 1 {
			t.Fatalf("staff2 open shifts %d", n)
		}
	})
}

func TestCountTotal(t *testing.T) {
	n, err := shift.CountTotal(map[string]int64{"500000": 2, "1000": 3})
	if err != nil || n != 1_003_000 {
		t.Fatalf("%d %v", n, err)
	}
	if _, err := shift.CountTotal(map[string]int64{"500000": -1}); err == nil {
		t.Fatal("negative count must fail")
	}
	_ = http.StatusOK
}
