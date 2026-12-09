# TASK-P-04: Chương trình A "Vòng quay may mắn theo SĐT" (backend)
Status: IN_TEST | Owner: code | Sprint: W6 | Spec version: v0.7.1

## Mục tiêu
Hiện thực backend chương trình A (WHEEL) trên khung P-03: check/spin công khai, giải thưởng VOUCHER/POINTS/PHYSICAL, ngân sách, thống kê và danh sách lượt cho admin. Spec: `docs/01-requirements/promo-gifts-lucky-draw.md` mục 2, 5, 6, 7, 11, 14.

## Phạm vi file
- `backend/migrations/0281_wheel.sql` (idempotent, có Down)
- `backend/internal/campaign/wheel.go` (đơn đủ điều kiện, check, spin, voucher/điểm, my-prize WHEEL, spins, stats), sửa `admin.go`, `storeapi.go`, `campaign.go` (route + idempotency), `internal/platform/server/server.go`
- Test: `wheel_unit_test.go`, `wheel_integration_test.go`
- `docs/03-database/schema.sql` v0.7.1, `docs/04-api/openapi.yaml` 0.7.1, spec mục 14

## Acceptance Criteria
- AC1: Given SĐT có 1 đơn POS đã thanh toán trong 24h đủ ngưỡng, When check, Then `spins_available=1`; When spin, Then 1 lượt, đơn đó không cho lượt nữa (409 `NO_SPIN_AVAILABLE`).
- AC2: Given 20 request spin song song cùng SĐT với 1 đơn, Then đúng 1 thành công, 1 dòng `campaign_spins`.
- AC3: Given cùng `Idempotency-Key`, When gọi lại, Then trả lại kết quả cũ, không quay thêm. Thiếu key → 422.
- AC4: Given đơn quá `order_window_hours`, chưa thanh toán (POS UNPAID/PARTIAL, web chưa COMPLETED), đã hủy, kênh không nằm trong `channels`, SĐT nhân viên/chủ shop, Then không có lượt, phản hồi chung.
- AC5: Given giải hết `stock` hoặc vượt `total_budget`/`daily_budget`, Then lượt rơi về giải NONE; `used`, `spent_budget` không vượt.
- AC6: Given bậc `earn_tiers` [{200k:1},{500k:2}], max_spins_per_phone, max_spins_per_phone_day, Then số lượt đúng bậc và bị chặn theo trần.
- AC7: Given giải VOUCHER, Then tạo voucher 1 lần gắn SĐT (`allowed_phone`), hạn theo `voucher_valid_days`; POINTS cộng `loyalty_ledger` + `points_balance`; PHYSICAL có `pickup_code` 8 ký tự + `pickup_expires_at`, state PENDING_PICKUP.
- AC8: Given STAFF, When lookup theo mã/SĐT rồi fulfill/void kind=spin, Then ghi audit + `fulfilled_by`; trao lần 2 → 409; quá hạn → 409 `PRIZE_EXPIRED`.
- AC9: Given activate WHEEL, Then kiểm tổng weight = 100, có NONE, total_budget > 0, thể lệ không rỗng; body `expected_spins` trả `warnings[]` khi chi phí kỳ vọng × số lượt vượt ngân sách.
- AC10: `/stats` WHEEL có expected_cost_per_spin, spins, wins, win_rate, spent/remaining; `GET /admin/campaigns/{id}/spins` phân trang; `my-prize` WHEEL trả `spins[]`; `/active` không lộ weight/stock/ngân sách nhưng có ô NONE cho vòng quay.

## Test bắt buộc
Unit (`wheel_unit_test.go`, chạy được không cần DB): TierSpins, SpinsAvailable, PickPrize (trọng số, phân bố, fallback tồn/ngân sách tổng/ngày, thiếu NONE), PrizeAvailable, ExpectedCostPerSpin, ActivationWarnings, RandCode, DayStart, ActivationErrors WHEEL, voucher PERCENT ≤ 100.
Integration (`wheel_integration_test.go`, cần `TEST_DATABASE_URL`): 1 đơn 1 lượt, HTTP + idempotency replay, 20 goroutine cùng SĐT, bậc nhiều lượt + trần ngày, quy tắc đủ điều kiện (quá 24h, chưa thanh toán, kênh, hủy, nhân viên, SĐT shop, PAUSED), web COMPLETED, hết tồn, hết ngân sách, trần ngày, 20 SĐT song song không vượt tồn/ngân sách, giải POINTS, admin stats/spins/lookup/fulfill/expire/my-prize/active, activate warnings.

## Code notes
- Thứ tự khóa trong spin: advisory lock `campaign:<id>:<phone>` → `campaigns` FOR UPDATE (serial hóa spent_budget) → `campaign_prizes` FOR UPDATE theo id tăng dần. Idempotency dùng middleware `idempotency.Store` scope `campaign.spin` (Turnstile chỉ chạy ở lần đầu, replay không tốn token).
- Chọn giải: gieo trên TOÀN BỘ weight; giải trúng mà hết tồn/ngân sách → NONE (không dồn xác suất sang giải khác, tránh tăng chi phí). Khác nhẹ so với mô tả "chọn trong các giải còn tồn", ghi để plan xác nhận.
- Một đơn nhiều lượt: bỏ `UNIQUE(campaign_id, order_id)` (0280) thay bằng `UNIQUE(campaign_id, order_id, spin_no)`; mục 6 spec ghi UNIQUE theo đơn nhưng mâu thuẫn với "số lượt theo bậc".
- Mốc thời gian đơn: `COALESCE(completed_at, created_at)` (POS tạo đơn đã có completed_at; COD web set completed_at khi giao xong). Không có cột `paid_at`.
- Giá trị tính ngưỡng = `orders.total` trừ dòng SP `promo_excluded`. Cột `products.promo_excluded` thuộc TASK-P-02 (nhánh khác) nên code kiểm `information_schema` lúc chạy; chưa có cột thì bỏ qua phần trừ.
- POINTS: bảng `loyalty_ledger` có sẵn ở main nên cộng thật (type `ADJUST`, kèm order_id) + `customers.points_balance`; SĐT chưa có hồ sơ khách thì tạo khách tối thiểu (tên lấy từ đơn). `campaign_spins.points_granted` ghi lại.
- Voucher quà: usage_limit=1, per_phone_limit=1, không public, kênh WEB+POS, `allowed_phone`=SĐT, mã `VQ`+8 ký tự dễ đọc. Với PERCENT, `max_discount` = `value_vnd` của giải. Việc kiểm `allowed_phone` khi áp voucher ở checkout chưa có trong nhánh này (voucher checkout là B-13): cần bổ sung khi làm B-13.
- NONE/VOUCHER/POINTS ghi state `FULFILLED` ngay (không có người trao); PHYSICAL `PENDING_PICKUP`. Void spin không hoàn tồn/ngân sách (giữ dấu vết); plan cân nhắc nếu muốn hoàn.
- `/store/campaigns/active` trả cả ô NONE cho WHEEL (cần để vẽ vòng và `wheel_index`); NUMBER vẫn chỉ trả giải thật.
- "Ngày" cho trần ngày/ngân sách ngày = ngày lịch ICT (UTC+7).
- Lỗi chung khi hết lượt: 409 `NO_SPIN_AVAILABLE` (không nêu lý do). `Campaign.warnings[]` chỉ xuất hiện ở phản hồi activate.
- Mount đổi chữ ký: `campaign.Mount(r, svc, tm, idem)`.

## Test report
(chưa có, test ghi). Môi trường code không có Postgres: chạy được `go build ./...`, `go vet ./...`, `gofmt -l`, `go test ./internal/campaign/ ./internal/store/ ./internal/platform/...` (unit PASS). Test tích hợp và migration 0281 CHƯA chạy (tự skip khi thiếu `TEST_DATABASE_URL`); cần `scripts/dev.sh migrate` rồi `go test ./internal/campaign/` trên DB thật. `golangci-lint`, `go test -race` chưa chạy.

## Review
(chưa có)

## Spec issue
- Mục 6 `UNIQUE(campaign_id, order_id)` mâu thuẫn bậc nhiều lượt: đã đổi thành thêm `spin_no` (migration 0281, schema v0.7.1).
- Mục 2.1 nói "chọn giải trong các giải còn tồn/ngân sách": đã hiện thực bằng gieo toàn bộ rồi fallback NONE (xem Code notes).
- Rate limit 5/IP/10 phút có thể chặn nhiều khách chung wifi tại shop (như P-03).

## Changelog trạng thái
- 2026-12-08 plan → PLANNED (giao qua yêu cầu trực tiếp)
- 2026-12-08 code → IN_TEST (build/vet/unit PASS; integration + migration chưa chạy do không có Postgres)
