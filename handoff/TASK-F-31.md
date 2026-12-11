# TASK-F-31: POS: xuất hóa đơn, trạng thái, in bill
Status: PLANNED | Owner: code (FE) | Sprint: W4 | Spec version: v0.8

## Mục tiêu
POS: xuất hóa đơn, trạng thái, in bill. Chỉ đọc: einvoice.md mục 9; docs/05-ui/wireframes.md (POS thanh toán); TASK-B-17 (template in).

## Phạm vi file
frontend/pos/**, backend/internal/print/** (template bill, phối hợp BE).

## Acceptance Criteria
- AC1: Màn thanh toán có hàng 'Xuất hóa đơn' (theo mode), nhập MST/tên công ty/địa chỉ/email, tự điền khi khách có invoice_info; mặc định 'Bán cho người tiêu dùng'.
- AC2: Sau thanh toán chip trạng thái Đang phát hành / Đã có HĐ số / Lỗi sẽ thử lại, không chặn đơn kế tiếp; cập nhật bằng polling 3s tối đa 30s.
- AC3: Bill K80/K58 hiện ký hiệu, số hóa đơn, mã tra cứu và QR lookup_url khi có; chờ tối đa 3s trước khi in; 'In lại' có số hóa đơn; không vỡ dấu.
- AC4: Chi tiết đơn có khối Hóa đơn (PDF, thay thế/thử lại cho OWNER, STAFF chỉ xem).
- AC5: Responsive 390×844, 768×1024, 1366×768; hoạt động bình thường khi cờ `einvoice` tắt (ẩn toàn bộ).

## Test bắt buộc
Playwright 3 viewport: bán + xuất HĐ + in lại với backend mock; ảnh chụp bill.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-11 plan → PLANNED (docs/06-integrations/einvoice.md)
