# TASK-B-07: Trả hàng theo hóa đơn, hoàn đúng lô
Status: PLANNED | Owner: code | Sprint: W2 | Spec version: v0.6.2

## Mục tiêu
`POST/GET /orders/{id}/returns` theo spec: trả một phần/toàn bộ, hoàn kho đúng lô đã xuất, hoàn tiền hoặc giảm nợ, hoàn/thu hồi điểm. Chỉ đọc: O-03, BR-07, BR-14, schema.sql mục 19 (order_returns, order_return_items), `order_item_batches.returned_qty`, openapi `/orders/{id}/returns`, `/auth/verify-pin` (RETURN_OVER_WINDOW).

## Phạm vi file
backend/migrations/0182_order_returns.sql, backend/internal/order/return*.go, backend/internal/inventory (hoàn lô), backend/internal/customer (giảm nợ), backend/internal/shift (hoàn tiền mặt), test liên quan.

## Acceptance Criteria
- AC1: Trả 2 trong 6 Lon của dòng đã xuất từ lô A=3, B=3 → hoàn theo thứ tự ngược FEFO: B trước (lô xuất sau cùng), `returned_qty` đúng, `stock_batches.qty_on_hand` và `product_stock` tăng đúng lô, 1 `stock_movements` RETURN mỗi lô.
- AC2: Lô đã hết hạn: hàng vẫn hoàn vào lô gốc nhưng ghi `is_blocked`/giữ nguyên chặn bán (BR-07), không biến lô thành bán được.
- AC3: `refund_amount` = tỉ lệ `line_total` (đã giảm) theo qty trả, làm tròn xuống, dòng cuối nhận phần dư; Σ trả không vượt `order_items.line_total`; trả quá số lượng còn lại → 409.
- AC4: `refund_method` CASH → ghi payment âm vào ca đang mở (trừ expected_cash); BANK_TRANSFER → payment âm; DEBT → giảm nợ khách (ledger RETURN), khách phải có hồ sơ.
- AC5: Trả hết mọi dòng → `orders.status = RETURNED`; trả một phần giữ COMPLETED, `returned_amount` cộng dồn; báo cáo lãi theo lô (`v_batch_profit`) giảm đúng.
- AC6: Quá `return_window_days` (settings, mặc định 30) cần `approval_token` action `RETURN_OVER_WINDOW`, thiếu → 403 APPROVAL_REQUIRED; STAFF không thấy giá vốn trong phản hồi.
- AC7: Điểm: thu hồi điểm đã cộng theo tỉ lệ (REVERSE) nếu đã có B-14; chưa có B-14 thì để hook `AfterReturn` rỗng, ghi trong Code notes.
- AC8: Idempotency-Key bắt buộc; gửi lại cùng key trả lại phản hồi cũ. Thứ tự khóa: product_stock → customers → stock_batches (xem STATUS-backend, tránh deadlock).

## Test bắt buộc
Integration Postgres thật AC1–AC8, gồm 10 request trả đồng thời cùng dòng không vượt số lượng, tồn kho nguyên vẹn khi bị từ chối.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 1,5 ngày; ưu tiên 2; UI đổi trả là F-03b)
- AC8 (v0.6.7, BR-26): giảm giá cấp đơn phân bổ theo tỉ lệ giá trị dòng (`floor`, dòng cuối nhận dư); hoàn dòng = `line_total − share` theo tỉ lệ SL, lần trả cuối của dòng nhận phần dư; Σ hoàn mọi dòng = số khách đã trả, không bao giờ vượt. Ghi `order_return_items.order_discount_share`. Test: đơn 3 dòng có voucher, trả từng phần rồi trả hết → tổng hoàn = số đã trả.
- AC9: mã lỗi 409 RETURN_QTY_EXCEEDED / ORDER_NOT_RETURNABLE / NO_OPEN_SHIFT, 422 khi DEBT mà đơn không có khách (đã có trong openapi 0.6.7).
