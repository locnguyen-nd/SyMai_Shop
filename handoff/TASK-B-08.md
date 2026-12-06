# TASK-B-08: VietQR + webhook ngân hàng
Status: IN_REVIEW | Owner: code | Sprint: W2 | Spec version: v0.3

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
File: `backend/internal/payment/vietqr/{emv.go,handler.go,emv_test.go}`, `backend/internal/payment/bank/{sepay.go,service.go,handler.go,bank_test.go}`; server.go thêm 1 dòng `bank.Mount(...)` (+ import). Không có migration (schema 0001 đã đủ: bank_transactions, payments.bank_txn_id UNIQUE, outbox_events).
Route (dưới /v1): `POST /pos/vietqr`, `POST /webhooks/bank/{provider}` (chỉ `sepay`), `GET /bank-transactions/unmatched`, `POST /bank-transactions/{id}/assign {order_code}` (3 route JWT: OWNER/MANAGER/CASHIER).
Giả định tự chọn:
- Settings: `bank.bin`, `bank.account_no`, `bank.account_name` là JSON string trong bảng `settings`; thiếu bin/account_no -> 503 `BANK_NOT_CONFIGURED`.
- Env: `SEPAY_API_KEY` (header `Authorization: Apikey <key>`) và/hoặc `SEPAY_HMAC_SECRET` (header `X-Signature: sha256=<hex>`, HMAC-SHA256 trên raw body; tên header là giả định). Mọi cơ chế đã cấu hình đều phải đạt; chưa cấu hình cái nào -> 503 (fail-closed), sai -> 401.
- /pos/vietqr: body `{amount, ref}` theo openapi; trả thêm image_url, bank_bin, account_no, account_name. `ref` ASCII in được, 1..25 ký tự (giới hạn tag 62.08); amount <= 0 -> 422.
- Dedup bằng `INSERT ... ON CONFLICT (provider, provider_txn_id) DO NOTHING` trong cùng TX với khớp đơn (request đồng thời chờ unique index nên chỉ 1 payment). Thứ tự khóa: bank_transactions -> orders.
- Khớp: chỉ `transferType=in`; chuẩn hóa nội dung (hoa, bỏ ký tự không phải chữ/số) rồi regex `SM\d{10}`. Đơn CANCELLED/RETURNED hoặc không tồn tại -> "chưa gán". Thừa tiền (kể cả đơn đã PAID): payment ghi đủ số nhận, paid_amount > total, ghi chú `[CK provider/id thừa N đ]` vào orders.note.
- payments.bank_txn_id = `provider:txn_id`; created_by = NULL (webhook) hoặc user gán tay; shift_id NULL.
- Outbox `payment.received` fan-out 3 dòng: channel `sse`, `zalo_bot`, `webpush` (cùng TX); worker chưa có (ngoài phạm vi).
- Giao dịch `out` được lưu nhưng không hiện trong danh sách chưa gán.
- Log chỉ ghi provider, txn_id, duplicate, matched; không log body/số TK/nội dung.
- Test vector payload tính độc lập bằng script CRC16/CCITT-FALSE (check value "123456789" = 29B1).
Spec issue (nhẹ, cho plan): openapi chưa có `GET /bank-transactions/unmatched`, `POST /bank-transactions/{id}/assign`; webhook nằm dưới /v1; settings key `bank.*` và env SEPAY_* chưa mô tả.
## Test report
Lệnh: `docker run --rm -v D:/SyMaiShop/backend:/src -v gomod:/go/pkg/mod -w /src -e TEST_DATABASE_URL=... golang:1.23-alpine go test -count=1 -timeout 60m -cover -v ./internal/payment/...` (Postgres 16 thật). Kết quả: PASS cả 2 package; coverage bank 84.2%, vietqr 50.0% khi đo riêng (handler.go được phủ gián tiếp qua TestVietQREndpoint trong package bank; emv.go phủ gần đủ). Lưu ý: mỗi test integration mất 40–100s (tạo DB + migrate dưới tải nhiều agent) nên cần `-timeout` lớn (mặc định 10m sẽ panic với package bank, 15 test).
Map AC -> test:
- AC1: TestCRC16CheckValue, TestCRC16IndependentVectors (vector 29B1/B915/FFFF + bitwise), TestBuildVector (payload cố định + CRC suffix), TestBuildAmountTagAndCRCSuffix, TestBuildValidation, TestVietQREndpoint (503 BANK_NOT_CONFIGURED khi thiếu settings).
- AC2: TestVietQREndpoint (200 {payload,amount,content}; amount 0/-1, ref rỗng -> 422).
- AC3: TestSecretsVerify, TestWebhookAuth (sai/thiếu key, sai scheme -> 401, không lưu DB), TestWebhookHMACOnly (HMAC thiếu/sai -> 401, đúng -> 200), TestWebhookNotConfiguredFailsClosed (503), TestWebhookDuplicate (3 lần cùng txn -> 1 payment).
- AC4: TestWebhookMatchStatuses (đủ/thiếu/bù/thừa), TestPaidOrderOverpaymentNote (đơn đã PAID + thừa), TestWebhookNoOrderCodeInContent (nội dung không có mã -> chưa gán), TestCancelledOrderStaysUnmatched, TestUnmatchedAndManualAssign, TestWebhookInvalidAmounts (amount 0/âm/chuỗi -> 4xx, không đổi đơn), TestWebhookConcurrentDistinctTxnSameOrder (20 txn khác nhau cùng đơn -> đúng 100000 PAID, 20 payments).
- AC5: TestWebhookConcurrentSameTxn (20 goroutine cùng txn -> 1 payment, 1 bank_txn, 1 outbox sse).
- AC6: KHÔNG có test tự động (chưa có cách bắt log từ app test); kiểm bằng đọc code handler.go:71 chỉ log provider/txn_id/duplicate/matched. Đề xuất review xác nhận.
File test thêm: backend/internal/payment/bank/bank_extra_test.go, backend/internal/payment/vietqr/emv_extra_test.go.
Bug test (không phải bug sản phẩm): emv_test.go TestBuildVector khẳng định "CRC16 trên toàn payload gồm 4 ký tự hex = 0" là sai (hex ASCII không phải byte); đã sửa thành so CRC phần thân với 4 ký tự cuối. Code sản phẩm đúng.
Kết luận: đạt -> IN_REVIEW.
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST (sau khi test xanh)
- 2026-12-06 test → IN_REVIEW
