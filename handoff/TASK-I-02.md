# TASK-I-02: Outbox dispatcher, thông báo Zalo Bot / Web Push / SSE
Status: IN_TEST | Owner: code | Sprint: W2 | Spec version: v0.6.2

## Mục tiêu
Báo đơn mới/thanh toán cho chủ shop và nhân viên trong < 10s, không mất sự kiện khi process chết. Chỉ đọc: ADR-2, ADR-4, ADR-10, integrations.md mục 0–3 và 7, schema.sql mục 7 + 18, openapi tag `notifications`, `/webhooks/zalo-bot`, `/events/stream`. Messenger/Zalo OA/ZNS chỉ để interface `Notifier`, không làm ở task này.

## Phạm vi file
backend/migrations/0190_notifications.sql, backend/internal/outbox/**, backend/internal/notify/** (zalobot, webpush, sse), backend/internal/platform/server (mount), test liên quan.

## Acceptance Criteria
- AC1: Migration 0190 tạo `push_subscriptions`, `messenger_threads` (schema.sql mục 18); `outbox_events.channel` chấp nhận zalo_bot|webpush|sse|messenger|zalo_oa|zns. Idempotent.
- AC2: Fan-out: ghi nghiệp vụ tạo N dòng `outbox_events` (mỗi kênh một dòng) trong CÙNG TX; dispatcher `LISTEN outbox` + tick 2s, `FOR UPDATE SKIP LOCKED LIMIT 20`, pool 4 goroutine, timeout 10s; backoff 5s, 30s, 2m, 10m, 30m, 1h, 3h, 6h rồi DEAD.
- AC3: Khởi động lại: `PROCESSING` quá 1 phút → `PENDING`; kill process giữa chừng không mất event; at-least-once, nội dung chứa mã đơn.
- AC4: Zalo Bot: `POST /bot<TOKEN>/sendMessage {chat_id,text}` tới mọi `notify.zalo_bot_recipients`; `/webhooks/zalo-bot` xác thực secret, lệnh `/dangky <mã>` từ `/notifications/zalo-bot/pairing-code` (TTL 10 phút, dùng 1 lần) lưu chat_id. Token đọc từ settings, không log.
- AC5: Web Push (VAPID, `webpush-go`): `GET /push/vapid-key`, `POST/DELETE /push/subscriptions`; endpoint trả 404/410 → xóa subscription; gửi cho mọi thiết bị OWNER/STAFF đăng ký.
- AC6: SSE `/events/stream` (ticket 60s), heartbeat 25s, sự kiện order.created/order.updated/payment.received/stock.alert; client reconnect nhận lại từ `Last-Event-ID` trong 5 phút.
- AC7: `POST /notifications/test` trả kết quả từng kênh; `GET /admin/outbox` + `POST /admin/outbox/{id}/retry`; DEAD hiện trên màn chính (số đếm).
- AC8: Template tin đơn mới đúng integrations.md mục 1 (≤ 2000 ký tự); đơn WEB và thanh toán CK mới gửi thông báo, đơn POS chỉ sự kiện SSE.

## Test bắt buộc
Integration Postgres thật AC1–AC3, AC6, AC8; Notifier giả cho Zalo/WebPush (httptest) kiểm retry/DEAD/410; test đo từ tạo đơn đến gửi thử < 10s p95 trên Notifier giả. PoC Zalo Bot thật (I-01) cần xác nhận của chủ shop trước khi gửi tin thật.

## Code notes (code ghi)
- Migration `0191_notifications.sql` (không dùng 0190 vì trùng `0190_approval_reason.sql`): `push_subscriptions`, `messenger_threads`, cột `outbox_events.processing_at`, trigger `outbox_notify` (pg_notify 'outbox' khi INSERT), index. Chạy lại an toàn (test chạy 2 lần). `outbox_events.channel` giữ TEXT tự do, KHÔNG thêm CHECK để module khác (B-10, site.rebuild) không bị chặn; kênh không có Notifier -> DEAD.
- `internal/outbox`: `Dispatcher` (LISTEN outbox + tick 2s, `FOR UPDATE SKIP LOCKED LIMIT 20`, 4 worker, timeout 10s, backoff 5s..6h rồi DEAD ở lần lỗi thứ 9, `ErrPermanent` -> DEAD ngay, `Recover` PROCESSING > 1 phút -> PENDING mỗi vòng). Không đổi chữ ký ghi outbox: mỗi dòng đã có đúng 1 kênh (B-09 order.created 3 dòng zalo_bot/webpush/sse, POS chỉ sse, payment.received 3 dòng, shift.closed zalo_bot+sse) nên dispatcher xử lý theo từng dòng, không fan-out lại.
- `internal/notify`: `ZaloBot`, `WebPush`, `SSE` (Notifier), `Hub` (đệm 5 phút/1000 event, id tăng theo thời gian), `Compose` (template integrations.md mục 1, cắt 2000 ký tự, đọc DB lấy chi tiết đơn vì payload không có PII), handler + `Mount`. Zalo chưa cấu hình token/recipient -> bỏ qua (nil), `/notifications/test` báo lỗi cụ thể. Lỗi 4xx (trừ 429) = ErrPermanent, mạng/5xx/429 = retry; lỗi HTTP được bỏ URL (có token) trước khi lưu `last_error`.
- Cấu hình: token Zalo từ settings `notify_zalo_bot_token` (dự phòng env `ZALO_BOT_TOKEN`), recipients settings `notify.zalo_bot_recipients` [{user_id,chat_id}], env `ZALO_BOT_WEBHOOK_SECRET` (header `X-Bot-Api-Secret-Token`; thiếu secret = webhook 401), `ZALO_BOT_API_BASE`, `POS_BASE_URL`, VAPID: env `VAPID_PUBLIC_KEY/VAPID_PRIVATE_KEY/VAPID_SUBJECT`, thiếu thì tự sinh và lưu settings `notify.vapid`. Mã ghép cặp lưu settings `notify.pairing.<mã>` (dùng 1 lần, TTL 10 phút); trả lời `/dangky` qua outbox `zalo.reply` (không gọi HTTP trong request).
- Dependency `github.com/SherClockHolmes/webpush-go v1.4.0` (không kéo nâng x/crypto, jwt; build Go 1.23 OK).
- Wiring: `server.Deps.Notify` (nil -> dựng mặc định), `notify.Mount(v1,...)`, `main.go` chạy dispatcher cùng service. `/me/home` thêm tile OWNER `OUTBOX_DEAD` (badge = số DEAD).
- Test: `internal/outbox/outbox_test.go` (migration lặp lại, backoff/DEAD, permanent, recover, SKIP LOCKED 4 dispatcher không trùng, LISTEN wake 20 event độ trễ tối đa < 5s với tick 1h), `internal/notify/notify_test.go` (template, Zalo httptest 200/500/403/mạng không lộ token, ghép cặp + webhook secret + dùng 1 lần + hết hạn, Web Push httptest 201/410 + khóa user, SSE ticket/heartbeat/Last-Event-ID/quá 5 phút, admin outbox + retry + test channels, end-to-end dispatcher). Coverage notify 78.5, outbox 85.2. Chưa gửi tin thật.
Spec issue: (1) openapi chưa có endpoint cấp ticket SSE: thêm `POST /events/ticket` (auth, trả {ticket, expires_at}; ticket sống 60s, dùng được nhiều lần trong 60s, lưu bộ nhớ). (2) `/events/stream` tên sự kiện = event_type (kể cả shift.closed, notification.test). (3) Zalo Bot API base URL và header secret thật cần xác nhận ở PoC I-01 (đang giả định `https://bot-api.zaloplatforms.com`, `X-Bot-Api-Secret-Token`). (4) Mã ghép cặp 6 số chưa có giới hạn đoán sai (chỉ bảo vệ bằng secret webhook). (5) Settings openapi chưa liệt kê khóa `notify.zalo_bot_recipients`, `notify.vapid` (ghi thẳng SQL, không qua PUT /settings).
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 1,5 ngày; ưu tiên 6; phụ thuộc B-09)
- 2026-12-07 code -> IN_TEST (migration 0191)
