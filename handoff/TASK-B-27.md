# TASK-B-27: Đặt hàng NCC từ danh sách sắp hết, nhận hàng thành phiếu nhập
Status: PLANNED | Owner: code | Sprint: W3-W4 | Spec version: v0.6.2

## Mục tiêu
Tạo đơn đặt hàng NCC (PO) từ danh sách sắp hết và biến hàng về thành phiếu nhập nháp. Chỉ đọc: O-15, BR-22, schema.sql mục 15 (purchase_orders, purchase_order_items, goods_receipts.po_id/po_item_id), openapi tag `purchasing`, B-04 (phiếu nhập), `v_low_stock`, `product_stats`, `v_last_receipt_item`.

## Phạm vi file
backend/migrations/0220_purchase_orders.sql, backend/internal/purchasing/**, test liên quan.

## Acceptance Criteria
- AC1: Migration 0220 tạo `po_status`, `purchase_orders`, `purchase_order_items`, cột `po_id`/`scan_id`/`po_item_id` trên goods_receipts/items; idempotent.
- AC2: `POST /purchase-orders/from-low-stock`: nhóm SP theo NCC của lần nhập gần nhất; SL gợi ý = ceil(tốc độ bán 30 ngày/ngày × cover_days) − tồn − đang đặt (BR-22), làm tròn lên theo đơn vị nhập lần trước; SP chưa từng nhập → NCC trống để chọn tay; trả nhiều PO DRAFT.
- AC3: CRUD PO (DRAFT sửa được; SENT khóa số lượng, chỉ ghi chú); `POST /purchase-orders/{id}/send` → SENT, trả `text` dán Zalo và `pdf_url`.
- AC4: `POST /purchase-orders/{id}/receive` tạo phiếu nhập DRAFT điền sẵn (đơn vị, SL, giá ước tính) với `po_id`/`po_item_id`; một PO nhiều phiếu nhập; hoàn tất phiếu nhập cộng `received_base_qty`: thiếu → PARTIAL, đủ → RECEIVED.
- AC5: Hủy PO chỉ khi chưa nhận (409 nếu có phiếu nhập hoàn tất); tồn "đang đặt" = Σ(base_qty − received) của SENT/PARTIAL xuất hiện trong `/inventory/alerts`.
- AC6: STAFF được xem/nhận hàng, không thấy `est_unit_cost`; OWNER tạo/gửi/hủy.

## Test bắt buộc
Integration Postgres thật AC1–AC6, gồm nhận hàng 2 lần (PARTIAL → RECEIVED) và phiếu nhập hủy không cộng nhận.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 1,5 ngày BE; ưu tiên 9)
