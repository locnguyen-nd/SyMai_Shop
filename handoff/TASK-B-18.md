# TASK-B-18: Roles OWNER/STAFF + PIN + thiết bị tin cậy
Status: DONE | Owner: code | Sprint: W2 | Spec version: v0.5

## Mục tiêu
Theo business-requirements.md: O-05, O-09, O-16, O-17 và bảng quyền ở mục 2; docs/03-database/schema.sql (tìm bảng thiết bị tin cậy/pin/ settings mới của v0.5) và openapi.yaml (/auth/pin, /auth/devices, /auth/verify-pin, /me/preferences, /me/home). Chỉ đọc các phần đó.

## Phạm vi file
backend/internal/platform/auth/**, backend/internal/platform/server/server.go (đổi RequireRole), mọi handler đang dùng RoleManager/RoleCashier/RoleWarehouse (catalog, customer, inventory, order, payment/bank) chỉ sửa tên role và test liên quan; migration 0140–0149 (map MANAGER→OWNER, CASHIER/WAREHOUSE→STAFF, không sửa 0001/0002). Ngưỡng O-17 (staff_max_discount_pct mặc định 5, return_window_days 30, pin_max_attempts 5, pin_lock_minutes 15...) đọc từ bảng settings, chỉ OWNER sửa, ghi audit_logs.

## Acceptance Criteria
- AC1: Migration chạy lại an toàn; user cũ được map đúng; enum chỉ còn OWNER, STAFF (hoặc giữ enum cũ nếu Postgres không cho bỏ giá trị: ghi quyết định và chặn dùng giá trị cũ ở tầng ứng dụng).
- AC2: OWNER đăng nhập mật khẩu → "tin cậy thiết bị" trả device_token; STAFF đăng nhập bằng chọn tên + PIN 4–6 số chỉ khi có device_token hợp lệ; thiếu token → 403.
- AC3: Sai PIN 5 lần → 423 khóa 15 phút (đọc từ settings); đúng PIN sau khi hết khóa vào được; PIN lưu hash (bcrypt), không log.
- AC4: /auth/verify-pin cấp approval_token chỉ cho PIN của OWNER, dùng bảng approval_tokens có sẵn (B-05) qua order.IssueApproval; STAFF PIN không cấp được.
- AC5: STAFF không đọc được unit_cost/lãi/báo cáo giá vốn (403 hoặc ẩn trường), không sửa settings, không tạo/sửa sản phẩm và giá theo ma trận mục 2; test 403 từng nhóm.
- AC6: Toàn bộ test hiện có (catalog, customer, inventory, order, bank) vẫn xanh sau đổi role (cập nhật tên role trong test).
- AC7: /me/home trả nút + số đếm theo role (đơn web chờ, lô cận date; OWNER thêm báo cáo, sổ quỹ, cài đặt); /me/preferences lưu/đọc.

## Test bắt buộc
Integration Postgres thật AC1–AC7; chạy test các package bị đổi role một lần ở cuối.

## Code notes
- Migration: 0140 (cột pin_failed_count/pin_locked_until/default_screen; tạo lại enum user_role = OWNER,STAFF vì Postgres không bỏ được nhãn; MANAGER->OWNER, CASHIER/WAREHOUSE->STAFF; chỉ chạy khi còn nhãn cũ nên chạy lại an toàn; Down là no-op). 0141 (user_devices + seed settings staff_max_discount_pct=5, return_window_days=30, pin_max_attempts=5, pin_lock_minutes=15, ON CONFLICT DO NOTHING). Token JWT mang role cũ bị Parse từ chối (401).
- auth: pin.go (thiết bị, staff-list, LoginPIN, SetPIN, VerifyOwnerPIN), settings.go (SettingInt, UpdateSetting có audit_logs), me.go (preferences, home). Route mới gắn ở server.go: POST /auth/pin, GET /auth/pin/staff-list (header X-Device-Token), POST /auth/verify-pin, GET/POST /auth/devices, DELETE /auth/devices/{id}, PUT /users/{id}/pin, GET/PATCH /me/preferences, GET /me/home, GET /settings, PUT /settings/{key}.
- verify-pin gọi order.IssueApproval qua hàm inject (auth.Handler.Issue) để tránh import vòng auth<->order.
- Ma trận: catalog ghi/inventory complete adjustment/canSeeCost/canBypass/CanSetDebtLimit/allow_past_expiry = chỉ OWNER; customer, order, bank, inventory (receipts, tạo adjustment, đọc) = OWNER+STAFF.
- Giả định tự chọn: (1) /auth/pin chỉ cho STAFF; OWNER luôn dùng mật khẩu, PIN OWNER chỉ để duyệt. (2) verify-pin so PIN với mọi OWNER đang hoạt động; bộ đếm sai/khóa tính trên NGƯỜI GỌI (không ai khóa được OWNER bằng cách đoán); lần sai thứ N (=pin_max_attempts) trả 423 luôn. (3) PIN login cũng dùng chung bộ đếm users.pin_failed_count. (4) Giảm giá STAFF: dùng users.max_discount_pct nếu >0, nếu =0 thì dùng settings.staff_max_discount_pct. return_window_days mới chỉ lưu/đọc (chưa module đổi trả dùng). (5) Settings lưu số nguyên (jsonb number), PUT /settings/{key} chỉ cho 4 khóa O-17, có khoảng hợp lệ. (6) STAFF không chọn được default_screen=DASHBOARD. (7) Tile home: POS, RECEIVE, STOCKTAKE, WEB_ORDERS (đơn WEB status NEW), NEAR_EXPIRY (lô còn hàng HSD < 90 ngày, gồm đã hết hạn), BANK_UNMATCHED; OWNER thêm REPORTS, CASHBOOK, SETTINGS. Chưa có tile chi định kỳ (chưa có bảng).
- Spec issue: openapi chưa có GET /settings và PUT /settings/{key}, và chưa có mã LOCKED/body meta.locked_until; code đã thêm theo hướng trên, plan cần bổ sung vào openapi. "STAFF không đọc báo cáo giá vốn": chưa có endpoint báo cáo nên chỉ kiểm unit_cost ẩn (inventory) và 403 các nhóm ghi.
- TẠM: auth/jwt.go giữ bí danh RoleManager/RoleCashier/RoleWarehouse (= OWNER/STAFF) chỉ để catalog/lookup_test.go của B-03 biên dịch; xóa sau khi B-03 đổi tên role.
- Test cũ: đổi tên role; bỏ các assertion "WAREHOUSE/CASHIER bị 403" không còn đúng theo ma trận mới (customer, order, inventory receipts/adjustments). internal/platform/db/db_test.go (đếm "2 migrations") không thuộc phạm vi, chưa chạy.
- Test mới: internal/platform/auth/b18_test.go (AC1, AC2+3, AC4, AC5, AC7) + auth_test.go (role cũ bị từ chối).
- Sửa theo review: 403 BELOW_COST chỉ kèm `unit_cost` trong meta.lines khi role OWNER; STAFF chỉ thấy item_index/unit_id/unit_price (order/service.go). Test b20_test.go cập nhật: STAFF không thấy khóa unit_cost và không thấy giá trị vốn.

## Test report
Lệnh: docker run --rm -v "D:/SyMaiShop/backend:/src" -v gomod:/go/pkg/mod -w /src -e TEST_DATABASE_URL=... golang:1.23-alpine go test -count=1 -timeout 60m -cover ./... (toàn repo, Postgres 16 thật; lần 1 lỗi hạ tầng Docker "could not import math/bits", chạy lại lần 2 xanh toàn bộ).
Kết quả: PASS. platform/auth coverage 73.4% (package không thuộc nhóm bắt buộc ≥80%), order 89.7%.
Map AC -> test: AC1 `TestAC1_MigrationMapsRoles` (b18_test.go; map role, enum, chạy lại); AC2 `TestAC2_AC3_PinLoginAndLock` (không/sai device_token 403, staff-list, PIN OWNER không login qua /auth/pin, thu hồi thiết bị 403); AC3 cùng test (pin_max_attempts hạ còn 3 -> lần 3 trả 423 LOCKED, PIN đúng khi đang khóa vẫn 423, khóa ~15 phút, hết khóa vào được, pin_hash bcrypt); AC4 `TestAC4_VerifyPin` (approval_token chỉ từ PIN OWNER, hash trong DB, STAFF PIN 403, khóa người gọi sau 5 lần); AC5 `TestAC5_StaffForbiddenMatrix` (403 theo nhóm, settings audit); AC6 các package catalog/customer/inventory/order/bank xanh; AC7 `TestAC7_HomeAndPreferences`.
Test bổ sung (còn thiếu): `backend/internal/order/b18_discount_test.go` `TestB18_StaffMaxDiscountFromSettings` - users.max_discount_pct=0 dùng settings.staff_max_discount_pct: 5% qua, 6% 403 APPROVAL_REQUIRED (kho không đổi); nâng setting=10 -> 6% qua, 11% 403; hạn mức riêng >0 ưu tiên hơn setting. PASS.
Ghi nhận: bí danh RoleManager/RoleCashier/RoleWarehouse trong auth/jwt.go còn tồn tại (code notes "TẠM"), cần xóa sau B-03 (review lưu ý). Không bug.
### Vòng 2 (sau review)
Lệnh: docker run ... golang:1.23-alpine go test -count=1 -timeout 60m -cover ./... (toàn repo, Postgres 16 thật, 2026-12-07). Kết quả: PASS toàn bộ. Coverage: catalog 83.6%, customer 86.2%, inventory 85.1%, order 89.5%, payment/bank 84.2%, shift 77.5%, platform/auth 73.4%, platform/server 97.9%.
- Major unit_cost lộ: `TestB20_BelowCostAndApprovals` kiểm 403 của STAFF không có khóa `unit_cost` và không chứa giá trị vốn (2 chỗ: dòng lon và đơn vị Thùng); `TestB20_RejectionLeavesNoTrace` PASS.
- Không viết được test 'OWNER thấy unit_cost trong 403': OWNER bypass cả giảm giá lẫn dưới vốn nên không bao giờ nhận 403 này; nhánh `p.Role == RoleOwner` ở order/service.go:510-513 là code chết (minor, đề xuất xóa).
## Review
Kết luận: CHANGES_REQUESTED (1 major). Điểm đạt: PIN bcrypt cost 12, không log PIN; device_token 256-bit chỉ lưu sha256, trả 1 lần, thu hồi có hiệu lực; /auth/pin chỉ STAFF; verify-pin chỉ so với PIN OWNER, đếm/khóa trên người gọi, khóa trong TX FOR UPDATE; STAFF tự đổi PIN cần mật khẩu, không đặt PIN người khác; migration 0140 chỉ chạy khi còn nhãn cũ (chạy lại an toàn), 0141 ON CONFLICT; settings chỉ OWNER, có khoảng hợp lệ, audit_logs cùng TX.
- [major] backend/internal/order/service.go:505-516 (meta["lines"] = below, struct belowCostLine service.go:105-110 có `unit_cost`): lỗi 403 APPROVAL_REQUIRED của đơn bán dưới vốn trả giá vốn lô (unit_cost) cho chính STAFF gọi API. Vi phạm AC5 "ẩn unit_cost với STAFF ở mọi endpoint". Đề xuất: bỏ trường unit_cost khỏi meta (chỉ trả item_index/unit_id/unit_price) hoặc chỉ đưa khi Principal.Role==OWNER; thêm test STAFF không thấy unit_cost trong body 403. (Các endpoint khác đã kiểm: inventory batches/alerts dùng canSeeCost; receipt/adjustment chỉ echo giá do chính người gọi nhập; adjustment complete chỉ OWNER.)
- [spec] plan cần bổ sung openapi: GET /settings, PUT /settings/{key}, mã LOCKED + meta.locked_until (đã nêu trong Code notes).
Lưu ý (minor, không chặn): bí danh RoleManager/RoleCashier/RoleWarehouse trong auth/jwt.go phải xóa khi B-03 xong; PIN OWNER 4 số chỉ bị giới hạn theo tài khoản người gọi nên nhiều tài khoản STAFF có thể đoán song song, cân nhắc đếm thêm theo device/IP.

### Review vòng 2 (2026-12-07)
Kết luận: APPROVED. Major unit_cost đã sửa đúng: order/service.go:507-522 chỉ trả unit_cost khi role OWNER, STAFF chỉ nhận item_index/unit_id/unit_price; test STAFF không thấy khóa/giá trị vốn (b20_test.go). Bí danh RoleManager/RoleCashier/RoleWarehouse đã xóa khỏi code. Không còn blocker/major.
- [spec] plan vẫn cần bổ sung openapi: GET /settings, PUT /settings/{key}, mã LOCKED + meta.locked_until.

## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST
- 2026-12-06 test → IN_REVIEW
- 2026-12-06 review → CHANGES_REQUESTED (unit_cost lộ trong 403 below-cost)
- 2026-12-06 code → IN_TEST (review fix: ẩn unit_cost với STAFF)
- 2026-12-07 test → IN_REVIEW
- 2026-12-07 review → DONE (APPROVED)
