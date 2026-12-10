# TASK-B-29: API cho giao diện đang chờ (orders list, báo cáo bán hàng, cài đặt, người dùng)
Status: PLANNED | Owner: code | Sprint: W2 | Spec version: v0.6.2

## Mục tiêu
Hiện thực các endpoint thread giao diện đang gọi mock/404: `GET /orders`, `GET /orders/{id}`, `GET /orders/lookup`, `GET /reports/sales`, `GET/PATCH /settings`, `GET /settings/public`, `/users*`. Chỉ đọc đúng các path trong openapi.yaml, schemas Order, Settings, User, UserInput, BR-20, O-16, O-17.

## Phạm vi file
backend/internal/order/ (query + handler đọc), backend/internal/report/ (mới), backend/internal/platform/settings/**, backend/internal/user/ (hoặc auth), backend/queries/*.sql, test liên quan.

## Acceptance Criteria
- AC1: `GET /orders` lọc channel/status/from/to/q (mã đơn, SĐT, tên), phân trang cursor; STAFF không thấy `cogs_amount`/giá vốn.
- AC2: `GET /orders/lookup?q|phone|date` tìm hóa đơn cho đổi trả (O-03); `GET /orders/{id}` trả dòng + lô đã xuất (ẩn unit_cost với STAFF).
- AC3: `GET /reports/sales` group_by day|channel|method|product, chỉ OWNER; doanh thu trừ phần trả hàng; số khớp tổng `orders.total` COMPLETED trong kỳ.
- AC4: `GET/PATCH /settings` OWNER, `additionalProperties:false`; khóa lạ 400; flag đổi có hiệu lực ngay (cache ≤ 5s); `GET /settings/public` không cần auth, cache 60s, chỉ chứa trường công khai.
- AC7: Seed thông tin shop thật vào `settings` bằng migration `0184_seed_shop_settings.sql` (ON CONFLICT DO NOTHING, không ghi đè nếu OWNER đã sửa): shop_name "Sỹ Mai Shop", shop_owner_name "Nguyễn Thị Mai", shop_address "Thị Tứ Thọ Thành - Yên Thành - Nghệ An", shop_phone, shop_facebook_name "Nguyễn Mai", shop_facebook_url (xem schema.sql) (giá trị đúng như schema.sql cuối file), ocr_provider gemini, ocr_model gemini-2.5-flash-lite, ocr_daily_limit 30, shop_hours/shop_zalo_url/shop_messenger_url rỗng; `/settings/public` trả các trường công khai này; hóa đơn (B-17) và footer storefront đọc từ đây, không hard-code. Voucher kind chỉ PERCENT|AMOUNT (BR-25), mọi nơi bỏ FREESHIP/free_shipping.
- AC5: `/users` GET/POST, `GET/PATCH /users/{id}`, `PUT /users/{id}/password`, `POST /users/{id}/pin/unlock`: không hạ/khóa OWNER cuối cùng (409); vô hiệu hóa → thu hồi phiên + thiết bị PIN; STAFF gọi → 403.
- AC6: `/auth/pin` sai quá giới hạn → 423 `LOCKED` (đã có trong B-28, thêm test e2e ở đây nếu thiếu).

## Test bắt buộc
Integration Postgres thật AC1–AC6 + RBAC OWNER/STAFF cho từng endpoint.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 2 ngày; ưu tiên 1)
