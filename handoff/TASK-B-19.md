# TASK-B-19: Chốt ca và đối soát két (BE)
Status: DONE | Owner: code | Sprint: W2 | Spec version: v0.5

## Mục tiêu
Mở/đóng ca, expected_cash, chênh lệch + lý do, nhập theo mệnh giá, chi/thu tiền mặt trong ca (cash_entries), báo cáo ca. Chỉ đọc: BR-19 và O-01 trong docs/01-requirements/business-requirements.md; bảng shifts/cash_entries (và cột generated variance) trong docs/03-database/schema.sql; path /pos/shifts/*, /cash-entries* trong docs/04-api/openapi.yaml. Hợp nhất B-09 (đã gồm trong phiếu này).

## Phạm vi file
backend/internal/shift/** (hoặc payment/shift), 1 dòng route trong server.go; migration 0150–0159 nếu schema v0.5 chưa có đủ trong 0001/0002 (không sửa file cũ). Đơn POS (B-05) gắn shift_id của ca đang mở của người bán nếu có: chỉ thêm tối thiểu vào order/service.go, ghi Code notes.

## Acceptance Criteria
- AC1: Mỗi user chỉ 1 ca mở; mở ca khi đã có ca mở → 409.
- AC2: expected_cash = opening_cash + Σ payments CASH của ca (trừ hoàn tiền) + cash_entries IN − OUT của ca (BR-19), có test số cụ thể.
- AC3: Đóng ca: variance = closing_cash − expected_cash; variance ≠ 0 bắt buộc variance_reason (422 nếu thiếu); ca đã đóng không sửa được (409).
- AC4: Nhập theo mệnh giá (các tờ 500k…1k) → tổng closing_cash tính ở server, sai tổng → 422.
- AC5: Chi tiền mặt trong ca (cash_entries OUT có lý do) trừ đúng; không ghi vào ca đã đóng.
- AC6: Báo cáo ca (JSON): doanh thu theo phương thức, số đơn, chênh lệch; ghi outbox event shift.closed (kênh zalo_bot/sse) trong cùng TX, không gọi HTTP ngoài.
- AC7: STAFF chỉ thao tác ca của mình; OWNER xem mọi ca. (Nếu B-18 chưa xong dùng role hiện hành, ghi Code notes.)

## Test bắt buộc
Integration Postgres thật AC1–AC7, gồm đóng ca đồng thời 2 request.

## Code notes
- Migration `0150_shift_close.sql` (idempotent): schema v0.5 chưa có trong migration nên thêm cột `shifts.cash_count/variance_reason/variance(generated)`, unique index 1 ca mở/user, và tạo `cash_direction/cash_account`, `cash_categories`, `recurring_expenses`, `cash_entries` (đúng schema.sql, IF NOT EXISTS) + seed 2 danh mục "Chi khác"(OUT, id 1) / "Thu khác"(IN). Task O-13 sau này cần tái dùng, không tạo lại.
- Package `backend/internal/shift` (service/handler/test); route trong server.go 1 dòng + import. Role dùng OWNER/STAFF (B-18 đã đổi). Endpoint: POST /pos/shifts/open, GET /pos/shifts/current, GET /pos/shifts (STAFF chỉ ca mình; OWNER lọc user_id, has_variance=true), GET /pos/shifts/{id} (báo cáo), POST /pos/shifts/{id}/close, POST/GET /cash-entries (GET cần shift_id). openapi chỉ có /pos/shifts/open|close và /cash/entries; các path còn lại và /cash-entries là bổ sung — Spec issue nhỏ cho plan: thống nhất /cash/entries vs /cash-entries.
- Giả định: OWNER chỉ xem ca người khác, đóng ca chỉ chính chủ (403 nếu khác). Thu/chi TIỀN MẶT bắt buộc có ca mở của chính người ghi (409 NO_OPEN_SHIFT), gắn shift_id; khóa hàng ca FOR UPDATE nên không ghi vào ca đang đóng. Chi BANK chỉ OWNER, không gắn ca. OUT bắt buộc `note` (lý do). Danh mục phải đúng hướng và active. Idempotency-Key cho /cash-entries theo user (scope cash.entry:<uid>); open/close không bắt buộc key (đóng đã an toàn nhờ khóa).
- closing_cash có thể bỏ nếu có cash_count (server tính tổng); có cả hai mà lệch → 422. Mệnh giá hợp lệ 500k…1k. Outbox `shift.closed` 2 dòng (zalo_bot, sse), payload không chứa PII.
- order/service.go: chỉ thêm `FOR SHARE` vào truy vấn ca mở (gắn shift_id đã có từ B-05) để đóng ca (FOR UPDATE) chờ đơn đang tạo xong, expected_cash không sót thanh toán. gofmt -w cũng đã chạy trên vài file order/server (chỉ định dạng).
- Báo cáo: revenue_by_method = Σ payments theo phương thức (hoàn trừ vào), order_count = đơn khác CANCELLED gắn ca.
- Sửa theo review: thu nợ (customer.PayDebt) lấy ca mở bằng `... FOR SHARE` như order/service.go. Test `TestPayDebtVsShiftClose` (customer/shift_race_test.go): 20 vòng thu nợ TM đồng thời đóng ca, payment gắn ca phải nằm trong expected_cash.

## Test report
Lệnh: docker run --rm -v "D:/SyMaiShop/backend:/src" -v gomod:/go/pkg/mod -w /src -e TEST_DATABASE_URL=... golang:1.23-alpine go test -count=1 -timeout 60m -cover ./... (toàn repo, Postgres 16 thật; lần 1 lỗi hạ tầng Docker "could not import math/bits", chạy lại lần 2 xanh toàn bộ).
Kết quả: PASS. shift coverage 77.5%.
Map AC -> test (backend/internal/shift/shift_test.go `TestShift`): AC1 `AC1 one open shift per user` (409 SHIFT_OPEN, mở lại sau đóng); AC2 `AC2 expected_cash and AC5 cash entries` (500k + 300k - 50k hoàn + IN 20k - OUT 120k - 5k = 645.000; BANK/DEBT không tính; idempotent replay không ghi 2 lần); AC3 `AC3/AC4/AC6 close` + `AC3 variance with reason and AC6 report` (lệch thiếu lý do 422, có lý do diff/variance đúng, đóng lại 409); AC4 cùng subtest (sai tổng mệnh giá 422, mệnh giá lạ 422) + `TestCountTotal`; AC5 (OUT thiếu lý do/sai hướng/amount 0 -> 422, ghi vào ca đóng 409 NO_OPEN_SHIFT); AC6 (revenue_by_method, order_count loại CANCELLED, outbox shift.closed 2 kênh zalo_bot/sse); AC7 `AC7 authz`. Đóng ca đồng thời 2 request: đúng 1x200 + 1x409, outbox đúng 2 dòng.
Không thêm test; không bug.
### Vòng 2 (sau review)
Lệnh: docker run ... golang:1.23-alpine go test -count=1 -timeout 60m -cover ./... (toàn repo, Postgres 16 thật, 2026-12-07). Kết quả: PASS toàn bộ. Coverage: catalog 83.6%, customer 86.2%, inventory 85.1%, order 89.5%, payment/bank 84.2%, shift 77.5%, platform/auth 73.4%, platform/server 97.9%.
- Major race thu nợ vs đóng ca: thêm test xác định (customer/shift_race_test.go): `TestPayDebtWaitsForShiftCloseLock` (giữ FOR UPDATE ca, PayDebt phải chờ khóa, sau commit đóng ca payment không gắn vào ca đã đóng) và `TestShiftCloseWaitsForInflightPayment` (giữ FOR SHARE, đóng ca phải chờ, expected_cash gồm payment 50.000). Cả hai PASS; `TestPayDebtVsShiftClose` (20 vòng) giữ làm stress, vẫn PASS.
## Review
Kết luận: CHANGES_REQUESTED (1 major). Điểm đạt: expected_cash = opening + Σ payments CASH (hoàn là số âm) + IN − OUT cash_entries CASH POSTED, đúng BR-19 (service.go:98-106, 242), variance sinh cột DB; đóng ca khóa `shifts FOR UPDATE`, kiểm owner rồi closed_at, test đồng thời 2 request đạt; unique index 1 ca mở/user; order dùng FOR SHARE ca nên đóng ca chờ đơn đang tạo; cash entry khóa ca FOR UPDATE; STAFF chỉ xem ca/phiếu của mình, OWNER xem tất cả (Report/List/ListEntries); outbox cùng TX; migration 0150 idempotent.
- [major] backend/internal/customer/service.go:449-452 (thu nợ khách): lấy ca mở bằng SELECT thường, không FOR SHARE, trong khi INSERT payments (CASH) gắn shift_id ở :460-463. Nếu đóng ca commit giữa hai bước, payment gắn vào ca đã đóng và không vào expected_cash (két lệch tiền, vi phạm AC5 "không ghi vào ca đã đóng"). Đề xuất: thêm `FOR SHARE` vào truy vấn ca ở :451 (như order/service.go:423) và test đồng thời thu nợ tiền mặt vs đóng ca.
Lưu ý (minor): plan thống nhất /cash/entries vs /cash-entries trong openapi.

### Review vòng 2 (2026-12-07)
Kết luận: APPROVED. Major đã sửa đúng: customer/service.go:451 lấy ca mở FOR SHARE như order/service.go:423, nên đóng ca (FOR UPDATE) chờ thu nợ đang chạy và ngược lại; có test xác định (TestPayDebtWaitsForShiftCloseLock, TestShiftCloseWaitsForInflightPayment) và stress 20 vòng. Không còn blocker/major.

## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST
- 2026-12-06 test → IN_REVIEW
- 2026-12-06 review → CHANGES_REQUESTED (thu nợ chưa FOR SHARE ca)
- 2026-12-06 code → IN_TEST (review fix: FOR SHARE ca khi thu nợ)
- 2026-12-07 test → IN_REVIEW
- 2026-12-07 review → DONE (APPROVED)
