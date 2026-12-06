# TASK-B-20: Chặn bán dưới giá vốn + duyệt giảm giá lớn
Status: IN_TEST | Owner: test | Sprint: W2 | Spec version: v0.5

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
- Migration `0160_below_cost_approval.sql` (idempotent): thêm `orders.approved_by/approval_reason`, `order_items.sold_below_cost` (có trong schema.sql v0.5 nhưng chưa có migration); mở CHECK `approval_tokens.action` thêm `BELOW_COST`. `auth/pin.go` thêm `BELOW_COST` vào whitelist action của /auth/verify-pin (sửa 1 dòng ngoài `order/**`, cần để OWNER cấp token).
- `order/service.go`: việc từ chối do thiếu duyệt dời vào TX (sau FEFO) để meta liệt kê đủ action: 403 `APPROVAL_REQUIRED`, `meta.actions` (thứ tự DISCOUNT_OVER_LIMIT, BELOW_COST), `meta.lines` [{item_index, unit_id, unit_price, unit_cost}], `meta.max_discount_pct`. Rollback giữ nguyên kho và token chưa tiêu.
- Input: `approval_token` (cũ) + mảng `approval_tokens` (tối đa 5); `approvalSet.take` gán mỗi token cho đúng 1 action. DEBT_OVER_LIMIT dùng chung bộ token.
- Giả định: (1) đơn giá thực = (line_total − phần giảm cấp đơn chia theo tỉ lệ line_total, dư vào dòng cuối) / qty; (2) vi phạm nếu thấp hơn vốn của BẤT KỲ lô FEFO dòng đó xuất (unit_cost × factor, so chéo `net < qty×factor×cost`, không bình quân gia quyền) — chặt hơn, an toàn cho shop; bằng vốn không bị chặn; (3) dòng quà tặng nhận diện bằng giá đơn vị = 0 (input POS hiện chưa có is_gift); (4) OWNER không cần token: ghi cờ + audit với approver = chính OWNER; STAFF có token: audit user_id = người duyệt, after.seller_id = người bán; (5) `orders.approved_by` = người duyệt cuối cùng, `approval_reason` = danh sách action (vd "DISCOUNT_OVER_LIMIT,BELOW_COST"); audit thêm cho cả duyệt giảm giá (`order.approve_discount`) và nợ (`order.approve_debt_over_limit`).
- AC4: test `b18_discount_test.go` đã có từ B-18; bổ sung kiểm meta action + audit trong `b20_test.go`.
- Test: `order/b20_test.go` (TestB20_BelowCostAndApprovals, 1 DB, 6 subtest cho AC1–AC5).
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST (gofmt/vet sạch; go test ./internal/order/... ok 304s; ./internal/platform/auth/... ok)
