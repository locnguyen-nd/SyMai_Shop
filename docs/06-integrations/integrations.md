# Tích hợp: Zalo, Messenger, VietQR, Ngân hàng (v0.1)

> Đã kiểm tra chính sách hiện hành ngày 2026-12-06. Có **3 phát hiện làm thay đổi thiết kế gốc** (mục 0).

## 0. Phát hiện quan trọng (ảnh hưởng chi phí & độ tin cậy)

| # | Phát hiện | Nguồn | Hệ quả |
|---|---|---|---|
| F1 | Từ **01/06/2026** Zalo OA chia 4 gói; **OpenAPI gửi tin chỉ mở từ gói Tăng trưởng (~2,5tr/năm ≈ 208k/tháng)**. Tin tư vấn qua OpenAPI chỉ gửi được trong **7 ngày** kể từ tương tác cuối của người nhận; miễn phí trong 48h, ngoài 48h trừ quota (500 tin/tháng gói Tăng trưởng). | quasa.io (tóm tắt thông báo Zalo) | Dùng Zalo OA API để báo đơn cho chủ shop **vượt ngân sách 150k/tháng**. |
| F2 | Messenger: cửa sổ nhắn tiêu chuẩn **24h** sau tin nhắn cuối của người nhận. Tag `POST_PURCHASE_UPDATE`, `ACCOUNT_UPDATE`, `CONFIRMED_EVENT_UPDATE` **bị vô hiệu từ 27/04/2026** (lỗi code 100). Chỉ còn `HUMAN_AGENT` (7 ngày, chỉ cho người thật trả lời tay). | developers.facebook.com – Send a message | Bot **không thể** tự báo đơn cho chủ shop nếu chủ shop không nhắn Page trong 24h qua. Không gửi được cập nhật đơn tự động cho khách ngoài 24h. |
| F3 | **Zalo Bot Platform** (`bot-api.zaloplatforms.com/bot<TOKEN>/sendMessage`, kiểu Telegram Bot API): gửi tin tới user đã chat với bot, có webhook với secret header. Tài liệu không nêu phí & rate limit; chưa rõ hỗ trợ group. | bot.zaloplatforms docs (context7) | Ứng viên tốt cho **báo đơn nội bộ qua Zalo, 0đ** — cần PoC ngày 1 để xác nhận không có giới hạn cửa sổ. |

### Kênh thông báo — ĐÃ CHỐT 06/12/2026: Zalo Bot + Web Push + chuông POS (0đ); Messenger best-effort
| Người nhận | Kênh chính | Dự phòng | Chi phí |
|---|---|---|---|
| Chủ shop / nhân viên | **Zalo Bot** (PoC) + **Web Push** (PWA POS/Admin cài lên điện thoại) + chuông SSE trên POS | Messenger (best-effort, chỉ khi còn cửa sổ 24h) | 0đ |
| Khách hàng | Trang thành công: nút "Gửi mã đơn qua Zalo OA / Messenger" (khách chủ động → mở cửa sổ 24h/48h) → shop trả lời trong cửa sổ | ZNS (chỉ khi chủ shop chấp nhận phí; cần OA xác thực + template duyệt) | 0đ / theo tin |

Worker dùng chung interface, đổi kênh không đổi code nghiệp vụ:
```go
type Notifier interface {
    Channel() string                                   // zalo_bot | webpush | messenger | zalo_oa | zns
    Send(ctx context.Context, ev OutboxEvent) error    // trả ErrPermanent để chuyển DEAD ngay (vd: ngoài cửa sổ 24h)
}
```

## 1. Outbox worker
- Mỗi event được fan-out thành N dòng `outbox_events` (1 dòng/kênh) trong cùng TX tạo đơn.
- Dispatcher: `LISTEN outbox` + tick 2s → `SELECT … WHERE status='PENDING' AND next_attempt_at<=now() ORDER BY id LIMIT 20 FOR UPDATE SKIP LOCKED` → đặt `PROCESSING` → pool 4 goroutine gửi (timeout 10s) → `SENT` / retry.
- Backoff: 5s, 30s, 2m, 10m, 30m, 1h, 3h, 6h (8 lần) → `DEAD` + cảnh báo trên Admin.
- Khôi phục: khi khởi động, `PROCESSING` quá 1 phút → `PENDING`.
- Idempotency phía nhận: nội dung chứa mã đơn; chấp nhận at-least-once.

### Template tin báo đơn mới (text, ≤ 2000 ký tự)
```
🛒 ĐƠN MỚI SM2612060013 (Web)
Khách: Nguyễn Thị Lan – 0912 345 678
Giao: 12 Lê Lợi, P.1, TP. Vinh
- Meiji số 0 800g (Lon) x2 = 1.040.000
Tổng: 1.040.000đ – Chuyển khoản (CHƯA nhận)
Xem: https://pos.symaishop.vn/orders/SM2612060013
```

## 2. Zalo Bot (PoC — task I-01)
1. Chủ shop tạo bot trong app Zalo Bot Creator → lấy `BOT_TOKEN`.
2. `setWebhook(url=https://api.symaishop.vn/v1/webhooks/zalo-bot, secret_token=<random 32>)`.
3. Chủ shop/nhân viên nhắn `/dangky <mã PIN>` cho bot → webhook lưu `chat_id` vào `settings.notify.zalo_bot_recipients`.
4. Worker gọi `POST /bot<TOKEN>/sendMessage {chat_id, text}`.
5. Tiêu chí PoC đạt: gửi thành công tới chat_id sau > 48h không tương tác; nếu fail → chỉ dùng Web Push + Messenger.

## 3. Web Push (PWA)
- POS/Admin là PWA (manifest + service worker). Người dùng bấm "Bật thông báo" → `PushSubscription` lưu bảng `push_subscriptions(user_id, endpoint, p256dh, auth)` *(bổ sung schema v0.2)*.
- Server ký VAPID (lib `github.com/SherClockHolmes/webpush-go`). iOS ≥ 16.4 cần "Thêm vào MH chính".

## 4. Messenger
- Page access token (long-lived), App ở chế độ Live, quyền `pages_messaging`.
- Webhook `/webhooks/messenger`: verify `X-Hub-Signature-256` (HMAC-SHA256, app secret).
- Nút trên web: `https://m.me/<page>?ref=order_SM2612060013` hoặc `?ref=product_<slug>` → webhook nhận `referral.ref` → gắn `messenger_psid` vào khách/đơn → shop trả lời tay trong Page Inbox.
- Gửi tự động: `POST https://graph.facebook.com/v26.0/me/messages` chỉ khi `last_user_message_at > now()-24h` (lưu trong bảng `messenger_threads` v0.2); ngoài cửa sổ → bỏ qua (ErrPermanent).

## 5. Zalo OA (chat khách) & ZNS (tùy chọn)
- Nút web: `https://zalo.me/<OA_ID>` — khách chat với OA, shop trả lời trong Zalo OA Manager (không cần API, gói miễn phí đủ).
- ZNS chỉ bật khi Q3 = có: cần OA xác thực, template duyệt, nạp ví ZBS. Payload template xác nhận đơn: `{order_code, customer_name, total, status}`. Gọi qua OpenAPI ZNS (`/message/template`) — xác nhận lại giá & điều kiện gói trước khi bật.

## 6. VietQR
- Tự sinh chuỗi **EMVCo/NAPAS 247** (không phụ thuộc dịch vụ ngoài): tag `00`=01, `01`=12 (dynamic), `38` (GUID `A000000727`, BIN, số TK, `QRIBFTTA`), `53`=704, `54`=số tiền, `58`=VN, `62.08`=nội dung (mã đơn), `63`=CRC16-CCITT (0x1021, init 0xFFFF).
- Render QR ở client (thư viện `qrcode`), in được trên K80.
- Dự phòng ảnh: `https://img.vietqr.io/image/<BIN>-<ACC>-compact2.png?amount=<n>&addInfo=<code>`.
- Test: so khớp payload với ảnh quét được trong app 3 ngân hàng (VCB, MB, TCB) — task test bắt buộc.

## 7. Đối soát chuyển khoản (SePay — khuyến nghị)
- Webhook POST JSON: `id` (khóa dedup), `gateway`, `transactionDate` (giờ VN), `accountNumber`, `code`, `content`, `transferType` (`in`/`out`), `transferAmount`, `referenceCode`.
- Xác thực: cấu hình **API Key** (header `Authorization: Apikey <key>`) hoặc HMAC-SHA256 trong SePay.
- Phải trả **HTTP 200 `{"success": true}` trong 30s**, nên: verify → `INSERT bank_transactions ON CONFLICT DO NOTHING` → 200; khớp đơn xử lý trong cùng request (nhanh) hoặc goroutine.
- Khớp: `transferType='in'`, regex `SM\d{10}` trên `content` (bỏ dấu cách/ký tự lạ), so `transferAmount` với `total - paid_amount`: đủ → PAID; thiếu → PARTIAL; dư → PAID + ghi chú. Không khớp → danh sách "CK chưa gán" trên Admin.

## Nguồn
- Zalo OA gói dịch vụ 2026: https://quasa.io/vi/media/chon-goi-zalo-oa-the-nao-khi-api-chi-mo-tu-tang-truong
- Zalo Bot API: https://context7.com/websites/bot_zaloplatforms/llms.txt
- Messenger send/tags: https://developers.facebook.com/documentation/business-messaging/messenger-platform/send-messages
- SePay webhook: https://developer.sepay.vn/en/sepay-webhooks/tich-hop-webhook
