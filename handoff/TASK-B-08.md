# TASK-B-08: VietQR + webhook ngân hàng
Status: PLANNED | Owner: code | Sprint: W2 | Spec version: v0.3

## Mục tiêu
(1) Sinh payload VietQR EMVCo động (NAPAS 247, số tiền + nội dung = mã đơn) và /pos/vietqr; (2) webhook /webhooks/bank/{provider} (SePay trước) ghi bank_transactions idempotent, khớp mã đơn `SM\d{10}` trong nội dung → tạo payments BANK_TRANSFER, cập nhật orders.paid_amount/payment_status, outbox payment.received; không khớp → "CK chưa gán" (matched_order_id NULL) kèm API liệt kê + gán tay.

## Phạm vi file
backend/internal/payment/vietqr/**, backend/internal/payment/bank/**, 1 dòng đăng ký route trong server.go, migration 0120–0129 nếu cần. Không đụng order/inventory (B-05 làm sau); test webhook dùng INSERT orders trực tiếp.

## Acceptance Criteria
- AC1: Payload EMVCo đúng chuẩn (tag 00,01=12 dynamic,38 GUID A000000727 + BIN + STK + QRIBFTTA, 53=704, 54 amount, 58=VN, 62.08 purpose), CRC16/CCITT-FALSE đúng; có test vector cố định so với giá trị tính tay/đã biết; thông tin ngân hàng lấy từ settings (key bank.*), thiếu cấu hình → 503 rõ ràng.
- AC2: /pos/vietqr trả {payload, amount, content}; amount ≤ 0 → 422.
- AC3: Webhook xác thực API key/HMAC của SePay (cấu hình env), sai → 401; payload trùng provider_txn_id → 200 không ghi 2 lần (UNIQUE).
- AC4: Khớp đơn: đủ tiền → PAID, thiếu → PARTIAL, thừa → PAID + ghi chú; mọi thứ trong 1 TX; không khớp → bản ghi chưa gán.
- AC5: 20 webhook đồng thời cùng provider_txn_id chỉ tạo 1 payment.
- AC6: Không log số tài khoản/payload thô ở mức info.

## Test bắt buộc
Unit CRC + payload; integration Postgres thật cho AC3–AC5.

## Code notes
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
