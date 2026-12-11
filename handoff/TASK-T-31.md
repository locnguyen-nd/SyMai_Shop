# TASK-T-31: Test E2E, UAT và chuyển production HĐĐT
Status: PLANNED | Owner: test | Sprint: W5 (04–09/01) | Spec version: v0.8

## Mục tiêu
Test E2E, UAT và chuyển production HĐĐT. Chỉ đọc: einvoice.md mục 10, 12; phiếu B-31..B-34, F-31, F-32.

## Phạm vi file
docs/ (báo cáo), không sửa code (lỗi chuyển phiếu sửa).

## Acceptance Criteria
- AC1: E2E sandbox thật: đơn POS tiền mặt/CK/ghi nợ/có khuyến mãi, đơn web COD, trả một phần và toàn phần, mất mạng giữa chừng, hết gói (giả lập).
- AC2: Đối chiếu 20 hóa đơn mẫu: số tiền, dòng hàng, người mua, PDF.
- AC3: Tải: 3 POS cùng bán 50 đơn/10 phút, hàng đợi đều, POS không chậm.
- AC4: Danh sách kiểm production (token, series = C27 vì đã sang năm 2027, địa điểm, ngày lập, ngày bắt đầu), thử 1 hóa đơn thật 1.000đ ngày 09/01 và kế hoạch rollback (tắt cờ).
- AC5: Báo cáo T-31 ở handoff; mọi lỗi mức cao đã đóng trước 08/01.

## Test bắt buộc
Chính phiếu này là phiếu test.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-11 plan → PLANNED (docs/06-integrations/einvoice.md)
