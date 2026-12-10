# PoC báo đơn: Zalo Bot + Web Push (task I-01/I-02)

Code đã xong và có test (`internal/notify`, `internal/outbox`, `frontend/pos/src/features/notifications/push.ts`). Phần còn lại chỉ làm được với token và thiết bị thật của chủ shop. Làm lần lượt, dừng ở bước nào lỗi thì ghi lại vào `open-questions.md`.

## 1. Web Push (không cần khóa ngoài)
1. Server tự sinh khóa VAPID lần đầu gọi `GET /v1/push/vapid-key` và lưu ở `settings.notify.vapid`. Muốn cố định thì đặt `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, `VAPID_SUBJECT` trong file env của service.
2. Trên điện thoại, mở https://pos.symaishop.com, đăng nhập OWNER. iPhone cần iOS 16.4 trở lên và phải "Thêm vào MH chính" trước. Vào Cài đặt thông báo, bật Web Push, cho phép thông báo.
3. Bấm gửi thử (`POST /v1/notifications/test`). Kỳ vọng kết quả kênh `webpush` ok và máy rung/hiện thông báo khi đã khóa màn hình.
4. Đặt một đơn thử trên storefront. Kỳ vọng thông báo đến trong 10 giây.
5. Tắt app hẳn, đổi mạng 4G, gửi lại: vẫn nhận. Gỡ app rồi gửi thử: subscription bị xóa (endpoint trả 404/410).

## 2. Zalo Bot (cần BOT_TOKEN do chủ shop tạo)
1. Chủ shop tạo bot trong Zalo Bot Creator, lấy `BOT_TOKEN`.
2. Lưu token vào settings `notify_zalo_bot_token` (Cài đặt, hoặc `ZALO_BOT_TOKEN` trong env). Đặt `ZALO_BOT_WEBHOOK_SECRET` là chuỗi ngẫu nhiên 32 ký tự (thiếu secret thì webhook trả 401).
3. Đăng ký webhook: `POST https://bot-api.zaloplatforms.com/bot<TOKEN>/setWebhook` với `url=https://api.symaishop.com/v1/webhooks/zalo-bot` và `secret_token=<secret>`.
4. OWNER gọi `POST /v1/notifications/zalo-bot/pairing-code` lấy mã 6 số (sống 10 phút), rồi nhắn cho bot: `/dangky 123456`. Kỳ vọng bot trả lời đã đăng ký và `settings.notify.zalo_bot_recipients` có chat_id.
5. Bấm gửi thử, kỳ vọng nhận tin trên Zalo.
6. **Tiêu chí PoC đạt**: sau hơn 48 giờ không nhắn với bot, đặt một đơn thử vẫn nhận được tin. Nếu không nhận, chỉ dùng Web Push và Messenger, ghi kết quả vào `integrations.md` (F3).

## 3. Kiểm tra độ tin cậy
- Tắt mạng backend 1 phút rồi đặt đơn: tin phải đến sau khi có mạng lại (backoff 5s, 30s, 2m...). Xem `GET /v1/admin/outbox`, mục DEAD phải bằng 0.
- Việc gửi tin thật (đơn thử, tin Zalo) chỉ làm khi chủ shop xác nhận.
