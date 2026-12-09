# TASK-P-02: Giao diện chương trình C "Tặng quà khi mua" (store, POS, admin)
Status: IN_TEST | Owner: code (frontend) | Sprint: W2 | Spec version: v0.6.x + `docs/01-requirements/promo-gifts-lucky-draw.md` mục 4, 11, 12

## Mục tiêu
Hiện thực toàn bộ giao diện chương trình C theo hợp đồng API mục 12 (backend làm song song, chưa có): chạy trên mock MSW đúng hợp đồng, khi backend xong chỉ cần tắt mock.

## Phạm vi file
- `frontend/packages/api/src/gifts.ts` (types viết tay + `createGiftApi`), `mock/gifts-data.ts` (engine mock `applyPromotions`), `mock/gifts.ts` (handler), sửa nhỏ `mock/{store,store-data,pos,orders,handlers}.ts`.
- Storefront: `src/lib/{gifts,useQuote}.ts`, `src/components/GiftPromo.tsx`, sửa `ProductCard`, `ProductBuy`, `CheckoutView`, `SuccessView`, `LookupView`, `lib/{api,types,data,problem}.ts`, `public/img/gift.svg`.
- POS: `features/pos/{giftLogic,giftStore,usePosQuote,GiftLines,GiftSwapDialog}`, sửa `PosPage`, `PaymentModal`, `PinDialog`; `features/returns/giftReturn.ts` + `ReturnsPage`; `components/receipt/{receiptData,Receipt}`.
- Admin: thư mục mới `features/gifts/` (`GiftPromotionsPage`, `GiftPromotionForm`, `ProductGiftFlags`, `logic`, `api`); sửa tối thiểu `router.tsx` (1 dòng + import), `layout/nav.ts` (1 dòng), `ProductFormPage.tsx` (1 dòng).
- Test: `*.test.ts` cạnh từng module, `pos/e2e/gifts.spec.ts`.

## Acceptance Criteria
- AC1 (card/trang SP): Given SP có `gift_promos[]` When xem card hoặc trang SP Then card hiện dải "Mua X tặng Y" + ảnh quà (kèm "+N KM" nếu nhiều), trang SP hiện khối "Quà tặng khi mua" (tên quà, SL, hạn).
- AC2 (giỏ web): Given giỏ có hàng When đổi số lượng Then sau debounce 350 ms gọi `POST /store/cart/quote`, hiện dòng quà nhãn "Tặng", giá 0đ, không xóa/chỉnh SL; hiện gợi ý "Mua thêm N để nhận quà" từ `hints`; cảnh báo "Quà đã hết" từ `warnings[GIFT_OUT]`; lỗi quote không chặn đặt hàng.
- AC3 (checkout/thành công/tra cứu): Given đơn có quà When đặt xong hoặc tra cứu Then liệt kê quà (`items[].is_gift`; dự phòng dùng quà đã báo ở giỏ) ở mục riêng, tách khỏi dòng tính tiền; 409 `GIFT_OUT_OF_STOCK` báo lỗi rõ.
- AC4 (POS thêm hàng): Given thêm hàng đủ điều kiện When giỏ đổi Then gọi `/pos/quote` (debounce 200 ms) và chèn dòng quà màu xanh ngọc, viền đứt, nhãn "Tặng", tiền 0, không ảnh hưởng tổng tiền; gợi ý + cảnh báo hết quà hiện dưới giỏ.
- AC5 (bỏ/đổi quà): Given dòng quà When thu ngân bấm "Bỏ quà" hoặc "Đổi quà" Then hiện PIN OWNER (action `GIFT_REMOVE`), sau duyệt dòng chuyển trạng thái đã bỏ/đã đổi (khôi phục được); đổi quà chỉ cho món cùng giá trị bán lẻ (chia hết); checkout gửi `gift_overrides` với `approval_token`; token quá 100 giây thì PaymentModal xin PIN lại; server trả `APPROVAL_REQUIRED` + `GIFT_REMOVE` thì xin PIN và gửi lại.
- AC6 (hóa đơn): Given đơn có `items[].is_gift` When xem trước/in HTML Then dòng quà không nằm trong danh sách hàng mà ở mục "QUÀ TẶNG" (số tiền 0). ESC/POS do backend dựng (ngoài phạm vi frontend).
- AC7 (trả hàng): Given trả dòng hàng chính của đơn có quà When server 409 `GIFT_RETURN_REQUIRED` (`meta.gifts[]`) Then hộp thoại hỏi "Trả cả quà" (thêm dòng quà vào `items`) hoặc "Giữ quà, trừ vào tiền hoàn" (gửi `gift_not_returned:[order_item_id]`), hiện số tiền bị trừ nếu có `retail_price`.
- AC8 (admin): Given OWNER When vào `/gift-promotions` Then thấy danh sách (lọc trạng thái, tìm tên), tạo/sửa (SP/đơn vị điều kiện, ngưỡng đơn, quà, quota, nhân bội + max_repeat, kênh, thời gian, `on_gift_out`, `stackable`, priority), tạm dừng/tiếp tục, xóa (409 `PROMOTION_IN_USE` báo lỗi), thống kê quà đã tặng + chi phí + số đơn; cảnh báo `GIFT_VALUE_OVER_50PCT` tính tức thời trong form và từ `warnings[]` server; chặn SP `promo_excluded`.
- AC9 (SP): Given form sản phẩm When OWNER sửa Then có 2 checkbox `promo_excluded`, `is_gift_only` lưu bằng `PATCH /products/{id}`.
- AC10: UI mobile-first, không cuộn ngang ở 390/768/1366, vùng chạm >= 44px, chữ POS >= 16px.

## Test bắt buộc
- Vitest: `storefront/src/lib/gifts.test.ts` (quote key, gộp quà, hints, GIFT_OUT, card, đơn đã đặt), `pos/src/features/pos/giftLogic.test.ts` (hiển thị quà bỏ/đổi, overrides, TTL token, đổi cùng giá trị, lỗi duyệt), `features/returns/giftReturn.test.ts`, `features/gifts/logic.test.ts` (trạng thái, quota, form↔API, validate, cảnh báo > 50%).
- Playwright `pos/e2e/gifts.spec.ts` (mock): quà tự chèn + gợi ý, bỏ quà bằng PIN, hóa đơn QUÀ TẶNG, trả hàng GIFT_RETURN_REQUIRED, admin tạo + pause/resume + cảnh báo > 50%, cờ sản phẩm.

## Code notes
**Types và client** (`packages/api/src/gifts.ts`): `openapi.yaml` chưa có endpoint mới nên types viết tay (`CartQuote`, `QuoteGift`, `GiftPromoPublic`, `GiftPromotion`, `GiftOverride`, `GiftReturnMeta`...) và `createGiftApi(client)` bọc `openapi-fetch` (giữ interceptor auth/refresh) bỏ kiểm path. Khi backend cập nhật `openapi.yaml`: `pnpm gen:api` rồi thay file này bằng alias sang schema sinh ra.

**Mock** (`mock/gifts-data.ts`, thuần, Astro SSG đọc được; `mock/gifts.ts` là handler): engine `applyPromotions` mô phỏng `promo.Apply` (AND điều kiện, ngưỡng đơn, nhân bội `k`, trùng `unit_id` điều kiện lấy `priority` cao nhất, quota/tồn quà, SKIP/BLOCK, `promo_excluded`). Seed 4 KM: #1 mua 2 lon Meiji số 0 tặng 1 hộp sữa nước (nhân bội ≤ 3, quota 100), #2 đơn >= 1.000.000đ tặng 1 bịch Bobby (quota 5 đã tặng 4 → thử hết quà), #3 POS-only BLOCK, #4 tạm dừng/hết hạn, và đơn mock `117` có dòng quà để thử trả hàng. Mock `POST /pos/orders` và `POST /store/orders` tự chèn dòng quà, trừ kho FEFO, kiểm tra `gift_overrides` (REMOVE/SWAP cần token `appr.GIFT_REMOVE.*`, đổi phải cùng giá trị), trả `GIFT_OUT_OF_STOCK` khi BLOCK; mock `POST /orders/:id/returns` trả `GIFT_RETURN_REQUIRED` và hiểu `gift_not_returned`.

**Storefront**: dữ liệu build lấy `gift_promos` qua `normalize()`; `useQuote` (debounce + AbortController, giữ kết quả cũ khi lỗi) dùng ở `CheckoutView` (giỏ và checkout cùng một trang). Quà đã báo ở giỏ lưu vào `lastOrder.quoted_gifts` để trang thành công vẫn liệt kê quà nếu response chưa có `items[]`.

**POS**: quà không nằm trong `cartStore` (không persist, server là nguồn đúng); `usePosQuote` + `giftStore` (lựa chọn bỏ/đổi theo tab, kèm token và thời điểm). `PaymentModal` giữ token `GIFT_REMOVE` riêng (không đưa vào `approval_token(s)` để không dùng 2 lần).

## Giả định
1. Một `approval_token` GIFT_REMOVE dùng cho mọi phần tử `gift_overrides` của cùng đơn (hợp đồng không nói; nếu backend yêu cầu mỗi override 1 token thì cần xin PIN từng cái).
2. `meta.gifts[]` của 409 `GIFT_RETURN_REQUIRED` có dạng `{order_item_id, product_name, unit_name, qty, retail_price?}` (hợp đồng chỉ nói `meta.gifts[]`).
3. Danh sách quà thay thế khi đổi quà lấy từ `/pos/lookup`; giá trị quà gốc tính từ giá bán lẻ trong `GET /products/{id}`; quà đổi phải chia hết giá trị (đúng "cùng giá trị ±0").
4. `GET /admin/gift-promotions` frontend lọc trạng thái/tìm tên phía client (tối đa 200 KM); thống kê tổng hợp gọi `/stats` từng KM.
5. `is_gift_only` ẩn khỏi tìm kiếm POS/web do backend; mock chỉ ẩn khỏi storefront catalog.
6. `StoreProduct.gift_promos` chỉ có từ HTML build (SSG); chưa nằm trong lớp phủ `/store/availability` nên KM mới/hết hạn cập nhật khi build lại (hoặc nếu backend thêm vào availability thì `mergeFresh` cần 1 dòng).
7. Cờ `promo_excluded`/`is_gift_only` lưu riêng bằng `PATCH /products/{id}` (nút riêng trong card), không gộp vào `PUT` toàn bộ sản phẩm.

## Spec issue (chuyển `plan`)
- `openapi.yaml` thiếu toàn bộ endpoint/field mục 12 (`/store/cart/quote`, `/pos/quote`, `/admin/gift-promotions*`, `gift_promos`, `gift_overrides`, `is_gift`, `gift_not_returned`, ApprovalAction `GIFT_REMOVE`, mã lỗi `GIFT_OUT_OF_STOCK`, `GIFT_RETURN_REQUIRED`, `PROMOTION_IN_USE`, `PROMO_EXCLUDED_PRODUCT`).
- Hợp đồng chưa nói rõ: định dạng `meta.gifts[]`, số token cho nhiều `gift_overrides`, nguồn danh sách quà đổi, ảnh quà ở POS (`image_url` của `QuoteGift` chỉ dùng ở web).
- ESC/POS "QUÀ TẶNG" do backend; frontend chỉ làm bản xem trước/in HTML.

## Việc chưa làm
- Chưa nối backend thật (chờ API); chưa `gen:api`.
- Chưa hiển thị cờ `is_gift` ở chi tiết đơn admin (`/orders/:id`) và báo cáo chi phí quà theo chương trình.
- Chưa có cảnh báo "sắp hết quà" ở dashboard (mục 4.3 Kho).
- Chưa có combo A+B theo nhóm (chỉ AND theo từng đơn vị như hợp đồng).

## Test report
Code tự chạy (test agent cần chạy lại độc lập):
- `npx pnpm@10.26.0 -r typecheck`: sạch (api, ui, pos `tsc -b`, storefront `astro check` 0 lỗi).
- `-r lint`: 0 lỗi (12 cảnh báo react-refresh có sẵn ở pos).
- `-r build`: pos + storefront build OK.
- `-r test`: api/ui/storefront 27/27, pos 191/191 (gồm test mới của task).
- Playwright (mock, Edge): `pos/e2e/gifts.spec.ts` 18/18 (phone, tablet, desktop x 6 ca); `storefront/e2e/gifts.spec.ts` 4/4 (phone, desktop; build `astro build --mode mock` + preview 4330).
- Chưa chạy lại toàn bộ e2e cũ của pos/storefront; mock đơn `117` mới thêm có thể làm lệch số đếm đơn POS ở e2e cũ.
- Chưa chạy: `golangci-lint`, `go test` (không đụng backend).

## Review
(review điền)

## Changelog trạng thái
- 2026-12-08 plan → PLANNED (yêu cầu giao trực tiếp từ chủ dự án, hợp đồng mục 12)
- 2026-12-08 code → IN_TEST (sau khi build, lint, vitest, e2e sạch; xem kết quả ở báo cáo bàn giao)
