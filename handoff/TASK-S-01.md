# TASK-S-01: Nhãn sản phẩm – backend (DB, CRUD, gán, job AUTO, payload store)
Status: PLANNED | Owner: code | Sprint: W2-W3 | Spec version: v0.5 (chờ luồng spec bump v0.6: schema.sql + openapi.yaml, xem docs/05-ui/storefront-review.md phần 7)

## Mục tiêu
Cho chủ shop cấu hình icon nhãn (Date xa, Tặng quà, Giá thùng…) có CRUD và gán cho sản phẩm; store API trả `labels[]` và `flash` cho card.

## Phạm vi file
backend/migrations/0192_product_labels.sql, backend/internal/catalog/label*.go (hoặc package `label`), backend/queries/*.sql, store handler catalog/home/product/promotions, backend/internal/worker (job AUTO).

## Acceptance Criteria
- AC1: Given OWNER When POST /admin/labels {code:'sale_hot',name:'Hot',icon_key:'flame',color_key:'rose'} Then 201, xuất hiện cuối GET /admin/labels; icon_key không có trong thư viện → 422 ICON_UNKNOWN; code trùng → 409 LABEL_CODE_EXISTS.
- AC2: Given STAFF When POST/PATCH/DELETE /admin/labels Then 403; GET và PUT /admin/products/{id}/labels → 200.
- AC3: Given nhãn gán cho 23 SP When DELETE không force Then 409 LABEL_IN_USE meta.product_count=23; có ?force=true → xóa và gỡ liên kết; nhãn is_system → 403 LABEL_SYSTEM.
- AC4: Given PUT /admin/products/{id}/labels {label_ids:[gift,case_saving]} Then thay toàn bộ liên kết MANUAL, giữ nguyên liên kết AUTO; >6 nhãn → 422.
- AC5: Given POST /admin/labels/{id}/assign {mode:'ADD',filter:{brand_id:5}} Then trả `affected` = số SP đúng hãng, idempotent khi gọi lại.
- AC6: Given nhãn AUTO_FAR_EXPIRY min_months=12 và SP có lô FEFO đầu tiên HSD 14 tháng nữa When job chạy (hoặc sau khi nhập hàng/bán hết lô) Then SP được gắn source=AUTO; lô đầu còn 8 tháng → gỡ.
- AC7: Given GET /store/catalog Then mỗi SP có labels[] (chỉ nhãn is_active, đúng sort_order) và flash {ends_at,sold_qty,qty_limit,server_now} hoặc null; nhãn tắt không xuất hiện.
- AC8: Migration backfill: SP có tag FAR_EXPIRY/GIFT/CASE_SAVING được liên kết đúng và các tag này bị bỏ khỏi products.tags; chạy lại migration không lỗi/không nhân đôi.
- AC9: Mọi thay đổi nhãn/liên kết ghi audit_log.

## Test bắt buộc
Integration Postgres thật cho AC1–AC9, RBAC OWNER/STAFF, giới hạn 20 nhãn bật / 6 nhãn mỗi SP; test hiệu năng catalog: thêm labels không làm query catalog >1 round-trip bổ sung (dùng 1 query gom theo product_id).

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (phụ thuộc: luồng spec cập nhật schema.sql/openapi.yaml; ước lượng 2,5 ngày)
