# TASK-S-03: Storefront – card sản phẩm phương án A + render icon nhãn + flash
Status: PLANNED | Owner: code | Sprint: W2-W3 | Spec version: v0.5 (xem docs/05-ui/storefront-review.md phần 6; mockup design/project/StoreProductCard.dc.html)
Phụ thuộc: dữ liệu `labels[]`/`flash` từ TASK-S-01 (làm trước trên mock). Không đụng frontend/ khi luồng khác đang sửa cùng file: phối hợp qua coordinator.

## Mục tiêu
Thay `ProductCard.tsx` theo phương án A (icon rail, tem -%, giá gạch, chip Tiết kiệm, nút "Thêm vào giỏ"), card flash có đếm ngược + thanh "Đã bán"; bỏ badge chữ Date xa/Tặng quà; cải thiện phản hồi thêm giỏ (U2) và nút nổi không che nút (U3).

## Phạm vi file
frontend/storefront/src/components/{ProductCard,CatalogView,PromoItems,Countdown}.tsx, src/pages/index.astro (flash section dùng chung card, sửa U1 thẻ flash chết), src/lib/{types,format}.ts, FloatingChat.astro, e2e/, packages/api mock (labels, flash).

## Acceptance Criteria
- AC1: Given SP compare_at_price 640.000 và price 585.000 Then tem "-9%", giá 585.000đ màu đỏ, giá gạch 640.000đ, chip "Tiết kiệm 55K"; giảm <5% → không tem.
- AC2: Given SP có labels [date,gift,case,flash] Then card hiện đúng 3 icon đầu + "+1" theo sort_order; mỗi icon có aria-label=tên nhãn và tooltip mô tả; nhãn tắt không hiện.
- AC3: Given SP flash đang chạy Then có dải "FLASH hh:mm:ss" (đếm theo server_now) và thanh "Đã bán x/y"; hết giờ hoặc hết suất → tự về card thường không cần tải lại trang.
- AC4: Given SP hết hàng Then ảnh xám, overlay "Hết hàng", nút khóa, không tem %, không chip.
- AC5: Given bấm "Thêm vào giỏ" Then nút đổi thành bộ đếm − n + trong 3 giây, toast cố định đáy màn hình, badge giỏ cập nhật; thẻ flash trên trang chủ bấm được và có nút mua (sửa U1).
- AC6: Given mobile 390px Then lưới 2 cột; nút nổi Zalo/Messenger gom thành 1 nút "Chat" không che nút giỏ.
- AC7: grep: không còn chuỗi "Date xa"/"Tặng quà"/"Giá thùng" trong ProductCard; e2e `data-testid="product-link"` còn nguyên.
- AC8: Playwright screenshot 390px và 1280px khớp mockup A cho 4 trạng thái; Lighthouse a11y ≥ 95; nút ≥44×44px.

## Test bắt buộc
Unit: hàm pct/savings/làm tròn, giới hạn 3 icon. E2E: AC1–AC6 trên mock mode. Kiểm tra CLS (width/height ảnh) và không tăng bundle >5KB gzip.

## Code notes (code ghi)
Làm xong phần code, chưa chạy e2e 3 viewport/Lighthouse/screenshot (chủ lô chạy cuối). Phiếu giữ nguyên `PLANNED` cho tới khi e2e pass.
- `src/components/ProductCard.tsx`: card A (tem -% khi pct ≥ 5, giá đỏ + giá gạch + chip "Tiết kiệm xK", đơn vị `/ Thùng` khi ≠ đơn vị đầu, dải FLASH + thanh "Đã bán x/y", hết hàng xám + overlay + nút khóa). Nút giỏ: "Thêm vào giỏ" → bộ đếm − n + trong 3s (đọc số từ giỏ) + toast. `onAdd` vẫn ghi đè được. `data-testid="product-link"` nằm ở link tên/giá; link ảnh `tabIndex=-1 aria-hidden` để tab-order là tên → nút giỏ.
- `src/lib/card.ts` (+ `card.test.ts`, 4 test): `salePct`, `savingsLabel`, `splitLabels` (3 icon + rest), `clockOffset/flashRemainingMs/flashLive/formatClock`.
- `src/components/LabelIcon.tsx`: bộ icon tạm của storefront (calendar-check, gift, package, zap, star, heart, truck, shield, tag; khóa lạ → tag), icon `role=img` + `aria-label`=tên nhãn + `title`=mô tả. "+N" là nút ≥44px mở danh sách nhãn thừa.
- Flash: đồng hồ tính theo `server_now`; nếu lệch > 10 phút (payload SSG cũ) thì dùng giờ máy khách. Hết giờ/hết suất → card tự về thường (state cập nhật mỗi giây). Hạn chế: số "Đã bán" chỉ cập nhật khi tải lại dữ liệu (chờ overlay runtime của S-01).
- Toast: `lib/toast.ts` + `components/Toaster.tsx` (gắn trong `layouts/Base.astro`, `role=status`, chỉ render khi có toast). CatalogView và PromoItems bỏ banner cũ, dùng toast.
- Trang chủ: thẻ flash dùng `ProductCard` (lọc SP có `flash` từ `fetchCatalog`) → bấm được + có nút mua (U1). Các ProductCard trong .astro dùng `client:visible`.
- Nút nổi: `FloatingChat.astro` → `ChatFab.tsx` 1 nút "Chat" (mở Zalo/Messenger), đặt trên thanh nav đáy. e2e `storefront.spec.ts` đã sửa: bấm "Chat với shop" trước khi kiểm 2 link.
- Mock (`packages/api/src/mock/store-data.ts`, `store-content.ts`): `labels[]` (far_expiry/gift/case_saving/flash theo tags + flash) và `flash {ends_at,sold_qty,qty_limit,server_now}` cho Aptamil, Meiji 180ml; hạn flash dùng chung `FLASH_ENDS_AT`.
- `lib/types.ts`, `lib/data.ts`: `Product.labels`, `Product.flash` + normalize. `package.json` storefront: `test` → `vitest run src` (trước đó vitest nhặt cả file Playwright e2e).
- Không đổi: trang chi tiết SP vẫn dùng `far_expiry_label`/`tags` (e2e hiện kiểm "Date xa T12/2027", "Giá thùng tiết kiệm"); chuyển sang labels khi S-01/S-02.
- Spec issue (chuyển plan): `docs/04-api/openapi.yaml` v0.6.1 schema `StoreProduct` KHÔNG có `labels`/`flash` (chỉ `Product` admin có), dù mục 7.3 và 6.4 yêu cầu. Mock đang mở rộng kiểu cục bộ (`StoreProductX`); nên thêm vào `StoreProduct` và `Promotion` payload.
- Chưa làm: chụp screenshot so mockup, Lighthouse, kiểm bundle ≤ +5KB gzip, e2e AC1–AC6 mới (chỉ giữ e2e cũ).
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 2 ngày FE)
