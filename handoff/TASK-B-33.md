# TASK-B-33: Trả hàng → hóa đơn thay thế/điều chỉnh, báo cáo
Status: PLANNED | Owner: code | Sprint: W4 | Spec version: v0.8

## Mục tiêu
Trả hàng → hóa đơn thay thế/điều chỉnh, báo cáo. Chỉ đọc: einvoice.md mục 7 (BR-29, 30), 8; TASK-B-07; schema order_returns.

## Phạm vi file
backend/internal/order/return*.go, backend/internal/einvoice/**, backend/internal/report/**.

## Acceptance Criteria
- AC1: Trả hàng đơn đã ISSUED sinh bản ghi REPLACE (trả một phần: dòng còn lại; trả toàn phần: theo kết luận E-01) hoặc ADJUST, `parent_id`, `return_id`; đơn chưa ISSUED (PENDING/SUBMITTED) → hủy bản ghi cũ/tạo lại không gọi nhà cung cấp hai lần.
- AC2: `POST /einvoices/{id}/replace` (OWNER, lý do bắt buộc, audit) để sửa người mua.
- AC3: Mỗi lần trả hàng tiếp theo trên cùng đơn dùng hóa đơn hiện hành mới nhất làm gốc; reference_code `-R{n}`/`-A{n}` duy nhất.
- AC4: `GET /reports/einvoice` đúng số hóa đơn phát hành/ngày, tổng, chưa phát hành, NEEDS_ACTION, hạn mức còn lại.
- AC5: Trả hàng không bị chặn khi nhà cung cấp lỗi; hóa đơn thay thế vào hàng đợi.

## Test bắt buộc
Integration với driver mock: trả một phần, trả toàn phần, trả 2 lần liên tiếp, trả khi hóa đơn còn PENDING.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-11 plan → PLANNED (docs/06-integrations/einvoice.md)
