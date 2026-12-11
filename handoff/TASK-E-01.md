# TASK-E-01: Chốt loại hóa đơn, đăng ký thuế, PoC sandbox HĐĐT
Status: PLANNED | Owner: người dùng + code | Sprint: W2 (11–18/12) | Spec version: v0.8

## Mục tiêu
Chốt loại hóa đơn, đăng ký thuế, PoC sandbox HĐĐT. Chỉ đọc: docs/06-integrations/einvoice.md mục 2, 3, 11; https://developer.sepay.vn (eInvoice API: Xác thực, Sandbox, Tạo hóa đơn, Điều chỉnh/Thay thế, Tải hóa đơn).

## Phạm vi file
backend/internal/einvoice/poc (script Go hoặc curl, bỏ sau khi xong), docs/06-integrations/einvoice.md (cập nhật kết quả).

## Acceptance Criteria
- AC1 (người dùng): xác nhận loại hình (hộ/DN), MST, số đơn/ngày; hỏi thuế cơ sở/kế toán 2 câu ở einvoice.md mục 11.2 và ghi câu trả lời vào Q17/Q19.
- AC2 (người dùng): mua gói + đăng ký HĐĐT (Mẫu 01/ĐKTĐ-HĐĐT) qua SePay; có token sandbox (cho dev) trước 14/12; token production sau khi thuế chấp nhận, trước 02/01.
- AC3 (dev): chạy sandbox đủ chuỗi token → provider-accounts → create → check → issue → check → chi tiết/PDF → replace → adjust, ghi request/response mẫu (che dữ liệu) vào einvoice.md phụ lục.
- AC4 (dev): trả lời (a) gói có phát hành được hóa đơn từ máy tính tiền không ký số hay chỉ hóa đơn có mã (b) hủy/thay thế có tính phí (c) trả hàng toàn phần xử lý bằng thay thế 0đ hay điều chỉnh (d) webhook có không, thời gian xử lý issue thực tế (e) ngày lập sau 00:00. Nếu SePay không đáp ứng (a) → đề xuất nhà cung cấp B (Viettel/MISA/Tingee) và dừng B-34.

## Test bắt buộc
Chạy tay trên sandbox; không có test tự động.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-11 plan → PLANNED (docs/06-integrations/einvoice.md)
