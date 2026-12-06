# TASK-B-05: POS checkout FEFO
Status: IN_TEST | Owner: code | Sprint: W1-W2 | Spec version: v0.3

## Mục tiêu
Hiện thực `POST /v1/pos/orders` theo openapi.yaml: validate giá → trừ kho FEFO → ghi đơn/thanh toán/công nợ → outbox, trong 1 transaction.

## Phạm vi file
backend/internal/order/, backend/internal/inventory/fefo.go, backend/internal/payment/, backend/queries/*.sql

## Acceptance Criteria
- AC1: Given lô A (HSD 20/12/26, 3 Lon) và lô B (HSD 01/03/27, 5 Lon) When bán 1 Thùng (6 Lon) Then xuất A=3, B=3; order_item_batches có 2 dòng; tồn A=0, B=2.
- AC2: Given lô X hết hạn hôm qua (9 Lon) và tồn còn lại 2 Lon When bán 3 Lon Then 409 INSUFFICIENT_STOCK, không thay đổi DB.
- AC3: Given 20 request đồng thời mỗi request bán 1 Lon, tồn 10 When chạy Then đúng 10 thành công, 10 nhận 409, tồn = 0, không deadlock.
- AC4: Given cùng Idempotency-Key gửi 2 lần When lần 2 Then trả lại response lần 1, không tạo đơn thứ 2.
- AC5: Given CASHIER max_discount 5% When giảm 10% không có approval_token Then 403 APPROVAL_REQUIRED.
- AC6: Given payments CASH 500k + DEBT 300k cho khách hạn mức 200k When thanh toán Then 403 DEBT_LIMIT_EXCEEDED.
- AC7: cogs_amount đơn = Σ(base_qty × unit_cost lô).
- AC8: p95 < 150ms với đơn 5 dòng trên VPS 1 vCPU.

## Test bắt buộc
Integration (Postgres 16 thật) cho AC1–AC7; benchmark AC8.

## Code notes
- File: `backend/internal/order/{model,service,handler,approval}.go`, `backend/internal/inventory/fefo.go` (mới: `DeductFEFO`, `LockProducts`, `InsufficientStockError`), `backend/migrations/0130_approval_tokens.sql`, test `backend/internal/order/order_test.go`; `server.go` thêm 1 dòng `order.Mount`.
- Luồng TX: validate -> (pre-TX) đọc đơn vị/giá, max_discount_pct -> TX: consume approval giảm giá -> khóa product_stock tăng dần -> (nếu DEBT) `customer.CheckDebtLimit` -> insert orders (mã tạm) -> `DeductFEFO` (khóa lô theo product_id, expiry NULLS LAST, received_at, id; bỏ lô hết hạn/is_blocked; 1 movement SALE/lô; product_stock = Σ lô) -> order_items/order_item_batches/payments (batch pgx) -> `customer.AddDebt` -> status history -> sinh mã SMyyMMddNNNN qua daily_counters ở cuối TX -> outbox `order.created` (channel sse) -> `Service.AfterComplete` hooks (điểm móc B-14).
- Thứ tự khóa: product_stock -> stock_batches -> customers -> daily_counters (tránh deadlock KEY SHARE/FOR UPDATE trên customers).
- Giả định đã chọn: (1) idempotency scope = `pos.order:<user_id>` (cách ly theo user, thay vì đưa user_id vào hash vì middleware platform không đổi); (2) OWNER/MANAGER không bị giới hạn giảm giá và bỏ qua hạn mức nợ; CASHIER vượt `users.max_discount_pct` (tổng giảm dòng + đơn so với tổng gốc, so sánh số nguyên) cần `approval_token` action DISCOUNT_OVER_LIMIT, vượt hạn mức nợ cần DEBT_OVER_LIMIT; 1 token chỉ cho 1 action nên đơn cần cả hai sẽ bị 403; (3) chưa có endpoint /auth/verify-pin: thêm bảng `approval_tokens` (0130, lưu sha256, TTL 2 phút, dùng 1 lần, consume trong TX đơn) và hàm `order.IssueApproval` để task auth gắn vào; (4) voucher_code/points_redeem != 0 trả 422 "not supported yet" (B-13/B-14); (5) payments gồm cả dòng DEBT (method DEBT); payment_status PAID/PARTIAL/UNPAID theo phần không-nợ; amount phải > 0 nên đơn tổng 0đ không hỗ trợ; (6) khách không SĐT ghi nợ -> 422 CUSTOMER_PHONE_REQUIRED; (7) response không trả cogs.
- Spec issue: openapi chưa liệt kê mã INSUFFICIENT_STOCK/PRICE_CHANGED/APPROVAL_REQUIRED trong enum Problem.code đầy đủ cho 403 (APPROVAL_REQUIRED có) - không chặn; plan-3-weeks B-06 ghi vượt hạn mức -> APPROVAL_REQUIRED nhưng AC6 yêu cầu DEBT_LIMIT_EXCEEDED: đã theo AC6.
- AC8: `TestAC8_LatencyFiveLines` đo p95 100 đơn 5 dòng; ngưỡng 150ms chỉ assert khi `BENCH_STRICT=1`. Trên máy dev đang quá tải (nhiều agent) đo được p95 ~2.7s nên KHÔNG kết luận được; cần đo lại trên VPS.
- Test AC4 đồng thời: request chờ quá 10s của idempotency middleware (máy chậm) có thể nhận 409 "đang xử lý"; test chấp nhận và chỉ đòi 1 đơn duy nhất.
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 code → IN_TEST
- 2026-12-06 plan → TODO

## Ghi chú plan (2026-12-06, v0.3)
- Dùng lại package inventory (B-04, khóa product_stock theo product_id tăng dần rồi stock_batches FEFO) và customer (B-06: CheckDebtLimit/AddDebt) và payment/vietqr khi có; nếu chưa merge thì viết interface mỏng, KHÔNG sửa các package đó ngoài việc thêm hàm xuất khẩu cần thiết (ghi trong Code notes).
- Phạm vi loại trừ: tích điểm loyalty (B-14), voucher/flash sale (B-13), trả hàng (B-07). Chừa điểm móc (hook) sau COMPLETED để B-14 gắn.
- Idempotency scope 'pos.order' gắn user_id vào request hash (finding review B-01 #4).
- Migration dải 0130–0139 nếu cần.
