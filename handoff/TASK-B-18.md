# TASK-B-18: Roles OWNER/STAFF + PIN + thiết bị tin cậy
Status: PLANNED | Owner: code | Sprint: W2 | Spec version: v0.5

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
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
