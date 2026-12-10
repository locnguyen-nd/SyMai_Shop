# TASK-B-25: Sổ quỹ thu chi, chi định kỳ, lãi thực
Status: PLANNED | Owner: code | Sprint: W3-W4 | Spec version: v0.6.2

## Mục tiêu
Ghi thu chi ngoài bán hàng và tính lãi thực tháng. Chỉ đọc: O-13, BR-19, BR-21, ADR-15, schema.sql mục 15 (cash_categories, recurring_expenses, cash_entries, v_cashbook, v_net_profit_month), openapi tag `cash`.

## Phạm vi file
backend/migrations/0210_cashbook.sql, backend/internal/cash/**, backend/internal/worker (job định kỳ), test liên quan.

## Acceptance Criteria
- AC1: Migration 0210 tạo bảng/view đúng schema.sql, seed 12 danh mục; idempotent.
- AC2: `/cash/categories`, `/cash/entries` (Idempotency-Key), `/cash/recurring`: chỉ OWNER (STAFF → 403); chi tiền mặt trong ca tự gắn `shift_id` hiện tại và trừ vào `expected_cash` của B-19.
- AC3: Job 06:00 mỗi ngày sinh phiếu tới hạn: `auto_post=true` → POSTED, ngược lại PENDING chờ `POST /cash/entries/{id}/confirm` với số tiền thật; chạy 2 lần cùng ngày không sinh trùng (UNIQUE recurring_id+entry_date); bỏ lỡ nhiều ngày thì sinh bù.
- AC4: `/reports/cashbook` đúng số dư đầu/cuối kỳ theo CASH/BANK; trả NCC (`supplier_payments`) tính vào quỹ nhưng KHÔNG vào chi phí.
- AC5: `/reports/net-profit` = lãi gộp theo lô + thu khác − chi phí (`is_opex`), đối chiếu tay đúng với dữ liệu mẫu; danh mục `is_opex=false` không tính vào lãi.
- AC6: Chi PENDING hiển thị ở `/me/home` (badge) và nhắc Zalo trong báo cáo ngày; phiếu đã POSTED không sửa, chỉ hủy (CANCELLED) có audit.

## Test bắt buộc
Integration Postgres thật AC1–AC6 với đồng hồ giả cho job; dữ liệu mẫu 1 tháng có bán, nhập, trả NCC, chi thuê/điện/ship.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 1,5 ngày BE; ưu tiên 8; UI sổ quỹ 1,5 ngày thuộc FE)
