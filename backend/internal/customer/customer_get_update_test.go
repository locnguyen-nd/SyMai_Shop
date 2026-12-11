package customer_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// GET/PUT /customers/{id}: trang hồ sơ khách (sổ nợ, lịch sử) cần hai endpoint này.
func TestCustomerGetAndUpdate(t *testing.T) {
	e := newEnv(t)
	id := e.mk("Chị Lan", "0901234567", 1_000_000)
	other := e.mk("Chị Mai", "0902222222", 0)
	path := fmt.Sprintf("/customers/%d", id)

	// GET: STAFF cũng xem được; không tồn tại 404; chưa đăng nhập 401
	if code, m := e.do(auth.RoleStaff, http.MethodGet, path, "", ""); code != 200 || m["name"] != "Chị Lan" || m["debt_limit"].(float64) != 1_000_000 {
		t.Fatalf("get %d %v", code, m)
	}
	if code, _ := e.do(auth.RoleOwner, http.MethodGet, "/customers/999999", "", ""); code != 404 {
		t.Fatalf("get missing %d", code)
	}
	if code, _ := e.do("", http.MethodGet, path, "", ""); code != 401 {
		t.Fatalf("get anon %d", code)
	}

	// PUT: sửa tên/SĐT/địa chỉ; không gửi debt_limit thì giữ nguyên
	code, m := e.do(auth.RoleStaff, http.MethodPut, path, `{"name":"Chị Lan B","phone":"0903333333","address":"Yên Thành"}`, "")
	if code != 200 || m["name"] != "Chị Lan B" || m["phone"] != "84903333333" || m["address"] != "Yên Thành" || m["debt_limit"].(float64) != 1_000_000 {
		t.Fatalf("put %d %v", code, m)
	}
	// STAFF gửi lại đúng hạn mức cũ thì được; đổi hạn mức thì 403
	if code, m := e.do(auth.RoleStaff, http.MethodPut, path, `{"name":"Chị Lan B","phone":"0903333333","debt_limit":1000000}`, ""); code != 200 {
		t.Fatalf("staff same limit %d %v", code, m)
	}
	if code, _ := e.do(auth.RoleStaff, http.MethodPut, path, `{"name":"Chị Lan B","phone":"0903333333","debt_limit":5}`, ""); code != 403 {
		t.Fatalf("staff change limit %d", code)
	}
	if code, m := e.do(auth.RoleOwner, http.MethodPut, path, `{"name":"Chị Lan B","phone":"0903333333","debt_limit":2000000}`, ""); code != 200 || m["debt_limit"].(float64) != 2_000_000 {
		t.Fatalf("owner change limit %d %v", code, m)
	}
	// SĐT trùng khách khác -> 409 PHONE_EXISTS; sai định dạng -> 422; không tồn tại -> 404
	if code, m := e.do(auth.RoleOwner, http.MethodPut, path, `{"name":"X","phone":"0902222222"}`, ""); code != 409 || errCode(m) != "PHONE_EXISTS" {
		t.Fatalf("dup phone %d %v", code, m)
	}
	if code, _ := e.do(auth.RoleOwner, http.MethodPut, path, `{"name":"X","phone":"123"}`, ""); code != 422 {
		t.Fatalf("bad phone %d", code)
	}
	if code, _ := e.do(auth.RoleOwner, http.MethodPut, "/customers/999999", `{"name":"X","phone":"0904444444"}`, ""); code != 404 {
		t.Fatalf("put missing %d", code)
	}
	// khách đã xóa mềm: GET/PUT 404
	if code, _ := e.do(auth.RoleOwner, http.MethodDelete, fmt.Sprintf("/customers/%d", other), "", ""); code != 204 {
		t.Fatalf("delete %d", code)
	}
	if code, _ := e.do(auth.RoleOwner, http.MethodGet, fmt.Sprintf("/customers/%d", other), "", ""); code != 404 {
		t.Fatalf("get deleted %d", code)
	}
}

// Khách import không có mã (code NULL) hoặc không SĐT không được làm hỏng danh sách/hồ sơ (từng trả 500 trên production).
func TestCustomerNullCodeListsOK(t *testing.T) {
	e := newEnv(t)
	var id int64
	if err := e.app.Pool.QueryRow(context.Background(), `INSERT INTO customers (name, phone) VALUES ('Khách không mã', NULL) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	code, m := e.do(auth.RoleStaff, http.MethodGet, "/customers?limit=50", "", "")
	if code != 200 || len(m["items"].([]any)) != 1 {
		t.Fatalf("list %d %v", code, m)
	}
	if code, m := e.do(auth.RoleStaff, http.MethodGet, fmt.Sprintf("/customers/%d", id), "", ""); code != 200 || m["code"] != "" || m["phone"] != nil {
		t.Fatalf("get %d %v", code, m)
	}
}
