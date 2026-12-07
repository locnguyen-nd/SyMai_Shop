# TASK-S-02: Nhãn sản phẩm – trang quản trị (CRUD, chọn icon/màu, gán, hàng loạt)
Status: PLANNED | Owner: code | Sprint: W2-W3 | Spec version: v0.5 (xem docs/05-ui/storefront-review.md mục 7.4)
Phụ thuộc: TASK-S-01 (API; có thể làm trước trên mock MSW).

## Mục tiêu
Trang "Nhãn sản phẩm" ở admin: danh sách kéo-thả, form thêm/sửa có lưới icon + bảng màu + xem trước card A, công tắc bật/tắt, xóa có cảnh báo; chọn nhãn trong form sản phẩm; gán/gỡ hàng loạt trong danh sách sản phẩm.

## Phạm vi file
frontend/pos/src (trang admin cài đặt/nhãn, form sản phẩm, danh sách sản phẩm), frontend/packages (thư viện icon dùng chung + component `LabelIcon`, `ProductCard` preview), packages/api mock + schema.

## Acceptance Criteria
- AC1: Given OWNER When mở Cài đặt → Nhãn Then thấy 3 nhãn hệ thống, kéo-thả/nút ↑↓ đổi thứ tự và lưu qua PUT /admin/labels/order.
- AC2: Given form thêm nhãn When chọn icon, màu, nhập tên Then bản xem trước card A hiển thị icon đúng màu ngay lập tức; lưu → xuất hiện trong danh sách.
- AC3: Given nhãn đang gán 23 SP When bấm Xóa Then hộp thoại cảnh báo 23 SP, mặc định hành động "Tắt nhãn"; nhãn hệ thống không có nút xóa.
- AC4: Given STAFF Then trang chỉ đọc (không có nút thêm/sửa/xóa/kéo thả).
- AC5: Given form sửa sản phẩm Then chọn nhiều nhãn bằng chip có icon; nhãn tự động hiển thị khóa với ghi chú "Tự động theo hạn dùng".
- AC6: Given chọn 10 SP trong danh sách When "Gán nhãn" Then gọi assign, toast "Đã gán cho 10 sản phẩm"; bộ lọc theo nhãn hoạt động.
- AC7: Responsive 360px → 1920px: drawer desktop, full-screen mobile, mọi nút ≥44px; a11y: lưới icon điều hướng bằng bàn phím, có nhãn đọc màn hình.

## Test bắt buộc
Playwright (360px và 1280px) cho AC1–AC6 trên mock; kiểm thử RBAC STAFF; axe không lỗi nghiêm trọng.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 2,5 ngày FE)
