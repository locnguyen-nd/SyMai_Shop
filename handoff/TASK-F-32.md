# TASK-F-32: Admin: trang Hóa đơn điện tử, Cài đặt, storefront
Status: PLANNED | Owner: code (FE) | Sprint: W4 | Spec version: v0.8

## Mục tiêu
Admin: trang Hóa đơn điện tử, Cài đặt, storefront. Chỉ đọc: einvoice.md mục 9; openapi tag einvoice; frontend/admin cấu trúc Cài đặt.

## Phạm vi file
frontend/admin/**, frontend/storefront/**.

## Acceptance Criteria
- AC1: Trang 'Hóa đơn điện tử': bảng (số, đơn, khách, tiền, trạng thái, lỗi), lọc, thẻ 'Cần xử lý', nút Thử lại/Thay thế/Tải PDF, thử lại hàng loạt, hiển thị hạn mức còn lại.
- AC2: Cài đặt HĐĐT: chọn mode, nhà cung cấp, môi trường (sandbox/prod, cảnh báo đỏ khi prod), nhập token (ẩn), series, ngày bắt đầu, nút 'Kiểm tra kết nối'; chỉ OWNER.
- AC3: Storefront checkout: mục tuỳ chọn 'Xuất hóa đơn công ty' (MST, tên, địa chỉ, email, validate MST 10/13 số); trang tra cứu đơn có link tải hóa đơn khi ISSUED.
- AC4: Báo cáo/Dashboard OWNER: số HĐ lỗi/chưa phát hành hiển thị badge.
- AC5: Responsive đủ 3 viewport.

## Test bắt buộc
Playwright: luồng nhập token mock + kiểm tra kết nối, danh sách có lọc, đặt hàng web có yêu cầu HĐ.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-11 plan → PLANNED (docs/06-integrations/einvoice.md)
