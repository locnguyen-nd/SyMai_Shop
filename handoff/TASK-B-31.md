# TASK-B-31: Lõi hóa đơn điện tử: migration, Provider, worker, API
Status: PLANNED | Owner: code | Sprint: W3 | Spec version: v0.8

## Mục tiêu
Lõi hóa đơn điện tử: migration, Provider, worker, API. Chỉ đọc: einvoice.md mục 5–8; schema.sql mục outbox_events/orders/order_returns; openapi tag orders; TASK-I-02 (outbox) để dùng lại kênh báo OWNER.

## Phạm vi file
backend/migrations/0300_einvoices.sql, backend/internal/einvoice/** (provider.go, mock, service, worker, handler), backend/internal/platform/auth/settings.go (khóa mới), docs/04-api/openapi.yaml + docs/03-database/schema.sql (đồng bộ spec 0.8.0).

## Acceptance Criteria
- AC1: Migration 0300 theo einvoice.md mục 6, idempotent, chạy 2 lần an toàn; schema.sql/openapi đồng bộ (0.8.0, tag einvoice, schemas Einvoice, EinvoiceBuyer).
- AC2: `Provider` interface + driver `mock` (kịch bản: thành công, chậm, lỗi 5xx, QUOTA, trùng reference); service `Enqueue(ctx, tx, orderID)` chạy TRONG TX đơn, tạo 1 bản ghi ISSUE duy nhất/đơn (unique index), kiểm Σ dòng = orders.total, lệch → NEEDS_ACTION.
- AC3: Worker claim `FOR UPDATE SKIP LOCKED`, PENDING→SUBMITTED→ISSUED; lỗi tạm thời backoff 10s/1m/5m/30m/2h tối đa 12 lần → FAILED; lỗi nghiệp vụ không retry → NEEDS_ACTION; mất kết nối sau khi gửi thì Check theo reference_code trước khi gửi lại; 2 worker không phát hành trùng.
- AC4: Job đối soát 23:30: đơn COMPLETED từ `einvoice_start_date` chưa có hóa đơn (mode ALL) hoặc `einvoice_wanted` (ON_REQUEST) → enqueue; chạy 2 lần không trùng. Job 07:00 gọi Usage, cảnh báo < 10% hoặc < 100.
- AC5: API mục 8 (GET/POST /orders/{id}/einvoice, retry, replace, list, pdf proxy), phân quyền OWNER/STAFF, Idempotency-Key, mã lỗi đúng; cờ `einvoice` tắt → enqueue không làm gì, API 409 EINVOICE_NOT_ENABLED.
- AC6: Settings mới (mode, provider, env, token secret che ***, series, start_date, model) qua /settings, không có trong /settings/public; audit khi đổi.
- AC7: Báo OWNER qua outbox cho `einvoice.failed` và `einvoice.quota_low` (không spam: gộp theo ngày).

## Test bắt buộc
Integration Postgres thật cho AC1–AC7 với driver mock và đồng hồ giả; test đồng thời 20 goroutine enqueue cùng đơn; test crash giữa SUBMITTED và Check.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-11 plan → PLANNED (docs/06-integrations/einvoice.md)
