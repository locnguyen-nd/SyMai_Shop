# TASK-B-09: Store API (catalog, chi tiết SP, đặt hàng web)
Status: IN_TEST | Owner: code | Sprint: W2 | Spec version: v0.6.2

## Mục tiêu
Storefront công khai: catalog, trang SP, checkout 1 bước, tra cứu đơn. Chỉ đọc: C-01..C-07, D-02, openapi `/store/catalog`, `/store/products/{slug}`, `/store/orders`, `/store/orders/lookup`, BR-03, BR-08, BR-10 (giá), integrations mục VietQR. `/store/home|promotions|posts|pages` thuộc B-12, không làm ở đây.

## Phạm vi file
backend/internal/store/**, backend/internal/order (tạo đơn WEB + reservation), backend/internal/inventory (reservation), backend/queries/*.sql, test liên quan.

## Acceptance Criteria
- AC1: `GET /store/catalog` lọc hãng/độ tuổi/size/giá, tìm không dấu, cursor, header cache CDN 60s; hiển thị Còn/Hết hàng, KHÔNG lộ số tồn chính xác; chỉ SP `is_web_visible` và active; có `labels[]`, `flash` (null nếu chưa có S-01/B-13).
- AC2: `POST /store/orders`: giá tính lại ở server (bỏ giá client); Turnstile verify (cấu hình bypass ở dev); rate limit 5 đơn/giờ/SĐT, 20/giờ/IP → 429; Idempotency-Key.
- AC3: Tạo `stock_reservations` 24h trong TX, kiểm `qty_on_hand − reserved`; thiếu hàng → 409 OUT_OF_STOCK, `meta.lines[]` mọi dòng thiếu.
- AC4: Đơn status NEW, channel WEB, khách gộp theo SĐT chuẩn hóa (E.164 `84…`); COD hoặc BANK_TRANSFER trả `vietqr` (ref = mã đơn BR-08); ghi outbox `order.created` (fan-out kênh do I-02).
- AC5: `GET /store/orders/lookup` bằng mã đơn + 4 số cuối SĐT, trả trạng thái rút gọn, không lộ dữ liệu khách khác; sai nhiều lần bị rate limit.
- AC7: Shop KHÔNG thu phí ship (BR-25): `shipping_fee` luôn 0, tổng = tiền hàng sau giảm; migration `0183_no_shipping_fee.sql` thêm `CHECK (shipping_fee = 0)` sau khi chuẩn hóa dữ liệu cũ về 0 (idempotent); input không nhận phí ship; response không có freeship.
- AC6: Không có thay đổi tồn thực (`qty_on_hand`) khi đặt đơn; chỉ reservation.

## Test bắt buộc
Integration Postgres thật AC1–AC6; 20 request đồng thời đặt 1 SKU còn 10 → đúng 10 reservation thành công, không âm.

## Code notes (code ghi)
Migration dùng: `0183_no_shipping_fee.sql` (UPDATE đơn cũ về shipping_fee=0, total=subtotal-discount rồi `orders_shipping_fee_zero CHECK (shipping_fee = 0)` trong khối DO, chạy lại an toàn). Provider goose đổi sang `WithAllowOutofOrder(true)` (platform/db/db.go) vì 0183/0185 đến sau 0190/0200 đã áp trên DB dev.
Endpoint mới (đường dẫn đầy đủ, không `Route("/store")`, để B-12 gắn thêm không đụng nhau): `GET /store/catalog`, `GET /store/products/{slug}`, `POST /store/orders` (Idempotency-Key, scope `store.order`), `GET /store/orders/lookup`; CORS theo `STORE_ALLOWED_ORIGINS`. Code: `backend/internal/store/{store,catalog,order}.go`, mount ở `platform/server/server.go`.
Thứ tự khóa khi tạo đơn: advisory(phone) -> advisory(ip) -> product_stock (id tăng dần) -> promotion_items (id tăng dần) -> customers -> daily_counters. Chỉ `qty_reserved` +, `qty_on_hand` và stock_batches không đổi, không có stock_movements (AC6).
Giả định đã chọn:
- Tồn khả dụng = Σ lô không khóa, chưa hết hạn (VN) − `product_stock.qty_reserved`; tồn an toàn BR-03 chưa có khóa settings nên coi = 0.
- Rate limit 5/giờ/SĐT, 20/giờ/IP đếm bằng bảng `orders` (channel WEB, `client_ip`) trong TX có advisory lock, IP lấy từ RemoteAddr sau middleware RealIP (chỉ tin X-Forwarded-For sau Caddy/Cloudflare). Tra cứu: 10 lần sai/15 phút/IP và 5/15 phút/mã đơn (bộ nhớ, reset khi restart) -> 429.
- Turnstile: `TURNSTILE_SECRET`; thiếu secret ở dev/test = bỏ qua, `APP_ENV=production` thiếu secret = 503. Gọi HTTP Cloudflare trong request (bắt buộc theo spec, timeout 4s, ngoài TX).
- `vietqr` trả cho cả COD và BANK_TRANSFER nếu đã cấu hình `bank.*` (ref = mã đơn, expires_at = hạn giữ chỗ). BANK_TRANSFER mà chưa cấu hình ngân hàng -> 503 BANK_NOT_CONFIGURED; COD thì vietqr = null.
- Giá BR-10 tính trong TX: flash còn quota (và <= per_order_limit) > ITEM_PRICE/BUNDLE priority cao nhất > web_price > price; tăng `sold_qty` flash trong TX, ghi `order_items.promotion_id`. `compare_at_price` = giá nền khi đang KM, ngược lại giữ cột.
- Cùng unit_id lặp trong items được gộp số lượng. `voucher_code`/`points_redeem`/`redeem_token` có giá trị -> 422 (chưa làm, thuộc voucher/loyalty). Trường lạ (kể cả `shipping_fee`, `price`) -> 422 (DisallowUnknownFields).
- 409 mã `OUT_OF_STOCK`, `meta.lines[]` = {line_index, unit_id, reason (OUT_OF_STOCK|INSUFFICIENT_STOCK), requested_qty, available_qty} cho mọi dòng thuộc SP thiếu.
- Outbox `order.created`: 3 dòng/đơn, channel `zalo_bot`, `webpush`, `sse` (cột channel là TEXT tự do), payload {order_id, code, total, item_count, fulfillment, payment_method, utm} không có SĐT/tên/địa chỉ. I-02 xử lý và có thể gộp lại.
- Catalog: cursor = offset mã hóa base64 (không keyset); lọc giá theo giá web thấp nhất của SP (chưa tính KM); `popular` dùng product_stats; facets brands/sizes tính trên bộ lọc hiện tại trừ chính chiều đó; `limit` mặc định 50, tối đa 200.
- Tra cứu đơn trả: code, status, payment_status, fulfillment, total, paid_amount, created_at, updated_at, items; không có tên/SĐT/địa chỉ.
- Reservation hết hạn / chuyển CONFIRMED trả `qty_reserved`: thuộc B-10 / worker, chưa làm; POS `DeductFEFO` chưa trừ giữ chỗ khi bán (không thuộc phiếu này).
Spec issue: (1) AC4 "COD hoặc BANK_TRANSFER trả vietqr" mơ hồ, openapi cho phép null (đã chọn như trên). (2) `/store/orders` 409 chưa mô tả schema `meta.lines`. (3) schema.sql chú thích product_labels "0180_product_labels.sql" trùng số với 0180_order_refs đã dùng; S-01 cần số khác.
Test: `backend/internal/store/store_test.go` (Postgres thật; 20 request đồng thời đặt 1 SKU còn 10 -> đúng 10 x 201, 10 x 409, qty_reserved = 10, qty_on_hand giữ 10).
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 1,5 ngày; ưu tiên 4; đường găng đơn online)
- 2026-12-07 code -> IN_TEST (migration 0183)
