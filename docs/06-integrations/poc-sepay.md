# Đối soát chuyển khoản SePay: quy trình bật và kiểm tra

Code đã xong và có test (`internal/payment/bank`: webhook, khớp mã đơn `SM\d{10}`, đủ/thiếu/dư, dedup theo `id`, danh sách CK chưa gán, gán tay; POS có màn "CK chưa gán" ở `features/unmatched`). Phần còn lại cần tài khoản SePay và ngân hàng thật của chủ shop.

## Bật
1. Đăng ký SePay, liên kết tài khoản ngân hàng nhận tiền của shop.
2. Tạo webhook trong SePay: URL `https://api.symaishop.com/v1/webhooks/bank/sepay`, kiểu xác thực API Key. Chỉ nhận giao dịch tiền vào.
3. Đặt `SEPAY_API_KEY` (bắt buộc) và tùy chọn `SEPAY_HMAC_SECRET` vào file env của service `symaishop` rồi `sudo systemctl restart symaishop`. Thiếu cả hai thì webhook từ chối.
4. Kiểm tra cấu hình VietQR (số tài khoản, ngân hàng) ở Cài đặt khớp tài khoản đã liên kết, và nội dung chuyển khoản chứa mã đơn (ví dụ `SM2612100001`).

## Kiểm tra (làm trên môi trường thật, chỉ khi chủ shop đồng ý)
1. Gọi thử webhook (không cần tiền thật):
```bash
curl -s -X POST https://api.symaishop.com/v1/webhooks/bank/sepay \
  -H "Authorization: Apikey $SEPAY_API_KEY" -H "Content-Type: application/json" \
  -d '{"id":900001,"gateway":"MBBank","transactionDate":"2026-12-10 10:00:00","accountNumber":"<STK>","content":"SM2612100001 thanh toan","transferType":"in","transferAmount":10000,"referenceCode":"TEST1"}'
```
Kỳ vọng `{"success":true}`. Gọi lại cùng `id` vẫn 200 nhưng không cộng tiền hai lần. Sai key trả 401.
2. Đặt đơn thử bằng VietQR trên storefront, chuyển đúng số tiền và nội dung: đơn chuyển PAID, POS có chuông. Chuyển thiếu: PARTIAL. Chuyển sai nội dung: giao dịch hiện ở "CK chưa gán", gán tay thử một giao dịch.
3. Trong SePay xem log webhook, mọi lần gọi phải trả 200 trong 30 giây.
