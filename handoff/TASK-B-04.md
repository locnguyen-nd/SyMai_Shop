# TASK-B-04: Inventory (phiếu nhập, lô/HSD, cảnh báo)
Status: PLANNED | Owner: code | Sprint: W1 | Spec version: v0.3

## Mục tiêu
Phiếu nhập (DRAFT → complete) tạo/cộng stock_batches, ghi stock_movements, cập nhật product_stock trong 1 TX; /inventory/batches, /inventory/alerts, /inventory/adjustments (kiểm kê/điều chỉnh theo lô, lý do bắt buộc). Chỉ phần v0.2/v0.3 đã có trong openapi cho các path này; stocktake scan (B-14) KHÔNG nằm trong task.

## Phạm vi file
backend/internal/inventory/**, thêm đăng ký route trong backend/internal/platform/server/server.go (chỉ thêm), migration dải 0100–0199 nếu cần. Không sửa package catalog (đang có thread khác làm song song): với test dùng INSERT trực tiếp products/product_units.

## Acceptance Criteria
- AC1: Given sản phẩm base Lon, unit Thùng factor=6 When nhập 2 Thùng, batch_code B1, HSD 2027-06-01 và complete Then stock_batches B1 qty_on_hand=12, stock_movements RECEIPT +12, product_stock.qty_on_hand += 12, goods_receipt_items.batch_id gán, unit_cost lô = giá nhập thùng / 6 (làm tròn, ghi quyết định).
- AC2: Given lô cùng (product, batch_code, expiry) đã có When nhập tiếp Then cộng dồn vào lô đó (unique), không tạo lô trùng.
- AC3: complete idempotent: gọi lần 2 không cộng lại (409 hoặc trả kết quả cũ, ghi quyết định); phiếu CANCELLED không complete được.
- AC4: track_expiry=true mà thiếu expiry_date → 422; HSD quá khứ → 422 trừ khi role OWNER/MANAGER có cờ cho phép (ghi quyết định).
- AC5: GET /inventory/alerts trả low_stock (available = on_hand − reserved ≤ min_stock) và near_expiry với bucket EXPIRED/LT_90/LT_180 đúng ranh giới ngày.
- AC6: adjustments: complete cần OWNER/MANAGER, thay đổi qty_on_hand về actual_qty, ghi movement ADJUST (delta), cập nhật product_stock; luôn giữ Σ stock_movements = qty_on_hand mỗi lô.
- AC7: Khóa theo thứ tự product_id rồi lô; test đồng thời 2 phiếu nhập cùng lô không mất cập nhật.
- AC8: unit_cost chỉ trả cho OWNER/MANAGER (ẩn với CASHIER) trong /inventory/batches.

## Test bắt buộc
Integration Postgres thật cho AC1–AC8, kiểm tra bất biến Σ movements = qty_on_hand.

## Code notes
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
