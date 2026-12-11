package store_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
)

func decode(b []byte, code int) (int, map[string]any) {
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return code, m
}

func (e *env) voucher(code, kind string, value int64) int64 {
	e.t.Helper()
	return e.one(`INSERT INTO vouchers (code, name, kind, value, starts_at, ends_at, per_phone_limit) VALUES ($1,'Test',$2::discount_kind,$3, now() - interval '1 day', now() + interval '30 days', 5) RETURNING id`, code, kind, value)
}

func (e *env) orderWith(phone, code, key, ip string, unit int64, qty int) (int, map[string]any) {
	e.t.Helper()
	body := fmt.Sprintf(`{"turnstile_token":"x","name":"Lan","phone":%q,"fulfillment":"PICKUP","payment_method":"COD","voucher_code":%q,"items":[{"unit_id":%d,"qty":%d}]}`, phone, code, unit, qty)
	rec := e.do("POST", "/store/orders", body, map[string]string{"Idempotency-Key": uuid.NewSHA1(uuid.NameSpaceOID, []byte(key)).String(), "X-Forwarded-For": ip, "Content-Type": "application/json"})
	return decode(rec.Body.Bytes(), rec.Code)
}

func (e *env) validate(body string) (int, map[string]any) {
	rec := e.do("POST", "/store/vouchers/validate", body, map[string]string{"Content-Type": "application/json", "Origin": "https://shop.test", "X-Forwarded-For": "10.9.9.9"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "https://shop.test" {
		e.t.Fatalf("missing CORS header on validate")
	}
	return decode(rec.Body.Bytes(), rec.Code)
}

func TestVoucherValidate(t *testing.T) {
	e := newEnv(t)
	p := e.seed("vch1", 100)
	e.voucher("GIAM10", "PERCENT", 10)
	e.voucher("TRU20K", "AMOUNT", 20000)
	e.exec(`UPDATE vouchers SET min_order = 100000 WHERE code = 'TRU20K'`)
	e.voucher("OLDONE", "AMOUNT", 1000)
	e.exec(`UPDATE vouchers SET starts_at = now() - interval '3 days', ends_at = now() - interval '1 day' WHERE code = 'OLDONE'`)
	e.voucher("POSONLY", "AMOUNT", 1000)
	e.exec(`UPDATE vouchers SET channels = '{POS}' WHERE code = 'POSONLY'`)
	items := fmt.Sprintf(`[{"unit_id":%d,"qty":4}]`, p.lon) // 100.000đ

	code, m := e.validate(fmt.Sprintf(`{"code":"giam10","phone":"0912300001","items":%s}`, items))
	if code != 200 || m["discount"].(float64) != 10000 || m["code"] != "GIAM10" || m["message"] == "" {
		t.Fatalf("percent: %d %v", code, m)
	}
	// phone là tùy chọn
	if code, m = e.validate(fmt.Sprintf(`{"code":"TRU20K","items":%s}`, items)); code != 200 || m["discount"].(float64) != 20000 {
		t.Fatalf("amount: %d %v", code, m)
	}
	// đơn tối thiểu
	small := fmt.Sprintf(`[{"unit_id":%d,"qty":1}]`, p.lon)
	for body, want := range map[string]string{
		fmt.Sprintf(`{"code":"TRU20K","items":%s}`, small):  "VOUCHER_MIN_ORDER",
		fmt.Sprintf(`{"code":"OLDONE","items":%s}`, items):  "VOUCHER_EXPIRED",
		fmt.Sprintf(`{"code":"POSONLY","items":%s}`, items): "VOUCHER_INVALID",
		fmt.Sprintf(`{"code":"NOPE123","items":%s}`, items): "VOUCHER_INVALID",
		fmt.Sprintf(`{"code":"A1B C2D","items":%s}`, items): "VALIDATION_ERROR",
	} {
		c, m := e.validate(body)
		if c != 422 || m["code"] != want {
			t.Errorf("%s: want 422 %s got %d %v", body, want, c, m)
		}
		if want != "VALIDATION_ERROR" && (m["detail"] == nil || m["detail"] == "") {
			t.Errorf("missing friendly detail: %v", m)
		}
	}
}

func TestVoucherOrderIdempotentAndOneCode(t *testing.T) {
	e := newEnv(t)
	p := e.seed("vch2", 100)
	vid := e.voucher("FREE5K", "AMOUNT", 5000)
	phone := nextPhone()

	code, m := e.orderWith(phone, "free5k", "key-voucher-1", "10.1.0.1", p.lon, 4)
	if code != 201 || m["total"].(float64) != 95000 {
		t.Fatalf("order: %d %v", code, m)
	}
	// phát lại cùng Idempotency-Key: không đếm lượt lần hai
	code2, m2 := e.orderWith(phone, "free5k", "key-voucher-1", "10.1.0.1", p.lon, 4)
	if code2 != 201 || m2["code"] != m["code"] {
		t.Fatalf("replay: %d %v", code2, m2)
	}
	if n := e.one(`SELECT used_count FROM vouchers WHERE id=$1`, vid); n != 1 {
		t.Fatalf("used_count=%d want 1", n)
	}
	if n := e.one(`SELECT count(*) FROM voucher_redemptions WHERE voucher_id=$1`, vid); n != 1 {
		t.Fatalf("redemptions=%d want 1", n)
	}
	if n := e.one(`SELECT voucher_discount FROM orders WHERE code=$1`, m["code"]); n != 5000 {
		t.Fatalf("voucher_discount=%d", n)
	}
	if n := e.one(`SELECT discount_amount FROM orders WHERE code=$1`, m["code"]); n != 5000 {
		t.Fatalf("discount_amount=%d", n)
	}

	// nhiều mã / trường voucher_codes -> 422, không tạo đơn
	for _, c := range []string{"AAA111,BBB222", "AAA111 BBB222"} {
		if code, m := e.orderWith(nextPhone(), c, "k-"+c, "10.1.0.2", p.lon, 1); code != 422 {
			t.Fatalf("multi %q: %d %v", c, code, m)
		}
	}
	body := fmt.Sprintf(`{"turnstile_token":"x","name":"Lan","phone":%q,"fulfillment":"PICKUP","payment_method":"COD","voucher_codes":["A","B"],"items":[{"unit_id":%d,"qty":1}]}`, nextPhone(), p.lon)
	if rec := e.do("POST", "/store/orders", body, map[string]string{"Idempotency-Key": uuid.NewString(), "X-Forwarded-For": "10.1.0.3"}); rec.Code != 422 {
		t.Fatalf("voucher_codes: %d", rec.Code)
	}
}

func TestVoucherDailyLimitPerPhone(t *testing.T) {
	e := newEnv(t)
	p := e.seed("vch3", 100)
	e.voucher("DAYA111", "AMOUNT", 1000)
	e.voucher("DAYB222", "AMOUNT", 1000)
	e.voucher("DAYC333", "AMOUNT", 1000)
	phone := nextPhone()

	// mặc định 1 mã/ngày
	if c, m := e.orderWith(phone, "DAYA111", "d1", "10.2.0.1", p.lon, 2); c != 201 {
		t.Fatalf("first: %d %v", c, m)
	}
	c, m := e.orderWith(phone, "DAYB222", "d2", "10.2.0.1", p.lon, 2)
	if c != 422 || m["code"] != "VOUCHER_DAILY_LIMIT" || m["detail"] == "" {
		t.Fatalf("second same day: %d %v", c, m)
	}
	// validate với phone cũng chặn; không phone thì không kiểm
	items := fmt.Sprintf(`[{"unit_id":%d,"qty":2}]`, p.lon)
	if c, m := e.validate(fmt.Sprintf(`{"code":"DAYB222","phone":%q,"items":%s}`, phone, items)); c != 422 || m["code"] != "VOUCHER_DAILY_LIMIT" {
		t.Fatalf("validate: %d %v", c, m)
	}
	// SĐT khác không bị ảnh hưởng
	if c, m := e.orderWith(nextPhone(), "DAYB222", "d3", "10.2.0.2", p.lon, 2); c != 201 {
		t.Fatalf("other phone: %d %v", c, m)
	}
	// tăng lên 2 -> dùng thêm 1, mã thứ 3 bị chặn
	e.exec(`INSERT INTO settings (key, value) VALUES ('voucher_max_per_phone_per_day', '2') ON CONFLICT (key) DO UPDATE SET value = '2'`)
	if c, m := e.orderWith(phone, "DAYB222", "d4", "10.2.0.1", p.lon, 2); c != 201 {
		t.Fatalf("limit 2 second: %d %v", c, m)
	}
	if c, m := e.orderWith(phone, "DAYC333", "d5", "10.2.0.1", p.lon, 2); c != 422 || m["code"] != "VOUCHER_DAILY_LIMIT" {
		t.Fatalf("limit 2 third: %d %v", c, m)
	}
	// 0 = không giới hạn
	e.exec(`UPDATE settings SET value = '0' WHERE key = 'voucher_max_per_phone_per_day'`)
	if c, m := e.orderWith(phone, "DAYC333", "d6", "10.2.0.1", p.lon, 2); c != 201 {
		t.Fatalf("unlimited: %d %v", c, m)
	}
	// lượt ngày hôm qua (giờ VN) không tính
	e.exec(`UPDATE settings SET value = '1' WHERE key = 'voucher_max_per_phone_per_day'`)
	e.exec(`UPDATE voucher_redemptions SET created_at = created_at - interval '2 days'`)
	if c, m := e.orderWith(phone, "DAYA111", "d7", "10.2.0.1", p.lon, 2); c != 201 {
		t.Fatalf("new day: %d %v", c, m)
	}
}

func TestVoucherUsedUpAndPerPhone(t *testing.T) {
	e := newEnv(t)
	p := e.seed("vch4", 100)
	vid := e.voucher("LIM1111", "PERCENT", 50)
	e.exec(`UPDATE vouchers SET usage_limit = 1, per_phone_limit = 1 WHERE id=$1`, vid)
	e.exec(`INSERT INTO settings (key, value) VALUES ('voucher_max_per_phone_per_day', '0') ON CONFLICT (key) DO UPDATE SET value = '0'`)
	a := nextPhone()
	c, m := e.orderWith(a, "LIM1111", "u1", "10.3.0.1", p.lon, 4)
	if c != 201 || m["total"].(float64) != 50000 {
		t.Fatalf("first: %d %v", c, m)
	}
	if c, m := e.orderWith(nextPhone(), "LIM1111", "u2", "10.3.0.2", p.lon, 4); c != 422 || m["code"] != "VOUCHER_USED_UP" {
		t.Fatalf("used up: %d %v", c, m)
	}
	e.exec(`UPDATE vouchers SET usage_limit = 10 WHERE id=$1`, vid)
	if c, m := e.orderWith(a, "LIM1111", "u3", "10.3.0.1", p.lon, 4); c != 422 || m["code"] != "VOUCHER_PHONE_LIMIT" {
		t.Fatalf("phone limit: %d %v", c, m)
	}
	if n := e.one(`SELECT used_count FROM vouchers WHERE id=$1`, vid); n != 1 {
		t.Fatalf("used_count=%d", n)
	}
}

// 10 đơn đồng thời cùng SĐT cùng mã: chỉ 1 đơn được giảm (mặc định 1 mã/ngày), không đếm lố.
func TestVoucherConcurrentSamePhone(t *testing.T) {
	e := newEnv(t)
	p := e.seed("vch5", 500)
	vid := e.voucher("CONC111", "AMOUNT", 1000)
	phone := nextPhone()
	done := make(chan int, 8)
	for i := 0; i < 8; i++ {
		go func(i int) {
			c, _ := e.orderWith(phone, "CONC111", fmt.Sprintf("conc-%d", i), fmt.Sprintf("10.4.0.%d", i+1), p.lon, 1)
			done <- c
		}(i)
	}
	ok := 0
	for i := 0; i < 8; i++ {
		if <-done == 201 {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("created %d orders with voucher, want 1", ok)
	}
	if n := e.one(`SELECT used_count FROM vouchers WHERE id=$1`, vid); n != 1 {
		t.Fatalf("used_count=%d", n)
	}
}
