# TASK-B-24: Lịch sử khách khi quét SĐT + tìm kiếm ưu tiên bán chạy
Status: PLANNED | Owner: code | Sprint: W2 | Spec version: v0.5

## Mục tiêu
O-10, O-11 trong docs/01-requirements/business-requirements.md; path /customers/lookup, /customers/{id}/history trong openapi.yaml; bảng product_stats trong schema.sql (nếu chưa có migration thì tạo ở 0170–0179). Mở rộng B-03 (/pos/lookup: backend/internal/catalog/lookup.go, hằng lookupOrder) và B-06 (customer).

## Acceptance Criteria
- AC1: GET /customers/lookup?phone= (nhận 0xxx/+84) trả khách + tóm tắt: số dư nợ, tổng chi tiêu, số đơn, lần mua gần nhất, 5 sản phẩm mua nhiều nhất; không có khách → 404; p95 < 50ms với seed 5k khách.
- AC2: GET /customers/{id}/history phân trang keyset: danh sách đơn (mã, ngày, tổng, trạng thái) và dòng hàng của từng đơn; chỉ đơn của khách đó.
- AC3: product_stats (product_id, sold_qty_30d, last_sold_at, cập nhật idempotent theo đơn trong TX bán hoặc job định kỳ: chọn cách đơn giản nhất, ghi quyết định) và /pos/lookup xếp: khớp nguyên cụm → bán chạy (sold_qty_30d giảm dần) → similarity; sản phẩm hết tồn (available = 0) xuống cuối.
- AC4: "mej 0" vẫn trả đúng Meiji 0 (không hồi quy B-03); test xếp hạng: SP bán chạy lên trước SP cùng mức khớp.
- AC5: STAFF và OWNER dùng được; không token 401; không lộ giá vốn.

## Test bắt buộc
Integration Postgres thật AC1–AC5; chạy package catalog + customer + order (nếu sửa order) MỘT lần cuối.

## Code notes
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
