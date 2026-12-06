# TASK-B-02: Catalog API
Status: PLANNED | Owner: code | Sprint: W1 | Spec version: v0.3

## Mục tiêu
CRUD products + product_units + barcodes, brands, categories, presign R2 theo openapi.yaml (/products, /products/{id}, /products/{id}/images/presign, brands, categories nếu có trong spec; nếu thiếu endpoint brands/categories thì ghi Spec issue và làm tối thiểu GET/POST).

## Phạm vi file
backend/internal/catalog/**, backend/queries (nếu dùng sqlc), thêm đăng ký route trong backend/internal/platform/server/server.go (chỉ thêm, không đổi logic khác). Migration mới (nếu cần) đặt dải 0100–0199.

## Acceptance Criteria
- AC1: Given POST /products với units có đúng 1 is_base (factor=1) When gửi Then 201, lưu product + units + barcodes trong 1 TX. Thiếu/ thừa unit base → 422 VALIDATION_ERROR.
- AC2: Given barcode đã tồn tại (ở bất kỳ unit) When tạo/sửa Then 409 CONFLICT (hoặc PHONE... không) với meta chỉ ra barcode trùng; SKU trùng → 409.
- AC3: PUT /products/{id} đồng bộ units (thêm/sửa/xóa mềm unit đã dùng trong order_items không được xóa cứng → 409).
- AC4: GET /products?q=&brand_id=&category_id=&is_active= phân trang cursor; q dùng search_text (unaccent). Role CASHIER không thấy giá nhập (không có trong Product).
- AC5: Chỉ OWNER/MANAGER tạo/sửa; CASHIER/WAREHOUSE đọc được; không token 401.
- AC6: presign trả put_url R2 (S3-compatible SigV4, TTL 5 phút, key p/{id}/{uuid}-{size}.webp), content_type chỉ image/webp; cấu hình R2 qua env, thiếu cấu hình → 503 rõ ràng, không crash.
- AC7: slug sinh từ name không dấu, unique (thêm hậu tố nếu trùng).

## Test bắt buộc
Integration Postgres thật cho AC1–AC5, AC7; unit cho ký presign (AC6).

## Code notes
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
