package campaign_test

// Integration test chương trình A "Vòng quay" (P-04). Cần TEST_DATABASE_URL (testutil.NewApp tự skip khi thiếu).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

var orderSeq int

// wheelPhone trả SĐT chuẩn hóa 84xxxxxxxxx (dùng thẳng cho service).
func wheelPhone(i int) string { return "84" + phoneN(i)[1:] }

type prizeSpec struct {
	kind, name string
	weight     int
	stock      *int
	value      int64
	extra      string // JSON bổ sung (voucher_kind...)
}

func (p prizeSpec) json() string {
	st := "null"
	if p.stock != nil {
		st = fmt.Sprint(*p.stock)
	}
	ex := ""
	if p.extra != "" {
		ex = "," + p.extra
	}
	return fmt.Sprintf(`{"kind":%q,"name":%q,"weight":%d,"stock":%s,"value_vnd":%d%s}`, p.kind, p.name, p.weight, st, p.value, ex)
}

func noneP(w int) prizeSpec { return prizeSpec{kind: "NONE", name: "Chúc may mắn", weight: w} }
func voucherP(w int, value int64) prizeSpec {
	return prizeSpec{kind: "VOUCHER", name: "Voucher", weight: w, value: value, extra: `"voucher_kind":"AMOUNT","voucher_value":20000,"voucher_valid_days":10`}
}

// wheelCampaign tạo + kích hoạt chương trình WHEEL.
func (e *env) wheelCampaign(budget int64, extra string, prizes ...prizeSpec) int64 {
	e.t.Helper()
	body := fmt.Sprintf(`{"kind":"WHEEL","name":"Vòng quay tháng 12","rules_text":"Thể lệ","starts_at":%q,"ends_at":%q,"total_budget":%d%s}`,
		time.Now().Add(-48*time.Hour).Format(time.RFC3339), time.Now().Add(48*time.Hour).Format(time.RFC3339), budget, extra)
	c, m, raw := e.call(auth.RoleOwner, "POST", "/admin/campaigns", body)
	if c != 201 {
		e.t.Fatalf("create %d %s", c, raw)
	}
	id := fid(m, "id")
	parts := make([]string, len(prizes))
	for i, p := range prizes {
		parts[i] = p.json()
	}
	if c, _, raw = e.call(auth.RoleOwner, "PUT", fmt.Sprintf("/admin/campaigns/%d/prizes", id), `{"prizes":[`+strings.Join(parts, ",")+`]}`); c != 200 {
		e.t.Fatalf("prizes %d %s", c, raw)
	}
	if c, _, raw = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/activate", id), ""); c != 200 {
		e.t.Fatalf("activate %d %s", c, raw)
	}
	return id
}

// order tạo đơn cho SĐT. ago = đã hoàn tất/thanh toán cách đây bao lâu.
func (e *env) order(phone, channel, status, pay string, total int64, ago time.Duration) int64 {
	e.t.Helper()
	orderSeq++
	var id int64
	at := time.Now().Add(-ago)
	var completed any
	if status == "COMPLETED" || pay == "PAID" {
		completed = at
	}
	if err := e.app.Pool.QueryRow(context.Background(), `INSERT INTO orders (code, channel, status, payment_status, fulfillment, customer_phone,
			subtotal, total, paid_amount, completed_at, created_at)
		VALUES ($1,$2::order_channel,$3::order_status,$4::payment_status,'IN_STORE',$5,$6,$6,0,$7,$8) RETURNING id`,
		fmt.Sprintf("WT%08d", orderSeq), channel, status, pay, phone, total, completed, at).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) paidPOS(phone string, total int64) int64 {
	return e.order(phone, "POS", "COMPLETED", "PAID", total, time.Hour)
}

func (e *env) spinCount(id int64, phone string) int64 {
	return e.n(`SELECT count(*) FROM campaign_spins WHERE campaign_id=$1 AND phone=$2`, id, phone)
}

// callIdem gọi API công khai với Idempotency-Key; mỗi request một RemoteAddr riêng để không dính rate limit IP.
var ipSeq int

func (e *env) callIdem(method, path, body, key string) (int, map[string]any, *httptest.ResponseRecorder) {
	e.t.Helper()
	ipSeq++
	req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	req.RemoteAddr = fmt.Sprintf("10.9.%d.%d:1234", ipSeq/250, ipSeq%250+1)
	rec := httptest.NewRecorder()
	e.app.Router.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m, rec
}

func uuidN(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func TestWheel_Check_Spin_OneOrderOneSpin(t *testing.T) {
	e := newEnv(t)
	id := e.wheelCampaign(1_000_000, "", voucherP(100, 20000), noneP(0))
	svc := e.svc()
	ctx := context.Background()
	phone := wheelPhone(1)

	// chưa có đơn -> 0 lượt, thông điệp chung
	r, err := svc.Check(ctx, id, phone)
	if err != nil || r.SpinsAvailable != 0 || r.Message == "" {
		t.Fatalf("check without order: %+v %v", r, err)
	}
	e.paidPOS(phone, 300000)
	if r, _ = svc.Check(ctx, id, phone); r.SpinsAvailable != 1 || r.WindowEndsAt == nil {
		t.Fatalf("check with order: %+v", r)
	}
	// quay: voucher gắn SĐT, state FULFILLED
	res, err := svc.Spin(ctx, id, phone, "")
	if err != nil || res.Result != "WIN" || res.VoucherCode == nil || res.VoucherValidUntil == nil || res.Prize.Kind != "VOUCHER" {
		t.Fatalf("spin: %+v %v", res, err)
	}
	if n := e.n(`SELECT count(*) FROM vouchers WHERE code=$1::citext AND allowed_phone=$2 AND usage_limit=1 AND NOT is_public`, *res.VoucherCode, phone); n != 1 {
		t.Fatalf("voucher not bound to phone: %d", n)
	}
	if n := e.n(`SELECT spent_budget FROM campaigns WHERE id=$1`, id); n != 20000 {
		t.Fatalf("spent_budget %d", n)
	}
	if n := e.n(`SELECT used FROM campaign_prizes WHERE id=$1`, res.Prize.ID); n != 1 {
		t.Fatalf("prize used %d", n)
	}
	// 1 đơn 1 lượt: check = 0, quay tiếp -> 409 NO_SPIN_AVAILABLE
	if r, _ = svc.Check(ctx, id, phone); r.SpinsAvailable != 0 {
		t.Fatalf("after spin: %+v", r)
	}
	if _, err = svc.Spin(ctx, id, phone, ""); err == nil || !strings.Contains(err.Error(), "NO_SPIN_AVAILABLE") {
		t.Fatalf("second spin must fail: %v", err)
	}
	if n := e.spinCount(id, phone); n != 1 {
		t.Fatalf("spins %d", n)
	}
	// đơn mới -> lượt mới nhưng bị chặn bởi max_spins_per_phone=1
	e.paidPOS(phone, 300000)
	if r, _ = svc.Check(ctx, id, phone); r.SpinsAvailable != 0 {
		t.Fatalf("max_spins_per_phone ignored: %+v", r)
	}
}

func TestWheel_HTTP_Idempotency_Replay(t *testing.T) {
	e := newEnv(t)
	id := e.wheelCampaign(1_000_000, "", voucherP(100, 20000), noneP(0))
	phone := "0912345678"
	e.paidPOS("84912345678", 250000)
	path := fmt.Sprintf("/store/campaigns/%d/spin", id)
	body := fmt.Sprintf(`{"phone":%q}`, phone)

	// thiếu Idempotency-Key -> 422
	if c, _, _ := e.callIdem("POST", path, body, ""); c != 422 {
		t.Fatalf("missing key: %d", c)
	}
	c1, m1, _ := e.callIdem("POST", path, body, uuidN(1))
	if c1 != 200 || m1["result"] != "WIN" || m1["voucher_code"] == nil {
		t.Fatalf("spin %d %v", c1, m1)
	}
	if _, ok := m1["wheel_index"]; !ok {
		t.Fatalf("wheel_index missing: %v", m1)
	}
	// cùng key -> kết quả cũ, không quay thêm
	c2, m2, rec := e.callIdem("POST", path, body, uuidN(1))
	if c2 != 200 || m2["voucher_code"] != m1["voucher_code"] || rec.Header().Get("Idempotent-Replayed") == "" {
		t.Fatalf("replay %d %v", c2, m2)
	}
	if n := e.n(`SELECT count(*) FROM campaign_spins WHERE campaign_id=$1`, id); n != 1 {
		t.Fatalf("spins %d", n)
	}
	// key khác, hết lượt -> 409
	if c, m, _ := e.callIdem("POST", path, body, uuidN(2)); c != 409 || m["code"] != "NO_SPIN_AVAILABLE" {
		t.Fatalf("no spin: %d %v", c, m)
	}
	// check qua HTTP
	c, m, _ := e.callIdem("POST", fmt.Sprintf("/store/campaigns/%d/check", id), body, "")
	if c != 200 || m["spins_available"].(float64) != 0 {
		t.Fatalf("check %d %v", c, m)
	}
	// SĐT sai -> 422
	if c, _, _ := e.callIdem("POST", path, `{"phone":"123"}`, uuidN(3)); c != 422 {
		t.Fatalf("bad phone %d", c)
	}
}

func TestWheel_Concurrent20_SamePhone_OneSpin(t *testing.T) {
	e := newEnv(t)
	id := e.wheelCampaign(1_000_000, "", voucherP(100, 20000), noneP(0))
	svc := e.svc()
	phone := wheelPhone(7)
	e.paidPOS(phone, 400000)
	const n = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, noSpin, other := 0, 0, 0
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Spin(context.Background(), id, phone, "")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case strings.Contains(err.Error(), "NO_SPIN_AVAILABLE"):
				noSpin++
			default:
				other++
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok != 1 || noSpin != n-1 || other != 0 {
		t.Fatalf("ok=%d noSpin=%d other=%d", ok, noSpin, other)
	}
	if c := e.spinCount(id, phone); c != 1 {
		t.Fatalf("spins %d", c)
	}
	if v := e.n(`SELECT count(*) FROM vouchers WHERE allowed_phone=$1`, phone); v != 1 {
		t.Fatalf("vouchers %d", v)
	}
	if s := e.n(`SELECT spent_budget FROM campaigns WHERE id=$1`, id); s != 20000 {
		t.Fatalf("spent %d", s)
	}
}

func TestWheel_Tiers_MultipleSpinsPerOrder(t *testing.T) {
	e := newEnv(t)
	id := e.wheelCampaign(1_000_000, `,"max_spins_per_phone":5,"max_spins_per_phone_day":2,"earn_tiers":[{"min_order":200000,"spins":1},{"min_order":500000,"spins":2}]`,
		voucherP(100, 1000), noneP(0))
	svc := e.svc()
	ctx := context.Background()
	phone := wheelPhone(11)
	e.paidPOS(phone, 150000) // dưới ngưỡng
	if r, _ := svc.Check(ctx, id, phone); r.SpinsAvailable != 0 {
		t.Fatalf("below threshold: %+v", r)
	}
	e.paidPOS(phone, 600000) // 2 lượt
	if r, _ := svc.Check(ctx, id, phone); r.SpinsAvailable != 2 {
		t.Fatalf("tier 2: %+v", r)
	}
	for i := 0; i < 2; i++ {
		if _, err := svc.Spin(ctx, id, phone, ""); err != nil {
			t.Fatalf("spin %d: %v", i, err)
		}
	}
	if n := e.n(`SELECT count(DISTINCT order_id) FROM campaign_spins WHERE campaign_id=$1`, id); n != 1 {
		t.Fatalf("both spins must use the 600k order: %d", n)
	}
	e.paidPOS(phone, 300000)
	// trần 2 lượt/ngày chặn lượt thứ 3
	if r, _ := svc.Check(ctx, id, phone); r.SpinsAvailable != 0 {
		t.Fatalf("day limit: %+v", r)
	}
	if _, err := svc.Spin(ctx, id, phone, ""); err == nil {
		t.Fatal("third spin of the day must fail")
	}
}

func TestWheel_Eligibility_Rules(t *testing.T) {
	e := newEnv(t)
	id := e.wheelCampaign(1_000_000, `,"channels":["POS"]`, voucherP(100, 1000), noneP(0))
	svc := e.svc()
	ctx := context.Background()
	avail := func(p string) int {
		r, err := svc.Check(ctx, id, p)
		if err != nil {
			t.Fatal(err)
		}
		return r.SpinsAvailable
	}
	// quá 24 giờ
	pOld := wheelPhone(20)
	e.order(pOld, "POS", "COMPLETED", "PAID", 300000, 25*time.Hour)
	if avail(pOld) != 0 {
		t.Fatal("order older than 24h must not count")
	}
	if _, err := svc.Spin(ctx, id, pOld, ""); err == nil {
		t.Fatal("spin with old order must fail")
	}
	// chưa thanh toán (POS UNPAID / PARTIAL), web chưa hoàn tất
	pUnpaid := wheelPhone(21)
	e.order(pUnpaid, "POS", "CONFIRMED", "UNPAID", 300000, time.Hour)
	e.order(pUnpaid, "POS", "CONFIRMED", "PARTIAL", 300000, time.Hour)
	if avail(pUnpaid) != 0 {
		t.Fatal("unpaid order must not count")
	}
	if _, err := svc.Spin(ctx, id, pUnpaid, ""); err == nil {
		t.Fatal("spin with unpaid order must fail")
	}
	// kênh WEB không nằm trong channels
	pWeb := wheelPhone(22)
	e.order(pWeb, "WEB", "COMPLETED", "PAID", 300000, time.Hour)
	if avail(pWeb) != 0 {
		t.Fatal("WEB channel is not enabled")
	}
	// đơn đã hủy
	pCancel := wheelPhone(23)
	e.order(pCancel, "POS", "CANCELLED", "PAID", 300000, time.Hour)
	if avail(pCancel) != 0 {
		t.Fatal("cancelled order must not count")
	}
	// SĐT nhân viên và SĐT shop bị loại
	pStaff := wheelPhone(24)
	e.exec(`UPDATE users SET phone=$1 WHERE username='staff'`, "0"+pStaff[2:])
	e.paidPOS(pStaff, 300000)
	if avail(pStaff) != 0 {
		t.Fatal("staff phone must be excluded")
	}
	pShop := wheelPhone(25)
	e.exec(`INSERT INTO settings (key, value) VALUES ('shop_phone', to_jsonb($1::text)) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, "0"+pShop[2:])
	e.paidPOS(pShop, 300000)
	if avail(pShop) != 0 {
		t.Fatal("shop phone must be excluded")
	}
	// đơn đủ điều kiện: hợp lệ
	pOK := wheelPhone(26)
	e.paidPOS(pOK, 300000)
	if avail(pOK) != 1 {
		t.Fatal("valid order must count")
	}
	// chương trình PAUSED -> 409 CAMPAIGN_NOT_ACTIVE
	if c, _, raw := e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/pause", id), ""); c != 200 {
		t.Fatalf("pause %d %s", c, raw)
	}
	if _, err := svc.Spin(ctx, id, pOK, ""); err == nil || !strings.Contains(err.Error(), "CAMPAIGN_NOT_ACTIVE") {
		t.Fatalf("paused spin: %v", err)
	}
	if avail(pOK) != 0 {
		t.Fatal("paused campaign must report 0 spins")
	}
}

func TestWheel_Web_Completed_Counts(t *testing.T) {
	e := newEnv(t)
	id := e.wheelCampaign(1_000_000, "", voucherP(100, 1000), noneP(0))
	svc := e.svc()
	p := wheelPhone(30)
	e.order(p, "WEB", "SHIPPING", "UNPAID", 300000, time.Hour)
	if r, _ := svc.Check(context.Background(), id, p); r.SpinsAvailable != 0 {
		t.Fatal("web order not completed must not count")
	}
	e.order(p, "WEB", "COMPLETED", "PAID", 300000, time.Hour)
	if r, _ := svc.Check(context.Background(), id, p); r.SpinsAvailable != 1 {
		t.Fatal("completed web order must count")
	}
}

func TestWheel_PrizeStockExhausted_FallsBackToNone(t *testing.T) {
	e := newEnv(t)
	one := 1
	id := e.wheelCampaign(1_000_000, "", prizeSpec{kind: "PHYSICAL", name: "Gấu bông", weight: 100, stock: &one, value: 50000}, noneP(0))
	svc := e.svc()
	ctx := context.Background()
	p1, p2 := wheelPhone(40), wheelPhone(41)
	e.paidPOS(p1, 300000)
	e.paidPOS(p2, 300000)
	r1, err := svc.Spin(ctx, id, p1, "")
	if err != nil || r1.Result != "WIN" || r1.PickupCode == nil || len(*r1.PickupCode) != 8 || r1.PickupExpiresAt == nil {
		t.Fatalf("first spin: %+v %v", r1, err)
	}
	r2, err := svc.Spin(ctx, id, p2, "")
	if err != nil || r2.Result != "LOSE" || r2.Prize.Kind != "NONE" || r2.PickupCode != nil {
		t.Fatalf("second spin must fall back to NONE: %+v %v", r2, err)
	}
	if n := e.n(`SELECT used FROM campaign_prizes WHERE id=$1`, r1.Prize.ID); n != 1 {
		t.Fatalf("used %d", n)
	}
	if n := e.n(`SELECT spent_budget FROM campaigns WHERE id=$1`, id); n != 50000 {
		t.Fatalf("spent %d", n)
	}
	if st := e.n(`SELECT count(*) FROM campaign_spins WHERE campaign_id=$1 AND state='PENDING_PICKUP' AND pickup_code=$2`, id, *r1.PickupCode); st != 1 {
		t.Fatalf("physical spin must be PENDING_PICKUP")
	}
}

func TestWheel_BudgetExhausted_OnlyNone(t *testing.T) {
	e := newEnv(t)
	id := e.wheelCampaign(50000, "", voucherP(100, 50000), noneP(0)) // ngân sách đủ đúng 1 voucher
	svc := e.svc()
	ctx := context.Background()
	wins := 0
	for i := 0; i < 4; i++ {
		p := wheelPhone(50 + i)
		e.paidPOS(p, 300000)
		r, err := svc.Spin(ctx, id, p, "")
		if err != nil {
			t.Fatal(err)
		}
		if r.Result == "WIN" {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("budget must allow exactly 1 win, got %d", wins)
	}
	if n := e.n(`SELECT spent_budget FROM campaigns WHERE id=$1`, id); n != 50000 {
		t.Fatalf("spent %d", n)
	}
}

func TestWheel_DailyBudgetCap(t *testing.T) {
	e := newEnv(t)
	id := e.wheelCampaign(1_000_000, `,"daily_budget":40000`, voucherP(100, 20000), noneP(0))
	svc := e.svc()
	wins := 0
	for i := 0; i < 5; i++ {
		p := wheelPhone(60 + i)
		e.paidPOS(p, 300000)
		r, err := svc.Spin(context.Background(), id, p, "")
		if err != nil {
			t.Fatal(err)
		}
		if r.Result == "WIN" {
			wins++
		}
	}
	if wins != 2 {
		t.Fatalf("daily cap 40000 / 20000 = 2 wins, got %d", wins)
	}
}

func TestWheel_Concurrent_Phones_NeverOverStockOrBudget(t *testing.T) {
	e := newEnv(t)
	two := 2
	id := e.wheelCampaign(1_000_000, "", prizeSpec{kind: "PHYSICAL", name: "Quà", weight: 100, stock: &two, value: 10000}, noneP(0))
	svc := e.svc()
	const n = 20
	for i := 0; i < n; i++ {
		e.paidPOS(wheelPhone(100+i), 300000)
	}
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := svc.Spin(context.Background(), id, wheelPhone(100+i), ""); err != nil {
				t.Errorf("spin %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	if w := e.n(`SELECT count(*) FROM campaign_spins s JOIN campaign_prizes p ON p.id=s.prize_id WHERE s.campaign_id=$1 AND p.kind='PHYSICAL'`, id); w != 2 {
		t.Fatalf("physical wins %d, want 2 (stock)", w)
	}
	if s := e.n(`SELECT spent_budget FROM campaigns WHERE id=$1`, id); s != 20000 {
		t.Fatalf("spent %d", s)
	}
}

func TestWheel_Points_Prize(t *testing.T) {
	e := newEnv(t)
	id := e.wheelCampaign(1_000_000, "", prizeSpec{kind: "POINTS", name: "100 điểm", weight: 100, value: 1000, extra: `"points":100`}, noneP(0))
	svc := e.svc()
	p := wheelPhone(70)
	e.paidPOS(p, 300000)
	r, err := svc.Spin(context.Background(), id, p, "")
	if err != nil || r.Points == nil || *r.Points != 100 {
		t.Fatalf("spin %+v %v", r, err)
	}
	if n := e.n(`SELECT points_balance FROM customers WHERE phone=$1`, p); n != 100 {
		t.Fatalf("points_balance %d", n)
	}
	if n := e.n(`SELECT coalesce(sum(points),0) FROM loyalty_ledger l JOIN customers c ON c.id=l.customer_id WHERE c.phone=$1`, p); n != 100 {
		t.Fatalf("ledger %d", n)
	}
	if n := e.n(`SELECT points_granted FROM campaign_spins WHERE campaign_id=$1 AND phone=$2`, id, p); n != 100 {
		t.Fatalf("points_granted %d", n)
	}
}

func TestWheel_Admin_Stats_Spins_Lookup_Fulfill_MyPrize(t *testing.T) {
	e := newEnv(t)
	id := e.wheelCampaign(1_000_000, "", prizeSpec{kind: "PHYSICAL", name: "Gấu bông", weight: 50, value: 100000}, voucherP(30, 20000), noneP(20))
	svc := e.svc()
	// chi phí kỳ vọng = (50*100000 + 30*20000)/100 = 56.000
	c, m, raw := e.call(auth.RoleStaff, "GET", fmt.Sprintf("/admin/campaigns/%d/stats", id), "")
	if c != 200 || m["expected_cost_per_spin"].(float64) != 56000 || m["spins"].(float64) != 0 {
		t.Fatalf("stats %d %s", c, raw)
	}
	ctx := context.Background()
	var pickup string
	var pickupPhone string
	for i := 0; i < 40 && pickup == ""; i++ {
		p := wheelPhone(200 + i)
		e.paidPOS(p, 300000)
		r, err := svc.Spin(ctx, id, p, "")
		if err != nil {
			t.Fatal(err)
		}
		if r.PickupCode != nil {
			pickup, pickupPhone = *r.PickupCode, p
		}
	}
	if pickup == "" {
		t.Fatal("no physical win after 40 spins (prob 0.5 each)")
	}
	c, m, raw = e.call(auth.RoleStaff, "GET", fmt.Sprintf("/admin/campaigns/%d/stats", id), "")
	if c != 200 || m["spins"].(float64) < 1 || m["spent_budget"].(float64) < 100000 {
		t.Fatalf("stats after %d %s", c, raw)
	}
	c, m, raw = e.call(auth.RoleStaff, "GET", fmt.Sprintf("/admin/campaigns/%d/spins?phone=%s&limit=10", id, pickupPhone), "")
	items, _ := m["items"].([]any)
	if c != 200 || len(items) != 1 {
		t.Fatalf("spins %d %s", c, raw)
	}
	// tra theo mã nhận, rồi trao
	c, m, raw = e.call(auth.RoleStaff, "POST", "/admin/prizes/lookup", fmt.Sprintf(`{"code":%q}`, strings.ToLower(pickup)))
	its, _ := m["items"].([]any)
	if c != 200 || len(its) != 1 {
		t.Fatalf("lookup %d %s", c, raw)
	}
	it := its[0].(map[string]any)
	if it["kind"] != "spin" || it["state"] != "PENDING_PICKUP" {
		t.Fatalf("lookup item %v", it)
	}
	spinID := int64(it["id"].(float64))
	if c, _, raw = e.call(auth.RoleStaff, "POST", fmt.Sprintf("/admin/prizes/spin/%d/fulfill", spinID), ""); c != 200 {
		t.Fatalf("fulfill %d %s", c, raw)
	}
	if c, _, _ = e.call(auth.RoleStaff, "POST", fmt.Sprintf("/admin/prizes/spin/%d/fulfill", spinID), ""); c != 409 {
		t.Fatalf("fulfill twice %d", c)
	}
	if n := e.n(`SELECT count(*) FROM campaign_spins WHERE id=$1 AND state='FULFILLED' AND fulfilled_by IS NOT NULL`, spinID); n != 1 {
		t.Fatal("fulfilled_by not set")
	}
	// hết hạn nhận -> 409 PRIZE_EXPIRED, job chuyển EXPIRED
	e.exec(`UPDATE campaign_spins SET state='PENDING_PICKUP', fulfilled_at=NULL, fulfilled_by=NULL, pickup_expires_at=now() - interval '1 day' WHERE id=$1`, spinID)
	if c, m, _ = e.call(auth.RoleStaff, "POST", fmt.Sprintf("/admin/prizes/spin/%d/fulfill", spinID), ""); c != 409 || m["code"] != "PRIZE_EXPIRED" {
		t.Fatalf("expired fulfill %d %v", c, m)
	}
	if n, err := svc.ExpirePickups(ctx); err != nil || n < 1 {
		t.Fatalf("expire %d %v", n, err)
	}
	// my-prize (công khai) liệt kê spins của SĐT
	c, m, raw = e.call("", "GET", fmt.Sprintf("/store/campaigns/%d/my-prize?phone=0%s", id, pickupPhone[2:]), "")
	spins, _ := m["spins"].([]any)
	if c != 200 || len(spins) != 1 || spins[0].(map[string]any)["state"] != "EXPIRED" {
		t.Fatalf("my-prize %d %s", c, raw)
	}
	// active công khai: không lộ weight/stock/budget, có ô NONE cho vòng quay
	c, _, raw = e.call("", "GET", "/store/campaigns/active", "")
	if c != 200 || strings.Contains(raw, `"weight"`) || strings.Contains(raw, "total_budget") || !strings.Contains(raw, "Chúc may mắn") {
		t.Fatalf("active %d %s", c, raw)
	}
}

func TestWheel_Activate_Warnings_And_Validation(t *testing.T) {
	e := newEnv(t)
	body := fmt.Sprintf(`{"kind":"WHEEL","name":"Vòng quay lỗi","rules_text":"Thể lệ","starts_at":%q,"ends_at":%q,"total_budget":100000}`,
		time.Now().Add(-time.Hour).Format(time.RFC3339), time.Now().Add(48*time.Hour).Format(time.RFC3339))
	c, m, raw := e.call(auth.RoleOwner, "POST", "/admin/campaigns", body)
	if c != 201 {
		t.Fatalf("create %d %s", c, raw)
	}
	id := fid(m, "id")
	put := func(prizes string) int {
		c, _, _ := e.call(auth.RoleOwner, "PUT", fmt.Sprintf("/admin/campaigns/%d/prizes", id), `{"prizes":[`+prizes+`]}`)
		return c
	}
	// tổng weight != 100 -> 422
	if put(voucherP(50, 20000).json()+","+noneP(20).json()) != 200 {
		t.Fatal("put prizes")
	}
	if c, m, _ = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/activate", id), ""); c != 422 || m["code"] != "CAMPAIGN_INVALID" {
		t.Fatalf("weights 70: %d %v", c, m)
	}
	// thiếu NONE
	if put(voucherP(100, 20000).json()) != 200 {
		t.Fatal("put prizes")
	}
	if c, _, _ = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/activate", id), ""); c != 422 {
		t.Fatalf("no NONE: %d", c)
	}
	// đủ điều kiện nhưng chi phí kỳ vọng x lượt dự kiến vượt ngân sách -> 200 + warnings
	if put(voucherP(50, 20000).json()+","+noneP(50).json()) != 200 { // cost/spin = 10.000
		t.Fatal("put prizes")
	}
	c, m, raw = e.call(auth.RoleOwner, "POST", fmt.Sprintf("/admin/campaigns/%d/activate", id), `{"expected_spins":50}`)
	w, _ := m["warnings"].([]any)
	if c != 200 || m["status"] != "ACTIVE" || len(w) != 1 {
		t.Fatalf("activate with warning %d %s", c, raw)
	}
	// ACTIVE: không sửa giải
	if c, _, _ = e.call(auth.RoleOwner, "PUT", fmt.Sprintf("/admin/campaigns/%d/prizes", id), `{"prizes":[]}`); c != 409 {
		t.Fatalf("put prizes on ACTIVE %d", c)
	}
}
