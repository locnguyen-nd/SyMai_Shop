# TASK-P-03: Khung chương trình + chương trình B "Quay lấy số" (backend)
Status: IN_TEST | Owner: code | Sprint: W6 | Spec version: v0.7.0

## Mục tiêu
Khung "Chương trình" dùng chung cho A (vòng quay) và B (quay lấy số) và hiện thực đầy đủ B ở backend theo
`docs/01-requirements/promo-gifts-lucky-draw.md` mục 13 (hợp đồng bắt buộc). Bảng `campaign_spins` tạo sẵn cho A, chưa có API cho A.

## Phạm vi file
- `backend/migrations/0280_campaigns.sql` (idempotent, có Down)
- `backend/internal/campaign/` (`campaign.go` helper + Mount, `admin.go` CRUD/activate/prizes/stats, `storeapi.go` take-number/active/my-prize/winners, `numbers.go` numbers/CSV/announce/lookup/fulfill/void/job hết hạn)
- `backend/internal/store/export.go` (xuất `VerifyTurnstile`, `CORS`, `ClientIP`, `Limiter` để dùng lại cơ chế có sẵn)
- `backend/internal/platform/server/server.go` (mount), `backend/cmd/symaishop/main.go` (job `RunExpiry` mỗi giờ)
- `docs/03-database/schema.sql` mục 21 (v0.7.0), `docs/04-api/openapi.yaml` 0.7.0

## Acceptance Criteria
- AC1: Given chương trình NUMBER ACTIVE trong khung giờ, When SĐT hợp lệ gọi take-number kèm consent, Then trả số trong [number_min, number_max] (CSPRNG), `number_text` đệm 0 theo number_max, `already=false`.
- AC2: Given SĐT đã có số, When gọi lại (kể cả viết khác dạng +84, hoặc khi chương trình đang PAUSED), Then trả đúng số cũ `already=true`, không tạo dòng mới.
- AC3: Given 20 SĐT, mỗi SĐT gọi 2 request song song, When chạy đồng thời, Then không số nào trùng, mỗi SĐT đúng 1 số.
- AC4: Given dải 1..3, When 8 SĐT khác nhau lấy số, Then đúng 3 thành công, 5 nhận 409 `NUMBERS_EXHAUSTED`.
- AC5: Given chương trình DRAFT/PAUSED/ngoài khung giờ, When SĐT mới lấy số, Then 409 `CAMPAIGN_NOT_ACTIVE`; thiếu consent hoặc SĐT sai → 422; vượt 5 lần/IP/10 phút hoặc 10 lần/SĐT/ngày → 429; Turnstile xác thực như `/store/orders`.
- AC6: Given chương trình thiếu thể lệ/dải số/giải, When activate, Then 422 `CAMPAIGN_INVALID` kèm `errors[]`; đủ điều kiện → ACTIVE; sai trạng thái → 409.
- AC7: Given ACTIVE, When PATCH trường điều kiện hoặc PUT prizes, Then 409; sửa name/intro/banner/messages/announce_at được.
- AC8: Given giải còn winners=N, When announce bằng `numbers[]` (đúng N) hoặc `random:N`, Then ghi `PENDING_PICKUP`, `used += N`, audit; giải đã công bố → 409 `ALREADY_ANNOUNCED`; số chưa cấp → 422 `NUMBER_NOT_ISSUED`; đặt `announced_at` chương trình khi mọi giải xong.
- AC9: Given đã công bố, When gọi `/winners` và `/my-prize`, Then SĐT/tên che (`09****123`), không lộ SĐT thật; `/active` không lộ weight/stock/ngân sách.
- AC10: Given người trúng PENDING_PICKUP, When STAFF lookup (number+phone / code / phone) rồi fulfill, Then FULFILLED + `fulfilled_by/at` + audit; trao lần 2 → 409; quá hạn → 409 `PRIZE_EXPIRED`; void ghi audit.
- AC11: Given `pickup_days` đã qua, When job `ExpirePickups` chạy, Then PENDING_PICKUP/WON quá hạn → EXPIRED.
- AC12: Given STAFF, When tạo/sửa/kích hoạt/công bố/xuất CSV, Then 403; xem danh sách, tra, trao, hủy được.

## Test bắt buộc
Unit (`campaign_unit_test.go`, chạy được không cần DB): định dạng số, che SĐT/tên, `PickDistinct`, `cryptoRand`, validate tên/giải/chương trình/điều kiện kích hoạt (NUMBER và WHEEL), CSV an toàn, tìm kiếm, hash IP.
Integration (`campaign_integration_test.go`, `testutil.NewApp`, cần `TEST_DATABASE_URL`): activate lỗi + RBAC, luồng take-number + idempotent + rate limit, đồng thời 20 goroutine, hết số, announce/winners/fulfill/void/expire, danh sách/CSV/stats, thay giải + `PRIZE_IN_USE`.

## Code notes
- Cấp số: 1 transaction; `pg_advisory_xact_lock(hashtextextended('campaign:<id>:<phone>'))` để mỗi SĐT một số; chọn ngẫu nhiên trong dải khi còn thưa (<50% đã cấp, tối đa 6 lần), sau đó bốc ngẫu nhiên thứ tự k trong các số còn trống (`generate_series` + `NOT EXISTS`, vẫn CSPRNG); `INSERT … ON CONFLICT DO NOTHING` rồi thử lại khi trùng (tối đa 50 lần); đếm `free <= 0` → 409 `NUMBERS_EXHAUSTED`. Dải tối đa 1.000.000 số.
- Gọi lại cùng SĐT được kiểm TRƯỚC khi kiểm trạng thái chương trình (khách vẫn xem lại số khi đang PAUSED/ENDED).
- announce: khóa theo thứ tự campaign → prize → campaign_numbers (id tăng dần); random bằng Fisher-Yates từng phần với CSPRNG trên các số đã cấp, chưa trúng, chưa VOID.
- Số giải công bố phải đúng `winners` của giải (one-shot, không công bố lại).
- Turnstile/CORS/rate limiter dùng lại của `internal/store` qua `export.go`; limiter trong bộ nhớ như `/store/orders` (reset khi restart, mỗi instance riêng).
- Lookup trả `{items:[…]}` (mảng) vì một SĐT có thể có nhiều giải; kèm `id` để gọi fulfill/void.
- `GET /store/campaigns/active` ngoài chương trình đang chạy còn trả NUMBER đã công bố trong 30 ngày để trang `/lay-so/ket-qua` biết id (giả định, đổi được).
- `/winners` hiện người trúng theo từng giải ngay khi công bố (không chờ mọi giải xong); `announced` = mọi giải đã công bố.
- `numbers.csv` chỉ OWNER vì có SĐT thật; STAFF xem danh sách (SĐT đầy đủ) để tra cứu ở quầy.
- ip_hash = 16 ký tự hex đầu của sha256("campaign:<id>:<ip>"); `/stats.suspicious_ips` = số IP đã lấy ≥ 3 số (cảnh báo, không chặn).
- `campaign_spins`, `earn_tiers`, ngân sách và `ActivationErrors` cho WHEEL đã có nhưng chưa có endpoint `check/spin` (việc của A).

## Test report
(chưa có, test ghi). Môi trường code không có Docker/Postgres: chỉ chạy được `go build ./...`, `go vet ./...`, `gofmt`, unit test của package `campaign`/`store`/`server`; test tích hợp đã viết nhưng CHƯA chạy (tự skip khi thiếu `TEST_DATABASE_URL`). Migration 0280 chưa chạy thử trên Postgres: cần chạy `scripts/dev.sh migrate` và `go test ./internal/campaign/` trên DB thật trước khi review. `golangci-lint` cũng chưa chạy.

## Review
(chưa có)

## Spec issue
- Mục 13 nói `my-prize` trả `{"number"|null,"prize":{...}|null,"state"}`: đã thêm `number_text`, `announced`, `announce_at` để client dựng thông báo "chưa trúng"; không phá hợp đồng.
- Mục 13 không nêu role cho announce/CSV: chọn OWNER (CSV chứa SĐT thật).
- Rate limit 5 lần/IP/10 phút có thể chặn nhiều khách dùng chung wifi tại shop: có `Config.IPLimit/IPWindow/PhoneDayLimit` nhưng chưa nối biến môi trường; plan cân nhắc.

## Changelog trạng thái
- 2026-12-08 plan → PLANNED (giao qua yêu cầu trực tiếp)
- 2026-12-08 code → IN_TEST (build/vet/unit PASS; integration + migration chưa chạy do không có Postgres)
