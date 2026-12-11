# TASK-B-32: Nối hóa đơn vào checkout POS và đơn web
Status: PLANNED | Owner: code | Sprint: W4 | Spec version: v0.8

## Mục tiêu
Nối hóa đơn vào checkout POS và đơn web. Chỉ đọc: einvoice.md mục 7 (BR-26..28), 8; TASK-B-05, B-10 (state machine), openapi POS/Store order schemas.

## Phạm vi file
backend/internal/order/**, backend/internal/store/**, backend/internal/customer/** (invoice_info), migration dùng chung 0300.

## Acceptance Criteria
- AC1: `POST /pos/orders` nhận `einvoice:{wanted,buyer}`; Enqueue trong cùng TX với đơn; lỗi hóa đơn KHÔNG làm hỏng checkout; p95 /pos/orders không tăng quá 10ms.
- AC2: Đơn web: Enqueue khi chuyển COMPLETED (state machine B-10); `POST /store/orders` nhận `einvoice_buyer` tuỳ chọn; CANCELLED trước COMPLETED không lập.
- AC3: `Order.einvoice` trả trong GET /orders, /orders/{id}; `GET /store/orders/{code}/einvoice` (mã đơn + 4 số cuối SĐT) trả lookup_url.
- AC4: Lưu/đọc `customers.invoice_info`; tìm khách trả sẵn MST khi có.
- AC5: Mode ON_REQUEST: chỉ lập khi `wanted`; có thể yêu cầu sau khi bán (POST /orders/{id}/einvoice) trong 24h hoặc đến hạn luật cho phép (setting `einvoice_request_days`).
- AC6: Tin báo link hóa đơn qua Zalo Bot/Messenger best-effort khi ISSUED với đơn web (không ZNS).

## Test bắt buộc
Integration: đơn POS tiền mặt, CK, ghi nợ, có voucher/điểm/quà tặng đều ra tổng bằng orders.total; đơn web COMPLETED; ON_REQUEST; checkout vẫn thành công khi cờ tắt/mock lỗi.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-11 plan → PLANNED (docs/06-integrations/einvoice.md)
