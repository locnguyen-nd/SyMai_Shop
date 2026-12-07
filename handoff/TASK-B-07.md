# TASK-B-07: Trả hàng theo hóa đơn, hoàn đúng lô
Status: IN_TEST | Owner: test | Sprint: W2 | Spec version: v0.6.2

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
- Migration `backend/migrations/0182_order_returns.sql` (CREATE ... IF NOT EXISTS, ADD COLUMN IF NOT EXISTS; đúng schema.sql mục 19).
- `backend/internal/order/return.go`: `Service.CreateReturn/ListReturns`, handler `POST|GET /orders/{id}/returns` (đăng ký trong `order.Mount`, không sửa `platform/server`; idempotency scope `order.return:<user_id>`). Quyền OWNER/STAFF; response không có giá vốn.
- `backend/internal/inventory/restore.go`: `RestoreToBatches` (khóa product_stock -> lô theo product,expiry,id; 1 movement RETURN mỗi lô; lô hết hạn bị set `is_blocked=true`, lô đang khóa giữ nguyên; product_stock = Σ lô). `backend/internal/customer/service.go`: `LockCustomer`, `ReduceDebtForReturn` (ledger RETURN âm).
- Thứ tự khóa: product_stock -> customers (chỉ DEBT) -> orders FOR UPDATE -> stock_batches -> daily_counters (scope `return`, mã `TH<yyMMdd><NNNN>`).
- Hoàn lô: ngược FEFO (expiry DESC NULLS FIRST, received_at DESC, id DESC) trong số còn trả được của `order_item_batches` (base_qty - returned_qty).
- Hoàn tiền: tỉ lệ floor(line_total*qty_lũy_kế/qty) trừ phần đã hoàn; lần trả làm dòng đơn hết hàng nhận phần dư. CASH cần ca đang mở của người thao tác (409 NO_OPEN_SHIFT), ghi payment âm vào ca; BANK_TRANSFER payment âm; DEBT ledger RETURN, đơn phải có khách (422).
- Quá `return_window_days` (tính từ `completed_at`): STAFF cần `approval_token` RETURN_OVER_WINDOW (thiếu/sai/đã dùng -> 403 APPROVAL_REQUIRED, meta.actions); OWNER tự duyệt (approved_by = chính OWNER). Quá số lượng -> 409 `RETURN_QTY_EXCEEDED`; đơn không COMPLETED -> 409 `ORDER_NOT_RETURNABLE`.
- AC7: hook `Service.AfterReturn []ReturnHook` (trả số điểm thu hồi) hiện RỖNG vì chưa có B-14; `points_reversed` = 0.
- Giả định / Spec issue: (1) refund tính theo `order_items.line_total` (chỉ giảm theo dòng) đúng AC3; giảm giá cấp đơn (`orders.discount_amount`) KHÔNG phân bổ nên có thể hoàn nhiều hơn khách đã trả: plan cần quyết định. (2) openapi chưa nêu mã lỗi 409 mới và 422 cho DEBT không khách. (3) Trả hết -> RETURNED nên đơn rời `v_batch_profit` (view chỉ lấy COMPLETED); trả một phần giảm qty qua `returned_qty`.
- Test: `backend/internal/order/return_test.go` (AC1-AC8, 10 request đồng thời cùng dòng). `go build ./...` bị chặn tạm thời do package printing của B-17 chưa có lúc đầu.
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 1,5 ngày; ưu tiên 2; UI đổi trả là F-03b)
- 2026-12-07 code → IN_TEST
