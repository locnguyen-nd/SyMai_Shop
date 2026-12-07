# TASK-B-10: Vòng đời đơn web, trừ kho FEFO khi đóng gói, hết hạn giữ chỗ
Status: IN_TEST | Owner: code | Sprint: W2 | Spec version: v0.6.2

## Mục tiêu
`POST /orders/{id}/transition` theo state machine D-01/D-02 và cron hết hạn reservation. Chỉ đọc: D-01, D-02, BR-03, BR-14 (điểm khi COMPLETED), openapi `/orders/{id}/transition`, system-design mục 3.2.

## Phạm vi file
backend/internal/order/transition*.go, backend/internal/inventory (giải phóng reservation, FEFO), backend/internal/worker (cron), test liên quan.

## Acceptance Criteria
- AC1: NEW→CONFIRMED|CANCELLED; CONFIRMED→PACKING|CANCELLED; PACKING→SHIPPING|READY_PICKUP; SHIPPING|READY_PICKUP→COMPLETED. Transition sai → 409 `INVALID_TRANSITION`; dùng `If-Match: <updated_at>` chống ghi đè (409 `CONFLICT`).
- AC2: CONFIRMED→PACKING: trừ kho FEFO (dùng chung `DeductFEFO` của B-05), giải phóng reservation, ghi `order_item_batches`; thiếu hàng thật → 409 INSUFFICIENT_STOCK với `meta.lines[]`, đơn giữ CONFIRMED.
- AC3: CANCELLED từ NEW/CONFIRMED: giải phóng reservation, không đụng tồn thực; hủy sau PACKING chuyển sang luồng trả hàng (B-07), không cho transition thẳng.
- AC4: COMPLETED: ghi thanh toán nếu COD (nhận tiền), gọi hook `AfterComplete` (tích điểm B-14, chỉ khi COMPLETED), cập nhật `product_stats`.
- AC5: Cron mỗi 5 phút hủy reservation quá 24h của đơn chưa CONFIRMED, tự chuyển đơn CANCELLED, ghi `order_status_history` và outbox `order.updated`.
- AC8: Body transition KHÔNG còn `shipping_fee` (BR-25); gửi trường này → bỏ qua/422 theo spec 0.6.3.
- AC6: Mỗi transition ghi `order_status_history` (ai, lúc nào, ghi chú) và outbox `order.updated`; `notify_customer` chỉ tạo sự kiện, gửi do I-02.
- AC7: Hook in phiếu soạn hàng khi CONFIRMED (gọi B-17 nếu máy in bật `auto_print`; nếu B-17 chưa xong để interface rỗng có test).

## Test bắt buộc
Integration Postgres thật AC1–AC6; test đồng thời: 2 người cùng bấm CONFIRMED→PACKING chỉ một thành công; test cron với đồng hồ giả.

## Code notes (code ghi)
Không có migration mới. Code: `backend/internal/order/transition.go` (Service.Transition, ExpireReservations, handler `POST /orders/{id}/transition` OWNER/STAFF, mount trong `order.Mount`), `backend/internal/inventory/reservation.go` (`ReleaseReservations`), `backend/internal/worker/reservations.go` (cron 5 phút, đồng hồ truyền vào), wiring tối thiểu ở `platform/server/server.go` (adapter `order.PackingPrinterFunc` -> `printing.AutoPrintPacking`) và `cmd/symaishop/main.go` (goroutine `worker.RunReservationExpiry`).
- Khóa: orders FOR UPDATE -> product_stock (id tăng dần) -> stock_batches (FEFO, trong DeductFEFO). Người thứ hai trong cuộc đua CONFIRMED->PACKING chờ khóa đơn rồi nhận 409 INVALID_TRANSITION (hoặc CONFLICT nếu gửi If-Match cũ).
- `If-Match` tùy chọn; có thì phải bằng `orders.updated_at` (RFC3339Nano; response đơn nay trả `updated_at` dạng RFC3339Nano, nhận cả dạng có ngoặc kép/W/). Sai -> 409 `CONFLICT`. Body lạ (kể cả `shipping_fee`) -> 422 (DisallowUnknownFields). `to` lạ -> 422. Đơn POS -> 409 INVALID_TRANSITION. Hủy sau PACKING -> 409 INVALID_TRANSITION (detail nhắc dùng luồng trả hàng).
- PACKING: DeductFEFO(refType "order") + `order_item_batches` + `order_items.cogs_amount`/`orders.cogs_amount`, giải phóng reservation (FULFILLED); thiếu hàng -> 409 INSUFFICIENT_STOCK, `meta.lines[]` (line_index theo thứ tự order_items.id, requested_qty/available_qty theo đơn vị bán), rollback nên đơn giữ CONFIRMED.
- CANCELLED (NEW/CONFIRMED): ReleaseReservations(CANCELLED), `cancelled_at`, `cancel_reason`=note; không đụng tồn thực/movement.
- COMPLETED: phần `total - paid_amount` > 0 ghi 1 dòng payments CASH (COD), `paid_amount`=total, `payment_status`=PAID; upsert cộng dồn `product_stats` (job refresh 15 phút sẽ tính lại chuẩn); gọi `Service.AfterComplete` (kiểu `Hook` cũ, `*Order` tối thiểu: ID, Code, Channel, Status, Customer{ID}, Total, PaidAmount, Subtotal, DiscountAmount, COGS()) trong TX, lỗi hook rollback transition.
- AC6: mỗi transition ghi `order_status_history` (changed_by, note) + 3 dòng outbox `order.updated` (zalo_bot, webpush, sse) cùng cách ghi với order.created; payload {order_id, code, from, to, fulfillment, total, notify_customer}, không PII. `notify_customer` mặc định true, chỉ nằm trong payload; I-02 quyết định gửi.
- AC7: `Service.Packing` (interface `PackingPrinter`) gọi khi sang CONFIRMED, trong savepoint (lỗi in không làm hỏng transition); nil = bỏ qua.
- AC5: `ExpireReservations(ctx, now)` chọn đơn WEB `NEW` có reservation chưa giải phóng `expires_at < now` (tối đa 200/lượt), mỗi đơn 1 TX: khóa đơn, kiểm lại, giải phóng (EXPIRED), CANCELLED (`cancel_reason`=RESERVATION_EXPIRED), history (changed_by NULL) + outbox. Đơn CONFIRMED giữ chỗ tới PACKING (không hủy). Chạy lại idempotent.
Spec issue: (1) `orders` không lưu payment_method của đơn web nên COD không phân biệt được với CK: coi mọi phần chưa thu khi COMPLETED là tiền mặt nhận khi giao (shift_id để NULL, không vào két ca). Cần plan quyết định cột `payment_method` hoặc quy tắc. (2) openapi transition chưa mô tả 409 `CONFLICT`/`INSUFFICIENT_STOCK` meta.lines và body 200 (đang trả Order đầy đủ). (3) `Order.updated_at` đổi sang RFC3339Nano để If-Match chính xác (openapi chỉ nói date-time).
Test: `backend/internal/order/transition_test.go` (Postgres thật): vòng đời đầy đủ AC1/2/4/6, INVALID_TRANSITION + If-Match + shipping_fee 422 + hủy sau PACKING + POS, hủy giải phóng giữ chỗ, thiếu hàng giữ CONFIRMED, đồng thời 2 người CONFIRMED->PACKING chỉ 1 thành công, hook in/AfterComplete (kèm rollback), cron với đồng hồ giả (worker.ExpireReservationsOnce).
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 1 ngày; ưu tiên 5; phụ thuộc B-09)
- 2026-12-07 code -> IN_TEST
