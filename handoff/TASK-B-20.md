# TASK-B-20: Chặn bán dưới giá vốn + duyệt giảm giá lớn
Status: PLANNED | Owner: code | Sprint: W2 | Spec version: v0.5

## Mục tiêu
Trong checkout POS (backend/internal/order): BR-18 (business-requirements.md) và O-04, O-17. Đã có sẵn từ B-05/B-18: approval_tokens (order/approval.go), auth.verify-pin cấp token cho PIN OWNER, settings staff_max_discount_pct. Chỉ đọc BR-18, O-04, schema cột sold_below_cost nếu có, và code order.

## Phạm vi file
backend/internal/order/** (+ migration 0160–0169 nếu thiếu cột), test liên quan.

## Acceptance Criteria
- AC1: Đơn giá thực của dòng (sau giảm) < giá vốn lô FEFO sẽ xuất (so bằng giá trị cùng đơn vị bán: unit_cost lô × factor), tính trong cùng TX sau khi phân bổ FEFO → 403 APPROVAL_REQUIRED, meta ghi dòng vi phạm; không có thay đổi DB (rollback).
- AC2: Có approval_token hợp lệ của OWNER cho action BELOW_COST (token dùng 1 lần, gắn phiên) → bán được, đơn/dòng ghi sold_below_cost=true và audit_logs (ai duyệt, đơn, dòng, giá, vốn).
- AC3: Dòng quà tặng (is_gift, giá 0) KHÔNG bị chặn (BR-13); mã đơn OWNER bán dưới vốn cũng cần token? Quy tắc: OWNER tự bán dưới vốn không cần token nhưng vẫn ghi sold_below_cost + audit.
- AC4: Luồng giảm giá STAFF dùng staff_max_discount_pct từ settings khi users.max_discount_pct = 0 có test riêng (còn thiếu từ B-18); vượt → 403 APPROVAL_REQUIRED action DISCOUNT_OVER_LIMIT.
- AC5: Đơn cần cả hai duyệt (giảm quá hạn mức và dưới vốn) → trả meta liệt kê đủ action cần token; client gửi nhiều token (mảng) và đơn qua được; mỗi token dùng đúng 1 action.
- AC6: Test không làm hỏng các test order hiện có (chạy package order một lần cuối).

## Test bắt buộc
Integration Postgres thật AC1–AC6, gồm bất biến tồn kho nguyên vẹn khi bị từ chối.

## Code notes
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
