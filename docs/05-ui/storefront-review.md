# Review storefront (trang khách hàng) – 07/12/2026

Phạm vi: đọc `frontend/storefront` (Astro SSG + React islands + Tailwind 4), `dist/` build 06/12, đối chiếu spec C-01..C-07, H-08, O-14, M-01.
**Giới hạn:** review tĩnh (đọc code + kích thước build), chưa chạy Lighthouse/đo thật; dữ liệu build hiện là mock (8 SP, 29 trang). Số liệu hiệu năng bên dưới là ước lượng, cần đo lại khi có dữ liệu KiotViet thật. Không sửa file nào trong `frontend/`.

## 1. Tóm tắt
Nền tảng tốt: SSG, bố cục mobile-first, chạm ≥44px, input 16px, checkout 1 trang có Idempotency-Key, lỗi hết hàng theo dòng, sitemap lọc đúng trang người dùng, JSON-LD Product/Article/Store, `noindex` cho giỏ/đặt thành công.
Nhưng có **4 rủi ro lớn trước go-live** và nhiều chỗ mất chuyển đổi:

1. **Catalog không scale:** `danh-muc.astro` nhét TOÀN BỘ sản phẩm vào props của island `CatalogView client:load` (vừa render SSR vừa serialize JSON vào HTML), không phân trang. KiotViet thật có hàng nghìn mã → HTML/JSON hàng MB, LCP hỏng trên 4G, INP kém (lọc lại toàn mảng mỗi phím gõ).
2. **Giá/tồn kho bị đóng băng lúc build:** "Còn hàng/Hết hàng", giá, badge date nằm trong HTML tĩnh. Shop bán tại quầy liên tục → web báo còn hàng khi đã hết (đơn bị 409), hoặc ngược lại. Cloudflare Pages Free chỉ 500 build/tháng nên không thể rebuild theo từng thay đổi.
3. **SEO lọc chỉ bằng query string** (`/danh-muc?category=…&brand=…`): Google không index từng hãng/size/độ tuổi → mất kênh kéo khách chính ("sữa Meiji số 0 Vinh", "bỉm Bobby size M").
4. **Chưa sẵn sàng production:** Turnstile còn TODO (spec C-07 là Must, backend yêu cầu token), `mockServiceWorker.js` bị copy vào `dist`, không có `robots.txt`, `_headers`, ảnh OG là SVG (Zalo/Facebook không hiển thị), chưa có analytics.

## 2. Phát hiện chi tiết

### 2.1 UX / chuyển đổi (tìm → xem → đặt)
| # | Phát hiện | Bằng chứng | Ảnh hưởng |
|---|---|---|---|
| U1 | Flash sale trên trang chủ là thẻ **chết**: không link, không nút mua | `index.astro` `flashItems.map` → `<li>` không có `<a>`/nút | Mất đúng khối chuyển đổi cao nhất |
| U2 | Thêm giỏ ở danh mục chỉ hiện banner **phía trên danh sách** (người dùng đã cuộn xuống không thấy); không toast/mini-cart | `CatalogView` `added` | Khách không biết đã thêm, bấm lặp |
| U3 | Nút nổi Zalo/Messenger (`bottom-20 right-3.5`) che nút "+ Giỏ" của cột phải trong lưới 2 cột | `FloatingChat.astro` | Bấm nhầm/che nút mua |
| U4 | **Phí ship luôn "báo sau"** (banner trang chủ, giỏ, thành công) | `index.astro`, `CheckoutView`, `SuccessView` | Mẹ bỉm sữa rất nhạy phí ship; "báo sau" làm rớt đơn. Cần bảng phí theo khu vực + ngưỡng freeship hiển thị ngay ở giỏ/trang SP |
| U5 | Header mobile **không có ô tìm kiếm** (chỉ `lg:block`); trang chủ không có search | `Header.astro` | Tìm kiếm là đường vào số 1 của khách có chủ đích |
| U6 | Tìm kiếm theo "mọi token là chuỗi con của tên không dấu": `mej 0` không ra Meiji (spec ví dụ chính là `mej 0`), không xếp theo bán chạy, không sửa gõ sai | `applyFilters` | Tìm hụt = rời đi |
| U7 | Trang SP thiếu: sản phẩm liên quan/mua kèm (sữa + bỉm + khăn), breadcrumb, thông số có cấu trúc (xuất xứ, trọng lượng, HDSD, thành phần). Chỉ có 1 đoạn `description` | `san-pham/[slug].astro` | Giảm giá trị đơn, giảm tin cậy |
| U8 | **Chưa hỗ trợ nhóm size/thuộc tính (O-14)**: `ProductBuy` chỉ chọn "quy cách" (Lon/Thùng), không có chọn size NB/S/M/L trên 1 trang | `ProductBuy.tsx` | Sau migrate KiotViet, mỗi size = 1 trang riêng, trùng lặp nội dung và khó mua |
| U9 | "Thêm nhanh" ở thẻ luôn lấy đơn vị còn hàng đầu tiên, khách không biết là Lon hay Thùng | `onAdd` | Nhầm quy cách |
| U10 | Trang thành công phụ thuộc `localStorage` của máy; mở ở máy khác/xóa dữ liệu là mất QR | `SuccessView` | Khách CK không có lại QR (có tra cứu đơn nhưng chưa thấy QR trong lookup) |
| U11 | Checkout tốt (1 trang, nhớ tên/SĐT/địa chỉ) nhưng: không hiện ước tính giao hàng, không có đường "đặt nhanh qua Zalo", voucher chỉ áp được sau khi nhập SĐT | `CheckoutView` | Cải thiện nhỏ, có thể sau go-live |

### 2.2 Hiệu năng (Core Web Vitals)
| # | Phát hiện | Ước lượng |
|---|---|---|
| P1 | Catalog serialize toàn bộ SP (xem trên) | Với 3.000 SP ≈ vài MB HTML: LCP >> 2,5 s trên 4G (mục tiêu spec) |
| P2 | `CartCount client:load` có mặt trong Header **và** BottomNav → React + react-dom (`client.js` 134 KB raw, ≈43 KB gzip) tải trên **mọi** trang, kể cả blog/chính sách/trang chủ không cần React | Bỏ được bằng script vanilla + nanostores: trang tĩnh còn ~0 JS framework |
| P3 | Ảnh dùng `?w=400/800` (srcset) nhưng R2 **không resize**: cần Cloudflare Image Transformations (Free 5.000 transform duy nhất/tháng, dễ vượt với nghìn SP) hoặc tạo sẵn biến thể WebP lúc upload | Nếu không làm: ảnh gốc nặng 1–3 MB/ảnh trong lưới 4×N |
| P4 | Font Be Vietnam Pro từ Google Fonts (2 origin, 1 CSS chặn bởi trick `media=print`), 4 weight | Self-host woff2 subset Việt + `font-display: swap` + preload 1–2 weight: -1 round trip |
| P5 | Không có `_headers`: `/_astro/*` chưa `immutable`, HTML chưa cache có kiểm soát | Cấu hình 10 dòng |
| P6 | Lọc/tìm chạy trên mỗi phím, không debounce/`useDeferredValue` | INP kém khi >1.000 SP |
| P7 | Tốt: ảnh đầu `eager`, còn lại `lazy`, có `width/height` (chống CLS), CSS ≈26 KB raw, island nhỏ lẻ | Giữ nguyên |
Chưa đo được LCP/CLS thật vì ảnh hiện là SVG mock; **phải đo lại bằng Lighthouse (mobile, Slow 4G) khi có ảnh thật + dữ liệu thật**, đặt budget: LCP < 2,5 s, JS < 70 KB gzip trang chủ, ảnh thẻ < 40 KB.

### 2.3 SEO
| # | Phát hiện | Ghi chú |
|---|---|---|
| S1 | Không có trang tĩnh theo danh mục/hãng/độ tuổi/size | Làm `/danh-muc/[cat]`, `/thuong-hieu/[brand]`, `/bim/size-[size]`, `/tuoi/[age]` (SSG, có H1, đoạn mô tả, 24–48 SP đầu, canonical, phân trang `?trang=2`) |
| S2 | Ảnh OG mặc định là `/img/milk.svg` | Zalo/Facebook/Messenger không render SVG. Cần PNG/JPG 1200×630; ảnh SP dùng bản JPG/WebP tuyệt đối |
| S3 | JSON-LD Product thiếu `sku`, `gtin` (đã có mã vạch), `itemCondition`, `offers` theo từng đơn vị, `priceValidUntil`, `hasMerchantReturnPolicy`, `shippingDetails`; không có `BreadcrumbList` | Rich result giá/còn hàng trên Google; thêm vào là ~0,5 ngày |
| S4 | JSON-LD Store: `address` là chuỗi (cần `PostalAddress`), thiếu `telephone`, `geo`, `image`, `logo`, `sameAs` (Zalo, FB) | H-08 yêu cầu LocalBusiness. Địa chỉ shop vẫn là placeholder ("cập nhật sau") |
| S5 | Không có `robots.txt`; sitemap không có `lastmod`; chưa có `noindex` cho `tra-cuu-don`, `diem-cua-toi` (chỉ khỏi sitemap) | Thêm |
| S6 | Blog: Article schema tốt; thiếu `BreadcrumbList`, `dateModified`; chưa liên kết ngược sang danh mục/hãng liên quan | Internal link giúp xếp hạng trang bán |
| S7 | **Không nên** thêm `aggregateRating`/`Review` giả: Google phạt. Chỉ thêm khi có đánh giá thật | Xem mục tin cậy |
| S8 | Local SEO ngoài web: Google Business Profile (Vinh), NAP đồng nhất, link Zalo OA/Fanpage | Việc của chủ shop, 0,5 ngày, hiệu quả cao với shop lẻ địa phương |

### 2.4 Mobile
- Tốt: chạm ≥44px, `viewport`, safe-area, bottom nav, thanh hành động dính ở SP/checkout, filter dạng panel.
- Cần sửa: U2, U3, U5; bộ lọc mobile là panel trên đầu danh sách (đẩy lưới xuống) nên dùng bottom-sheet có nút "Xem N sản phẩm"; thêm `inputmode`/`autocomplete` đã đủ.
- Kiểm thử thiết bị thật: iPhone Safari (bottom bar + safe-area), Android Chrome giá rẻ (JS nặng), Zalo in-app browser (nhiều khách mở link từ Zalo; dễ lỗi `target=_blank`, clipboard, `navigator.share`). **Chưa thấy test cho Zalo in-app browser, nên đưa vào UAT.**

### 2.5 Tin cậy (date/HSD, chính hãng, đánh giá)
- Điểm mạnh sẵn có: nhãn "Date xa", khối cam kết (Chính hãng, Date xa rõ lô, Giao nhanh, Đổi trả), trang Giới thiệu, chính sách, bài "Đọc hạn sử dụng".
- Thiếu (đây là lý do chính mẹ bỉm sữa chọn shop):
  - **Hạn dùng cụ thể ở trang SP**: hiện chỉ một nhãn chung. Hệ thống có tồn theo lô/HSD nên hiển thị "HSD gần nhất: 12/2027 (còn ≥ 12 tháng)" lấy từ lô FEFO sắp bán (API đã có `far_expiry_label`; cần thêm `nearest_expiry_month`). Không hiển thị số lượng lô.
  - Bằng chứng chính hãng: nguồn nhập (nhà phân phối), ảnh thật lon/bịch tại shop, tem phụ tiếng Việt, hóa đơn nhập (công khai chọn lọc) ở trang Giới thiệu + ô "Cam kết 1 đổi 1 nếu date ngắn hơn cam kết".
  - Đánh giá: shop mới chưa có dữ liệu. Phương án trung thực: link Google Maps reviews + trích dẫn/ảnh khách (xin phép) từ nhóm Zalo; chưa làm hệ thống review tự động trước go-live.
  - Chính sách rõ ràng ngay trang SP (đổi trả, giao hàng) dạng accordion.
  - SĐT/hotline/địa chỉ thật thay placeholder (`0900 000 000`, "TP. Vinh… cập nhật sau") – **chặn go-live**.

### 2.6 Đo lường & vận hành
- Chưa có analytics: không biết funnel (xem SP → thêm giỏ → bắt đầu checkout → đặt). Dùng Cloudflare Web Analytics (miễn phí, không cookie) + sự kiện tự gửi về backend/`navigator.sendBeacon` cho add_to_cart/begin_checkout/purchase; Meta Pixel chỉ khi chạy quảng cáo.
- Không có thông báo xác nhận đơn cho khách (ZNS ~200–300đ/tin) – quyết định chi phí của chủ shop; tối thiểu nút "Gửi mã đơn qua Zalo" đã có.
- `PUBLIC_FLAGS` mặc định tắt hết khi có API thật: nhớ bật đúng flag cho môi trường production.

## 3. Đề xuất xếp ưu tiên (ngày công cho 1 dev FE, BE ghi riêng)

### P0 – PHẢI làm trước go-live 10/01/2027 (≈ 9,5 ngày FE + 1,5 ngày BE)
| ID | Việc | FE | BE | Lý do |
|---|---|---|---|---|
| P0-1 | Cloudflare Turnstile thật (widget + token) | 0,5 | – | Spec C-07 Must; hiện token giả |
| P0-2 | Hardening build: bỏ `mockServiceWorker.js` khỏi bản prod, `robots.txt`, `_headers` (immutable `/_astro`, cache HTML ngắn, security headers), `noindex` cho tra-cuu/diem, ảnh OG JPG 1200×630, favicon PNG | 0,5 | – | Sạch + an toàn + chia sẻ Zalo/FB hiển thị ảnh |
| P0-3 | Giá/tồn "tươi": endpoint `GET /store/availability?slugs=…` (cache 60 s tại CF) + overlay ở client trên thẻ & trang SP (hết hàng, giá, HSD). Rebuild hằng đêm + deploy hook khi đổi lớn (tôn trọng giới hạn 500 build/tháng) | 1 | 0,5 | Tránh bán hàng đã hết / sai giá |
| P0-4 | Catalog scale: trang đầu SSG 24–48 SP + phân trang/"Xem thêm"; chỉ mục tìm kiếm JSON nhỏ (id, tên không dấu, hãng, giá) tải lười khi chạm ô tìm; debounce; props không còn nhét toàn bộ SP | 2 | 0,5 (endpoint search index/ trang) | Rủi ro #1; LCP/INP |
| P0-5 | Bỏ React khỏi trang tĩnh: `CartCount` thành script vanilla (nanostores/`localStorage`), island chỉ ở catalog/SP/giỏ/tra cứu | 0,5 | – | −~43 KB gzip trên mọi trang |
| P0-6 | Sửa lỗi UX: flash sale link + nút mua (U1), toast/mini-cart khi thêm giỏ (U2), nút nổi gom thành 1 FAB "Chat" mở 2 lựa chọn, tránh che nút (U3), ô tìm kiếm mobile ở header/trang chủ (U5) | 1,25 | – | Chuyển đổi tức thì, rẻ |
| P0-7 | Phí ship minh bạch: bảng phí theo khu vực/ngưỡng freeship cấu hình ở backend, hiển thị ở trang SP + giỏ + tổng tiền; bỏ chữ "báo sau" nếu chủ shop chốt phí (cần quyết định nghiệp vụ) | 1 | 0,5 | Giảm bỏ giỏ |
| P0-8 | SEO dữ liệu: JSON-LD Product đủ (sku, gtin, offers/đơn vị, return/shipping, availability tươi) + BreadcrumbList + Store→`LocalBusiness` đầy đủ (PostalAddress, tel, geo, sameAs); `lastmod` sitemap | 0,75 | 0,25 (trả sku/gtin/updated_at) | H-08 Must |
| P0-9 | Analytics: Cloudflare Web Analytics + 4 sự kiện funnel | 0,5 | – | Không đo thì không tối ưu được |
| P0-10 | Self-host font + preload, `font-display: swap` | 0,25 | – | −1 round trip, ổn định CLS |
| P0-11 | Thông tin thật: địa chỉ, hotline, giờ mở cửa, Zalo/Messenger, chính sách; kiểm tra Zalo in-app browser | 0,5 | – | Chặn go-live nếu còn placeholder |
| P0-12 | Đo Lighthouse mobile/Slow 4G trên dữ liệu thật, sửa theo budget | 0,5 | – | Chốt mục tiêu LCP < 2,5 s |
**Tổng P0 ≈ 9,25 ngày FE + 1,75 ngày BE.** Gấp nhất theo thứ tự: P0-4, P0-3, P0-1, P0-2, P0-6.

### P1 – nên có sớm, làm tuần 3 nếu còn năng lực, nếu không thì 2 tuần đầu sau go-live (≈ 9 ngày)
| ID | Việc | Ngày |
|---|---|---|
| P1-1 | Trang SSG theo danh mục/hãng/độ tuổi/size (+ phân trang, mô tả, internal link từ blog/trang chủ) – kênh SEO chính | 2 |
| P1-2 | Nhóm size/thuộc tính trên 1 trang SP (O-14) + canonical theo nhóm | 1,5 |
| P1-3 | Khối tin cậy trên trang SP: HSD gần nhất cụ thể, thông số có cấu trúc (xuất xứ, trọng lượng, HDSD), accordion chính sách, ảnh thật lô hàng | 1,5 |
| P1-4 | Sản phẩm liên quan / mua kèm (cùng hãng, cùng nhóm tuổi, bỉm + khăn ướt) | 1 |
| P1-5 | Tìm kiếm thông minh: viết tắt (`mej 0`), xếp theo bán chạy, gợi ý khi không có kết quả (MiniSearch/Fuse, tải lười) | 1 |
| P1-6 | Pipeline ảnh: tạo WebP 400/800/1200 lúc upload lên R2 (thay vì phụ thuộc Image Transformations) | 1 (BE) |
| P1-7 | Bộ lọc mobile dạng bottom-sheet; tra cứu đơn hiển thị lại QR khi chưa thanh toán | 1 |

### P2 – sau go-live, theo số liệu (≈ 8 ngày)
- Hệ thống đánh giá thật từ khách đã mua (OTP/SĐT đơn hoàn tất), hiển thị + schema (2 ngày)
- Thông báo "có hàng lại" qua Zalo, nhắc mua lại sữa theo chu kỳ (2 ngày, phụ thuộc kênh Zalo)
- PWA (cài vào màn hình, đặt lại nhanh từ lịch sử) (1 ngày)
- ZNS xác nhận đơn/giao hàng (1 ngày + chi phí/tin)
- Phục hồi giỏ bỏ dở (lưu SĐT sớm, nhắc qua Zalo) (1,5 ngày)
- A/B nhỏ cho trang chủ/giỏ (0,5 ngày)

## 4. Rủi ro lịch
Plan hiện FE đang bận nối API POS/vận hành; P0 storefront ≈ 11 ngày công cả FE+BE nên cần một luồng riêng (L4) đúng với kế hoạch freeze 06/01. Nếu phải cắt: giữ P0-1/2/3/4/5/6/11, hạ P0-7 (cố định "phí ship báo sau" nhưng thêm dòng khu vực freeship), hạ P0-9/10 xuống tuần đầu sau go-live.

## 5. Cần chủ shop quyết định
1. Bảng phí ship + ngưỡng freeship (ảnh hưởng P0-7).
2. Địa chỉ/hotline/giờ mở cửa thật, link Zalo/Fanpage thật.
3. Có trả phí ZNS xác nhận đơn không (P2).
4. Có công khai nguồn nhập/hóa đơn chính hãng trên web không (P1-3).

---

# Phần 6. Spec card sản phẩm (đã chọn phương án A) – 07/12/2026
Mockup: `design/project/StoreProductCard.dc.html` (+ `StoreProductCard-preview.png`). Người dùng chọn **A "Icon rail"**. Quyết định của tôi (có thể đổi): card flash dùng thêm dải đếm ngược + thanh "Đã bán" lấy từ phương án B, vì cần tạo khan hiếm.

## 6.1 Cấu trúc card (thay `ProductCard.tsx`)
```
┌───────────────┐
│[-17%]     (i1)│  ảnh vuông 1:1; tem % góc trên-trái; cột icon nhãn bên phải
│           (i2)│
│           (i3)│  tối đa 3 icon trên card (xem 6.3)
├───────────────┤
│ Tên SP (2 dòng, line-clamp)          │
│ 585.000đ        ← giá bán (đỏ nếu đang giảm)
│ 640.000đ  [Tiết kiệm 55K]            │ ← giá gạch + chip (chỉ khi có giảm)
│ [ 🛒 Thêm vào giỏ ]  (cao ≥44px)     │
└───────────────┘
```
Card flash: thêm dải trên cùng `⚡ FLASH  hh:mm:ss` (gradient #e11d48→#f97316) và thanh "Đã bán x/y" phía trên giá. Hết hàng: ảnh xám + overlay "Hết hàng", nút khóa, không tem %, không chip tiết kiệm.

## 6.2 Quy tắc hiển thị
| Thành phần | Quy tắc |
|---|---|
| Tem % | `pct = round((compare_at_price − price) / compare_at_price × 100)`; hiện khi `pct ≥ 5` và còn hàng. Gradient `#f43f5e→#e11d48`, chữ trắng đậm, "GIẢM" 10px + "-17%" 14px. Góc dưới-phải bo 14px |
| Giá | Đơn vị đang hiển thị = đơn vị còn hàng đầu tiên (như hiện tại); ghi rõ đơn vị khi ≠ đơn vị gốc: `585.000đ / Thùng`. Giá giảm màu `#e11d48` (đạt tương phản 4.5:1 trên trắng), giá thường `brand-800` |
| Giá gạch | `compare_at_price`, màu `#7a7381`, 13px, `<s>`; kèm chip mint "Tiết kiệm 55K" (làm tròn nghìn; <1.000đ thì ẩn chip) |
| Flash | Hiện khi sản phẩm nằm trong khuyến mãi `FLASH_SALE` đang chạy (`starts_at ≤ now < ends_at`) và `sold_qty < qty_limit`. Đếm ngược theo giờ máy khách nhưng so với `server_now` trong payload để tránh lệch đồng hồ. Hết giờ/hết suất → tự về card thường, không cần rebuild |
| Icon nhãn | Xem 6.3. Không còn badge chữ "Date xa/Tặng quà/Giá thùng" trên card (chỉ còn icon). Trang chi tiết SP vẫn hiện icon + tên nhãn đầy đủ |
| Nút giỏ | Chữ đầy đủ "Thêm vào giỏ" (≥44px). Sau khi thêm: nút đổi thành bộ đếm − n + trong 3 giây, đồng thời toast "Đã thêm" cố định đáy màn hình + badge giỏ nhấp nháy (xử lý U2) |
| Ảnh | `width/height` cố định (chống CLS), `loading=lazy` trừ 2 card đầu, `srcset` 400/800 WebP |
| Lưới | Mobile 2 cột gap 12px (card ≥ 165px), `md` 3 cột, `lg` 4 cột |

## 6.3 Icon nhãn trên card
- Cột icon dọc ở mép phải ảnh, mỗi icon tròn 28px (vùng chạm mở rộng lên 44px bằng padding trong suốt), nền trắng đổ bóng nhẹ, nét icon theo màu nhãn. Tối đa **3 icon**, xếp theo `sort_order` tăng dần; thừa thì hiện icon "+N" (chạm mở tooltip liệt kê).
- Truy cập: `role="img"`, `aria-label=<tên nhãn>`, `title`; chạm giữ (mobile) / hover (desktop) hiện tooltip `description`. Không dùng màu làm tín hiệu duy nhất (mỗi nhãn có hình khác nhau).
- Dữ liệu card lấy từ `labels[]` trong payload (xem phần 7), không còn suy ra từ `tags`/`far_expiry_label`.

## 6.4 Dữ liệu card cần thêm (store API)
`Product.units[].compare_at_price` (đã có), `Product.labels[]` (mới), `Product.flash = {ends_at, sold_qty, qty_limit, server_now}` (mới, null nếu không flash), `Product.sale_pct` có thể tính ở client. Catalog/home/blog/promotions dùng chung component.

## 6.5 Tiêu chí chấp nhận card
- 4 trạng thái: thường, giảm giá, flash, hết hàng hiển thị đúng như mockup A (Playwright screenshot 390px và 1280px).
- Không còn text "Date xa", "Tặng quà" trên card (grep test).
- Lighthouse a11y ≥ 95 trên `/danh-muc`; tab-order: link ảnh/tên → nút giỏ; nút ≥ 44×44.
- Giữ nguyên `data-testid="product-link"` để e2e hiện có không vỡ.

---

# Phần 7. Quản lý icon nhãn sản phẩm (cấu hình ở trang quản trị, có CRUD)
Yêu cầu người dùng 07/12: các icon hiển thị trên card (date xa, tặng quà, giá thùng…) do **chủ shop cấu hình trong trang quản trị**, có CRUD, gán cho sản phẩm.

## 7.1 Quyết định thiết kế (giả định tôi chọn, đổi được)
1. **Icon chọn từ thư viện cố định** (~40 icon SVG dựng sẵn trong storefront/admin, nét 2px), KHÔNG cho tải lên SVG tự do (an toàn XSS, đồng bộ nét, không tốn byte ảnh). Cần thêm icon mới → thêm vào thư viện bằng 1 PR nhỏ.
2. **Màu chọn từ bảng token** (mint, brand, amber, rose, sky, violet, slate) để đảm bảo tương phản; không nhập mã màu tự do.
3. **Hai kiểu nhãn:** `MANUAL` (gán tay cho từng SP hoặc hàng loạt) và `AUTO_FAR_EXPIRY` (hệ thống tự gán khi HSD lô FEFO gần nhất còn ≥ N tháng; N cấu hình, mặc định 12). Chỉ có 1 luật tự động ở v1 (Date xa), mở rộng sau.
4. Gán nhãn theo **sản phẩm**, không theo lô; nhãn AUTO được tính lại khi tồn/HSD đổi (job nền mỗi 15 phút + khi nhập hàng/bán hết lô).
5. Chỉ **OWNER** tạo/sửa/xóa nhãn; STAFF chỉ xem và gán nhãn MANUAL cho sản phẩm.
6. Xóa nhãn: nếu đang gán cho SP thì cảnh báo số SP và chỉ cho **tắt** (`is_active=false`) hoặc xóa vĩnh viễn kèm gỡ liên kết sau khi xác nhận. Nhãn hệ thống (3 nhãn seed) không xóa được, chỉ tắt/đổi tên/đổi icon.
7. Dữ liệu cũ: `products.tags` giữ nguyên cho phân loại (`cat:*`). Các tag huy hiệu `FAR_EXPIRY`, `GIFT`, `CASE_SAVING` được migrate sang nhãn tương ứng rồi bỏ khỏi `tags` (giữ cột `far_expiry_label` trong API ở dạng deprecated 1 phiên bản).

## 7.2 Thiết kế DB (đề xuất cho luồng spec cập nhật `schema.sql`, migration kế tiếp là `0180_product_labels.sql`)
```sql
CREATE TYPE label_kind AS ENUM ('MANUAL','AUTO_FAR_EXPIRY');

CREATE TABLE product_labels (
    id           SERIAL PRIMARY KEY,
    code         TEXT NOT NULL UNIQUE CHECK (code ~ '^[a-z0-9_]{2,40}$'),  -- far_expiry, gift, case_saving...
    name         TEXT NOT NULL CHECK (char_length(name) BETWEEN 2 AND 30), -- "Date xa"
    description  TEXT CHECK (char_length(description) <= 140),            -- tooltip/trang SP
    icon_key     TEXT NOT NULL,                                           -- khóa trong thư viện icon (validate ở app)
    color_key    TEXT NOT NULL DEFAULT 'brand',                           -- mint|brand|amber|rose|sky|violet|slate
    kind         label_kind NOT NULL DEFAULT 'MANUAL',
    auto_config  JSONB NOT NULL DEFAULT '{}',                             -- {"min_months":12} cho AUTO_FAR_EXPIRY
    sort_order   INT NOT NULL DEFAULT 100,
    is_system    BOOLEAN NOT NULL DEFAULT FALSE,
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE product_label_links (
    product_id   BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    label_id     INT    NOT NULL REFERENCES product_labels(id) ON DELETE CASCADE,
    source       TEXT   NOT NULL DEFAULT 'MANUAL' CHECK (source IN ('MANUAL','AUTO')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (product_id, label_id)
);
CREATE INDEX ix_pll_label ON product_label_links(label_id);

-- seed (is_system=true): far_expiry/AUTO_FAR_EXPIRY(calendar-check, mint, min_months 12), gift (gift, brand), case_saving (package, amber)
-- backfill từ products.tags: FAR_EXPIRY->AUTO, GIFT/CASE_SAVING->MANUAL; ghi audit_log mọi thay đổi nhãn.
```
Giới hạn: tối đa 20 nhãn đang bật; tối đa 6 nhãn/sản phẩm (card chỉ hiện 3 đầu).

## 7.3 API (đề xuất cho `openapi.yaml`, tag `labels`)
| Method | Path | Quyền | Mô tả |
|---|---|---|---|
| GET | `/admin/labels` | OWNER, STAFF | Danh sách (kể cả đã tắt) + `product_count` |
| POST | `/admin/labels` | OWNER | Tạo. Body: `code,name,description,icon_key,color_key,kind,auto_config,is_active`. 409 `LABEL_CODE_EXISTS`, 422 `ICON_UNKNOWN`/`LIMIT_REACHED` |
| PATCH | `/admin/labels/{id}` | OWNER | Sửa (không đổi `code`, `kind` của nhãn hệ thống) |
| DELETE | `/admin/labels/{id}` | OWNER | 409 `LABEL_IN_USE` (kèm `product_count`) trừ khi `?force=true`; 403 `LABEL_SYSTEM` với nhãn hệ thống |
| PUT | `/admin/labels/order` | OWNER | Body `{ids:[…]}` lưu thứ tự kéo-thả |
| PUT | `/admin/products/{id}/labels` | OWNER, STAFF | Body `{label_ids:[…]}` thay toàn bộ nhãn MANUAL của SP (nhãn AUTO bị bỏ qua) |
| POST | `/admin/labels/{id}/assign` | OWNER, STAFF | Gán/gỡ hàng loạt: `{mode:'ADD'|'REMOVE', product_ids:[…]}` hoặc `{filter:{brand_id,category_id,q}}`, trả `affected` |
| GET | `/admin/label-icons` | OWNER, STAFF | Danh sách `icon_key` hợp lệ + màu (để admin dựng picker; hoặc hằng số dùng chung trong `packages/ui`) |
| — | `GET /store/catalog`, `/store/home`, `/store/products/{slug}`, `/store/promotions` | public | Thêm `labels: [{code,name,description,icon_key,color_key}]` (chỉ nhãn đang bật, đã sắp theo `sort_order`) vào mỗi sản phẩm; thêm `flash` (mục 6.4) |
Cache: payload store vẫn cache CDN 60s; sửa nhãn xuất hiện sau ≤ 60s mà **không cần build lại** nhờ availability overlay (P0-3). Nếu overlay chưa có, nhãn vào lần build tối.

## 7.4 Màn hình admin (responsive 360–1920px)
**Trang "Nhãn sản phẩm"** (Admin → Cài đặt cửa hàng → Nhãn):
- Danh sách thẻ dọc, mỗi dòng: tay kéo ⋮⋮, icon tròn xem trước, tên, loại (Tự động/Thủ công), `n sản phẩm`, công tắc Bật/Tắt, nút Sửa. Kéo-thả (hoặc nút ↑↓ trên mobile) để đổi thứ tự hiển thị. Nút "+ Thêm nhãn".
- **Form thêm/sửa** (drawer bên phải trên desktop, full-screen trên mobile): Tên, Mô tả ngắn (tooltip), **lưới chọn icon** (tìm theo tên, ô ≥44px), **bảng chọn màu**, Loại (Thủ công / Tự động "Date xa" + ô số tháng), Bật/Tắt. Có **xem trước thẻ sản phẩm thật** (card A thu nhỏ) cập nhật theo lựa chọn.
- Xóa: hộp thoại "Nhãn đang gán cho 23 sản phẩm. Tắt nhãn (khuyên dùng) hoặc Xóa và gỡ khỏi 23 sản phẩm". Nhãn hệ thống: ẩn nút xóa.
- STAFF: chỉ xem, không có nút sửa/xóa.
**Trong trang sửa sản phẩm:** ô "Nhãn nổi bật" chọn nhiều (chip có icon), nhãn AUTO hiển thị khóa với ghi chú "Tự động theo hạn dùng". **Trong danh sách sản phẩm:** chọn nhiều → thao tác hàng loạt "Gán nhãn / Gỡ nhãn"; bộ lọc theo nhãn.

## 7.5 Phân tích rủi ro nhỏ
- Gắn nhãn "Tặng quà" thủ công có thể lệch với khuyến mãi quà thật → v2: tự gán nhãn từ khuyến mãi `GIFT` đang chạy (kind `AUTO_PROMO_GIFT`), chưa làm ở v1.
- Icon tùy biến ngoài thư viện: để sau, qua PR thêm icon.
- Mock MSW (`packages/api`) cần thêm `labels` để FE chạy không backend.

## 7.6 Ước lượng
Backend (migration + CRUD + gán + job AUTO + payload store + test) 2,5 ngày; Admin UI (trang nhãn + picker trong form SP + bulk) 2,5 ngày; Storefront card A + render nhãn + flash + mock 2 ngày (gồm 1 ngày card ở mục 6). **Tổng ≈ 7 ngày công**, chia 3 phiếu `TASK-S-01..03`. Nên làm sau P0-3/P0-4 (cùng chạm payload catalog) hoặc gộp để tránh đụng nhau.
