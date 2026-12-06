# TASK-B-05: POS checkout FEFO
Status: PLANNED | Owner: code | Sprint: W1-W2 | Spec version: v0.3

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
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → TODO

## Ghi chú plan (2026-12-06, v0.3)
- Dùng lại package inventory (B-04, khóa product_stock theo product_id tăng dần rồi stock_batches FEFO) và customer (B-06: CheckDebtLimit/AddDebt) và payment/vietqr khi có; nếu chưa merge thì viết interface mỏng, KHÔNG sửa các package đó ngoài việc thêm hàm xuất khẩu cần thiết (ghi trong Code notes).
- Phạm vi loại trừ: tích điểm loyalty (B-14), voucher/flash sale (B-13), trả hàng (B-07). Chừa điểm móc (hook) sau COMPLETED để B-14 gắn.
- Idempotency scope 'pos.order' gắn user_id vào request hash (finding review B-01 #4).
- Migration dải 0130–0139 nếu cần.
