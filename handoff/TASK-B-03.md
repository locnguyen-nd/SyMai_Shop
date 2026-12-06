# TASK-B-03: Tìm kiếm không dấu /pos/lookup
Status: PLANNED | Owner: code | Sprint: W1 | Spec version: v0.5

## Mục tiêu
GET /pos/lookup?barcode= hoặc ?q= theo openapi (SellableUnit). Thuật toán: docs/03-database/database-design.md mục 3.2 (token regex subsequence từ đầu từ, ORDER theo khớp nguyên cụm rồi similarity). Quét barcode: PK lookup bảng barcodes. Trả available_base_qty = qty_on_hand − qty_reserved, nearest_expiry (lô FEFO đầu tiên còn hạn), image_url. Xếp hạng theo bán chạy (B-24) KHÔNG làm ở đây; để hàm sắp xếp dễ mở rộng.

## Phạm vi file
backend/internal/catalog/lookup*.go (hoặc backend/internal/pos/lookup), 1 dòng route trong server.go. Không migration trừ khi cần index.

## Acceptance Criteria
- AC1: "mej 0" → chỉ Sữa Meiji số 0 (không khớp Meiji số 9, Merries, Morinaga) trên seed test.
- AC2: Mã vạch của đơn vị Thùng trả đúng unit_id Thùng + giá Thùng; mã không tồn tại → 404 NOT_FOUND.
- AC3: q rỗng/ký tự đặc biệt regex được escape, không lỗi 500; giới hạn 20 kết quả.
- AC4: Sản phẩm is_active=false hoặc đơn vị is_sellable=false không xuất hiện.
- AC5: p95 < 50ms với 5k SKU seed (đo bằng test p95 trong cùng package, assert chỉ khi BENCH_STRICT=1).
- AC6: Mọi role đăng nhập dùng được; không token 401.

## Test bắt buộc
Integration Postgres thật cho AC1–AC4, AC6; đo AC5.

## Code notes
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
