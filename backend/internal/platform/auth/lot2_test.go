package auth_test

import (
	"context"
	"strings"
	"testing"
)

func (e *tenv) count(sql string, args ...any) int64 {
	e.t.Helper()
	var n int64
	if err := e.app.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// Lô 2: GET/PATCH /settings, secret che ***, khóa lạ, flags, /settings/public không lộ bí mật.
func TestLot2_Settings(t *testing.T) {
	e := newTEnv(t)
	c, m := e.call(e.ownT, "GET", "/settings", "")
	if c != 200 || m["staff_max_discount_pct"] != float64(5) || m["return_window_days"] != float64(30) {
		t.Fatalf("defaults: %d %v", c, m)
	}
	if fl, _ := m["feature_flags"].(map[string]any); fl == nil || fl["voucher"] != false {
		t.Fatalf("flags default: %v", m["feature_flags"])
	}
	body := `{"shop_name":"Sỹ Mai Shop","bank.bin":"970436","bank.account_no":"0123456789","notify_zalo_bot_token":"sekret-token",` +
		`"staff_max_discount_pct":7,"feature_flags":{"voucher":true}}`
	if c, m = e.call(e.ownT, "PATCH", "/settings", body); c != 200 {
		t.Fatalf("patch: %d %v", c, m)
	}
	if m["notify_zalo_bot_token"] != "***" || m["staff_max_discount_pct"] != float64(7) || m["shop_name"] != "Sỹ Mai Shop" {
		t.Fatalf("patch result: %v", m)
	}
	// gửi lại *** không ghi đè bí mật; flag đã đặt được giữ khi patch flag khác
	if c, _ = e.call(e.ownT, "PATCH", "/settings", `{"notify_zalo_bot_token":"***","feature_flags":{"flash_sale":true}}`); c != 200 {
		t.Fatalf("patch2: %d", c)
	}
	var tok string
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT value #>> '{}' FROM settings WHERE key='notify_zalo_bot_token'`).Scan(&tok); err != nil || tok != "sekret-token" {
		t.Fatalf("secret overwritten: %q %v", tok, err)
	}
	// token thật dài ~84 ký tự (có dấu ':') phải được lưu nguyên vẹn, không bị cắt
	long := strings.Repeat("a", 40) + ":" + strings.Repeat("B", 43)
	if c, _ = e.call(e.ownT, "PATCH", "/settings", `{"notify_zalo_bot_token":" `+long+` "}`); c != 200 {
		t.Fatalf("patch long token: %d", c)
	}
	if err := e.app.Pool.QueryRow(context.Background(), `SELECT value #>> '{}' FROM settings WHERE key='notify_zalo_bot_token'`).Scan(&tok); err != nil || tok != long {
		t.Fatalf("token bị cắt/đổi: len=%d %v", len(tok), err)
	}
	_, m = e.call(e.ownT, "GET", "/settings/feature_flags", "")
	if fl, _ := m["value"].(map[string]any); fl["voucher"] != true || fl["flash_sale"] != true {
		t.Fatalf("flags merge: %v", m)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action='settings.update' AND (before::text LIKE '%sekret%' OR after::text LIKE '%sekret%')`); n != 0 {
		t.Fatalf("secret leaked to audit_logs")
	}
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"PATCH", "/settings", `{"nope":1}`, 400},
		{"PUT", "/settings/nope", `{"value":1}`, 404},
		{"GET", "/settings/nope", ``, 404},
		{"PUT", "/settings/staff_max_discount_pct", `{"value":"x"}`, 422},
		{"PUT", "/settings/staff_max_discount_pct", `{"value":101}`, 422},
		{"PUT", "/settings/bank.bin", `{"value":"12"}`, 422},
		{"PATCH", "/settings", `{"feature_flags":{"zzz":true}}`, 422},
	} {
		if c, m := e.call(e.ownT, tc.method, tc.path, tc.body); c != tc.want {
			t.Errorf("%s %s %s: got %d want %d (%v)", tc.method, tc.path, tc.body, c, tc.want, m)
		}
	}
	if c, m = e.call(e.ownT, "PUT", "/settings/bank.bin", `{"value":"970422"}`); c != 200 || m["value"] != "970422" {
		t.Fatalf("put string: %d %v", c, m)
	}
	if c, _ = e.call(e.stfT, "PATCH", "/settings", `{"shop_name":"x"}`); c != 403 {
		t.Errorf("staff patch: %d", c)
	}
	c, m = e.call("", "GET", "/settings/public", "")
	if c != 200 || m["shop_name"] != "Sỹ Mai Shop" || m["bank.account_no"] != nil || m["notify_zalo_bot_token"] != nil {
		t.Fatalf("public: %d %v", c, m)
	}
	if fl, _ := m["feature_flags"].(map[string]any); fl["voucher"] != true || fl["print_ble"] != nil {
		t.Fatalf("public flags: %v", m["feature_flags"])
	}
}

// Lô 2: /users CRUD, OWNER cuối cùng, thu hồi phiên, đổi mật khẩu, mở khóa PIN.
func TestLot2_Users(t *testing.T) {
	e := newTEnv(t)
	if c, _ := e.call(e.stfT, "GET", "/users", ""); c != 403 {
		t.Fatalf("staff list: %d", c)
	}
	c, m := e.call(e.ownT, "POST", "/users", `{"username":"Hoa","full_name":"Nguyễn Hoa","role":"STAFF","password":"matkhau-moi-1","pin":"4321","max_discount_pct":3}`)
	if c != 201 || m["username"] != "hoa" || m["has_pin"] != true || m["role"] != "STAFF" || m["password_hash"] != nil {
		t.Fatalf("create: %d %v", c, m)
	}
	id := int64(m["id"].(float64))
	idp := "/users/" + itoa(id)
	if c, _ = e.call(e.ownT, "POST", "/users", `{"username":"hoa","full_name":"x","role":"STAFF","password":"matkhau-moi-1"}`); c != 409 {
		t.Fatalf("dup username: %d", c)
	}
	if c, _ = e.call(e.ownT, "POST", "/users", `{"username":"abc","full_name":"x","role":"STAFF","password":"short"}`); c != 422 {
		t.Fatalf("short password: %d", c)
	}
	_, lm := e.call("", "POST", "/auth/login", `{"username":"hoa","password":"matkhau-moi-1"}`)
	if lm["access_token"] == nil {
		t.Fatalf("new user cannot login: %v", lm)
	}
	if c, m = e.call(e.ownT, "PATCH", idp, `{"max_discount_pct":8,"is_active":false}`); c != 200 || m["is_active"] != false || m["max_discount_pct"] != float64(8) {
		t.Fatalf("patch: %d %v", c, m)
	}
	if n := e.count(`SELECT count(*) FROM sessions WHERE user_id=$1 AND revoked_at IS NULL`, id); n != 0 {
		t.Fatalf("sessions not revoked: %d", n)
	}
	if c, _ = e.call(e.ownT, "PATCH", idp, `{"username":"khac"}`); c != 422 {
		t.Fatalf("username immutable: %d", c)
	}
	own := "/users/" + itoa(e.ownI)
	for _, body := range []string{`{"role":"STAFF"}`, `{"is_active":false}`} {
		if c, m = e.call(e.ownT, "PATCH", own, body); c != 409 || m["code"] != "LAST_OWNER" {
			t.Fatalf("last owner %s: %d %v", body, c, m)
		}
	}
	stf := "/users/" + itoa(e.stfI) + "/password"
	if c, _ = e.call(e.stfT, "PUT", stf, `{"new_password":"matkhau-moi-2","old_password":"sai-roi-nhe"}`); c != 422 {
		t.Fatalf("wrong old: %d", c)
	}
	if c, _ = e.call(e.stfT, "PUT", stf, `{"new_password":"matkhau-moi-2","old_password":"`+pw+`"}`); c != 204 {
		t.Fatalf("self change: %d", c)
	}
	if c, _ = e.call(e.stfT, "PUT", "/users/"+itoa(e.ownI)+"/password", `{"new_password":"matkhau-moi-3"}`); c != 403 {
		t.Fatalf("staff changing owner: %d", c)
	}
	if c, _ = e.call(e.ownT, "PUT", stf, `{"new_password":"matkhau-moi-4"}`); c != 204 {
		t.Fatalf("owner reset: %d", c)
	}
	if c, _ = e.call("", "POST", "/auth/login", `{"username":"lan","password":"matkhau-moi-4"}`); c != 200 {
		t.Fatalf("login with reset password: %d", c)
	}
	if _, err := e.app.Pool.Exec(context.Background(), `UPDATE users SET pin_failed_count=3, pin_locked_until=now()+interval '10 minutes' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if _, m = e.call(e.ownT, "GET", idp, ""); m["pin_locked_until"] == nil {
		t.Fatalf("expected pin_locked_until: %v", m)
	}
	if c, _ = e.call(e.ownT, "POST", idp+"/pin/unlock", ""); c != 204 {
		t.Fatalf("unlock: %d", c)
	}
	if _, m = e.call(e.ownT, "GET", idp, ""); m["pin_locked_until"] != nil {
		t.Fatalf("still locked: %v", m)
	}
	if c, _ = e.call(e.ownT, "POST", "/users/999999/pin/unlock", ""); c != 404 {
		t.Fatalf("unlock missing: %d", c)
	}
}

// Lô 2: verify-pin có reason (bắt buộc với BELOW_COST/RETURN_OVER_WINDOW) và trả đủ trường.
func TestLot2_VerifyPinReason(t *testing.T) {
	e := newTEnv(t)
	if c, _ := e.call(e.ownT, "PUT", "/users/"+itoa(e.ownI)+"/pin", `{"pin":"909090"}`); c != 204 {
		t.Fatalf("set pin: %d", c)
	}
	if c, _ := e.call(e.stfT, "POST", "/auth/verify-pin", `{"pin":"909090","action":"BELOW_COST"}`); c != 422 {
		t.Fatalf("BELOW_COST without reason: %d", c)
	}
	c, m := e.call(e.stfT, "POST", "/auth/verify-pin", `{"pin":"909090","action":"RETURN_OVER_WINDOW","reason":"Khách báo hàng lỗi"}`)
	ap, _ := m["approver"].(map[string]any)
	if c != 200 || m["approval_token"] == nil || m["action"] != "RETURN_OVER_WINDOW" || m["expires_at"] == nil || ap["id"] != float64(e.ownI) {
		t.Fatalf("verify: %d %v", c, m)
	}
	if n := e.count(`SELECT count(*) FROM approval_tokens WHERE reason='Khách báo hàng lỗi' AND requested_by=$1`, e.stfI); n != 1 {
		t.Fatalf("token reason/requester not stored")
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action='approval.issue' AND entity_id=$1`, e.stfI); n != 1 {
		t.Fatalf("audit missing")
	}
}
