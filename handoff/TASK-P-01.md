# TASK-P-01: Backend chương trình C "Tặng quà khi mua"
Status: IN_TEST (có điều kiện: test tích hợp đã viết nhưng chưa chạy được, xem Code notes) | Owner: code | Sprint: W3 | Spec version: v0.7.0 (schema.sql, openapi 0.7.0)

## Mục tiêu
Hiện thực đầy đủ hợp đồng API mục 12 của `docs/01-requirements/promo-gifts-lucky-draw.md`: engine `promo.Apply` dùng chung, admin `/admin/gift-promotions`, tích hợp storefront (quote, đặt hàng, `gift_promos`), POS (quote, checkout, bỏ/đổi quà có duyệt), hóa đơn in, trả hàng có quà, chi phí quà, cờ `promo_excluded` / `is_gift_only`.

## Phạm vi file
- `backend/migrations/0270_gift_promotions.sql` (idempotent; có Down).
- `backend/internal/promo/` : `engine.go` (Apply, GiftProductIDs, RepeatCount, Record), `admin.go` (CRUD, stats, Release), `quote.go` (POS quote + Mount), `public.go` (gift_promos), test `engine_test.go`, `promo_it_test.go`.
- `backend/internal/store/` : `order.go`, `catalog.go`, `quote.go`, `store.go`, test `gift_test.go`.
- `backend/internal/order/` : `service.go`, `gift.go`, `model.go`, `approval.go`, `return.go`, `list.go`, `transition.go` (hủy đơn trả quota), test `gift_test.go`.
- `backend/internal/printing/` (`data.go`, `render.go`, test), `backend/internal/report/gift.go`, `backend/internal/catalog/` (PATCH cờ, lookup ẩn hàng quà), `backend/internal/platform/auth/pin.go` (action GIFT_REMOVE), `backend/internal/platform/server/server.go` (mount).
- Docs: `docs/03-database/schema.sql` (v0.7.0, mục 21), `docs/04-api/openapi.yaml` (0.7.0).

## Acceptance Criteria
- AC1 (điều kiện AND): Given KM "mua 2 A + 1 B tặng 1 G" When giỏ có 2 A và 1 B Then 1 G; thiếu B thì không quà và `hints[]` nói thiếu 1 B.
- AC2 (ngưỡng tiền): Given KM `min_order_amount=500.000`, `repeatable`, `max_repeat=3`, quà 2 G When tổng 499.999 Then 0 quà; 500.000 Then 2; 1.500.000 trở lên Then 6; `hints` báo `missing_amount`.
- AC3 (nhân bội): mua gấp k lần tặng k lần, tối đa `max_repeat`; không `repeatable` thì luôn 1 lần; k = min của mọi điều kiện (số lượng và tiền).
- AC4 (xung đột): Given 2 KM cùng `unit_id` điều kiện When cùng đủ điều kiện Then chỉ KM `priority` cao hơn; KM khác unit điều kiện thì cộng dồn.
- AC5 (hết quà): Given `gift_quota` đã dùng hết hoặc tồn quà không đủ When `on_gift_out=SKIP` Then đơn vẫn tạo, không quà, `warnings[GIFT_OUT]`; When `BLOCK` Then 409 `GIFT_OUT_OF_STOCK`, không tạo đơn, không đổi tồn/quota.
- AC6 (ND100): SP `promo_excluded` không tính vào điều kiện/tổng tiền, không bao giờ là quà; admin tạo/sửa KM chứa SP đó trả 422 `PROMO_EXCLUDED_PRODUCT`; PATCH bật `promo_excluded` cho SP đang trong KM quà hoạt động trả 409.
- AC7 (store): `POST /store/cart/quote` đúng schema mục 12, không cần đăng nhập, `Cache-Control: no-store`, rate limit 60/phút/IP. `POST /store/orders` tự chèn dòng quà (`is_gift`, giá 0, `promotion_id`), giữ chỗ kho cho quà trong cùng transaction, total không đổi; lookup trả `items[].is_gift`. `StoreProduct.gift_promos` có `summary`, `gifts[]`, `ends_at`.
- AC8 (POS): `POST /pos/quote`; `POST /pos/orders` tự chèn quà, trừ kho FEFO (lô nào trả về lô đó), giá vốn quà vào `order_items.cogs_amount`/`orders.cogs_amount`; dòng quà bỏ qua chặn dưới giá vốn và PIN giảm giá. `gift_overrides` REMOVE/SWAP cần `approval_token` action `GIFT_REMOVE` (OWNER tự duyệt, không cần token); thiếu token 403 `APPROVAL_REQUIRED`; SWAP phải bằng giá trị bán lẻ, sai 422 `GIFT_SWAP_VALUE_MISMATCH`; token chỉ dùng 1 lần.
- AC9 (in): hóa đơn ESC/POS/PNG/HTML có mục "QUÀ TẶNG" (giá 0đ); phiếu đóng gói đánh dấu "(quà tặng)".
- AC10 (trả hàng): Given đơn có quà When trả hàng chính làm đơn mất điều kiện Then 409 `GIFT_RETURN_REQUIRED` với `meta.gifts[]`; trả kèm quà thì hoàn kho đúng lô; gửi `gift_not_returned:[order_item_id]` thì trừ giá bán lẻ quà vào `refund_amount` (ghi `order_returns.gift_deduction`).
- AC11 (đồng thời): 20 đơn cùng lúc với `gift_quota=3` tạo đúng 3 đơn có quà, `gift_given=3`, tồn quà không âm, không deadlock.
- AC12 (hủy đơn web): hủy/hết hạn giữ chỗ trả lại `gift_given`.
- AC13 (admin): `GET/POST /admin/gift-promotions`, `GET/PUT/DELETE /{id}`, `POST /{id}/pause|resume`, `GET /{id}/stats`; chỉ OWNER; DELETE khi đã có dòng quà 409 `PROMOTION_IN_USE`; 422 khi không quà/không điều kiện; `warnings:["GIFT_VALUE_OVER_50PCT"]`.
- AC14 (hàng quà): `is_gift_only` ẩn khỏi `/pos/lookup`, storefront (catalog/product/availability), không bán lẻ được ở POS/web nhưng vẫn là quà và vẫn nhập kho/lô/HSD.
- AC15 (báo cáo): `GET /admin/gift-promotions/{id}/stats` và `GET /reports/gift-cost` trả giá vốn FEFO quà (trừ phần đã trả về kho).

## Test bắt buộc
- Unit (chạy được không cần DB): `internal/promo/engine_test.go` (AND, ngưỡng, nhân bội, max_repeat, promo_excluded, hint/summary, validate), `internal/printing/render_test.go::TestReceiptGiftSection`.
- Integration (cần `TEST_DATABASE_URL`): `internal/promo/promo_it_test.go` (admin CRUD, 422/409, ưu tiên/cộng dồn, SKIP/BLOCK, PATCH cờ), `internal/store/gift_test.go` (quote, đặt hàng + giữ chỗ, BLOCK/SKIP, gift_promos, hàng chỉ làm quà, đồng thời 20 đơn), `internal/order/gift_test.go` (POS chèn quà/FEFO/giá vốn, overrides + token, SWAP, quota, trả hàng, đồng thời 20 đơn, hủy trả quota).

## Code notes
**Đã làm** (xem commit `feat(promo)`, `feat(store)`, `feat(order)`, `test(promo)`, `docs`):
- Engine `promo.Apply(ctx, q, channel, cart, opts...)`. Tùy chọn: `IgnoreStock`, `WithLock`, `IgnoreReserved`. Hàm phụ `GiftProductIDs` (dò SP quà ứng viên để khóa `product_stock` trước), `RepeatCount` (tính lại k khi trả hàng), `Record` (cộng `gift_given`), `Release` (hoàn quota khi hủy đơn).
- Thứ tự khóa trong TX tạo đơn: advisory (store) → `product_stock` id tăng dần (gồm SP quà ứng viên và SP đổi quà POS) → `promotion_items` (store) → `promotions` FOR UPDATE id tăng dần (chỉ KM thực sự áp) → customers → daily_counters. Nếu KM đổi giữa chừng khiến quà ngoài tập đã khóa thì trả 409 CONFLICT yêu cầu thử lại (giữ đúng thứ tự khóa).
- Migration `0270` dùng `IF NOT EXISTS`; chuyển `promotion_items.gift_*` cũ: dòng đầu giữ KM gốc, mỗi dòng sau tách thành KM riêng (slug có hậu tố `-<promotion_item_id>`), vì mô hình mới là AND chứ không còn "mua A tặng X, mua B tặng Y" trong một KM. Cột cũ chỉ đánh dấu DEPRECATED bằng COMMENT.
- Mã lỗi mới: `GIFT_OUT_OF_STOCK`, `GIFT_RETURN_REQUIRED`, `PROMOTION_IN_USE`, `PROMO_EXCLUDED_PRODUCT` (422), `GIFT_SWAP_VALUE_MISMATCH` (422).

**Giả định / quyết định (cần plan xác nhận)**
1. `gift_quota` và `gift_given` đếm theo "bộ quà" (số lần k), không theo số lượng đơn vị quà. Không đủ quota cho cả k thì bỏ cả KM (không giảm k), đúng chữ spec.
2. Tồn quà kiểm bằng (Σ lô còn hạn, không khóa) − giữ chỗ (chỉ kênh WEB) − phần giỏ đang cần (quà có thể trùng SP mua). POS bỏ qua giữ chỗ vì POS xuất kho ngay.
3. Tổng tiền điều kiện = Σ(qty × đơn giá − giảm giá dòng) của dòng không `promo_excluded`, trước giảm giá cấp đơn.
4. KM chỉ có ngưỡng tiền (không điều kiện mua) không tham gia luật xung đột unit nên luôn cộng dồn.
5. SWAP và REMOVE dùng chung action `GIFT_REMOVE`. OWNER (đang đăng nhập) tự duyệt, không cần token. SWAP thay toàn bộ quà của KM bằng 1 dòng, yêu cầu `qty × giá bán lẻ mới = Σ giá bán lẻ quà gốc` (spec ghi "±0").
6. Trả hàng: số quà còn hợp lệ = floor(SL quà × k_mới / k_cũ), k tính lại bằng điều kiện KM hiện hành trên hàng chính còn lại (k_cũ = 0 thì bỏ qua kiểm tra). Giá trừ khi không trả quà = `product_units.price` hiện hành của quà. `refund_amount` đã trừ; trạng thái `RETURNED` chỉ xét hàng chính. Trả hàng POS không giảm `gift_given` (chỉ hủy đơn web mới hoàn quota); dòng quà đã SWAP không hoàn quota khi hủy (không khớp `promotion_gifts`).
7. `POST /pos/quote` và `/store/cart/quote` trả 409 `GIFT_OUT_OF_STOCK` khi KM BLOCK hết quà (nhất quán với checkout).
8. `gift_promos` chỉ liệt kê KM có điều kiện mua theo SP, còn quota, kênh WEB; không kiểm tồn quà. KM thuần ngưỡng tiền (shop-wide) chưa hiện trên card.
9. `stackable` chỉ lưu (voucher chưa áp ở checkout, đúng mục 11.6).
10. Cảnh báo `GIFT_VALUE_OVER_50PCT` so giá bán lẻ quà với giá trị hàng mua tối thiểu (Σ min_qty × giá, hoặc `min_order_amount`); chỉ cảnh báo, không chặn.

**Spec issue (chuyển plan)**
- Mục 12 ghi "`PATCH /products/{id}` hiện có" nhưng backend chỉ có PUT. Đã thêm `PATCH /products/{id}` (OWNER, chỉ `promo_excluded`, `is_gift_only`) và ghi vào openapi 0.7.0; PUT `ProductInput` cũng nhận hai cờ (bỏ trống = giữ nguyên).
- `GET /admin/gift-promotions` thêm `next_cursor` ngoài `{"items"}`; `GET .../stats` và `/reports/gift-cost` tính giá vốn từ `order_item_batches` nên đơn web chưa đóng gói (chưa xuất FEFO) chưa có chi phí.
- `OrderReturn` thêm `gift_deduction`; `StoreOrder lookup` và `Order.items[]` thêm `is_gift` (+ `promotion_id` ở Order.items).

**Chưa làm / hạn chế**
- Không có Docker/Postgres trong môi trường viết nên **chỉ chạy được `go build ./...`, `go vet ./...` (gồm test) và test thuần (engine, render, validate)**. Toàn bộ test tích hợp (`promo_it_test.go`, `store/gift_test.go`, `order/gift_test.go`) và migration 0270 **chưa được chạy**; có thể còn lỗi SQL/kiểu dữ liệu chỉ lộ khi chạy với Postgres 16. `golangci-lint` chưa chạy (không cài).
- Chưa đo p95 `POST /pos/orders` sau khi thêm các truy vấn engine (thêm 3 đến 6 truy vấn nhỏ khi có KM quà đang chạy; khi không có KM chỉ thêm 1 truy vấn rỗng).
- Chưa cập nhật `handoff/STATUS-backend.md` (tránh xung đột với luồng lô 6).
- Chưa làm giao diện admin/POS/store (luồng frontend), chưa nối thông báo.

## Test report
(test ghi: chạy `docker run ... go test -count=1 -timeout 60m -cover ./...` với `TEST_DATABASE_URL`; ưu tiên `./internal/promo ./internal/store ./internal/order`)

## Review
(review ghi)

## Changelog trạng thái
- 2026-12-08 plan → PLANNED (spec mục 12)
- 2026-12-08 code → IN_TEST có điều kiện (build/vet/unit sạch; integration chưa chạy do thiếu Postgres)
