# Trạng thái storefront (luồng riêng, cập nhật 07/12/2026)

Phạm vi luồng: `frontend/storefront` (Astro SSG + Tailwind) và `frontend/packages/api/src/mock/store.ts` (thêm 1 handler). Không sửa `backend/`, `frontend/pos`, `docs/`. Spec: `docs/05-ui/storefront-review.md` (P0, phần 6), openapi 0.6.3 (không thu phí ship).
Chạy: `cd frontend\storefront; node_modules\.bin\astro build --mode mock` rồi `astro preview --port 4330`; e2e: `playwright test` (webServer tự build mock). Sinh lại ảnh thương hiệu: `node scripts/gen-brand-assets.mjs`.

## Đã làm trong lô này
| Mã | Việc | Ghi chú |
|---|---|---|
| P0-1 | Turnstile thật | `lib/api.ts`: widget `interaction-only`, tải sẵn script ở trang đặt hàng, timeout 30s, lỗi hiện thông báo. Cần `PUBLIC_TURNSTILE_SITEKEY` lúc build; thiếu thì build in cảnh báo. Mock/không sitekey dùng token giả |
| P0-2 | Hardening | `mockServiceWorker.js` bị xóa khỏi `dist` khi build không `--mode mock` (integration trong `astro.config.mjs`); `robots.txt`; `_headers` (CSP, immutable `/_astro` và `/fonts`, HSTS, nosniff…); `noindex` cho tra-cuu-don/diem-cua-toi; OG + icon PNG (og-default 1200×630, icon-512, apple-touch, favicon-32); sitemap có `lastmod` |
| P0-3 | Giá/tồn tươi | `lib/fresh.ts` (`useFresh`): gom slug, `GET /store/availability?slugs=` (≤50), cache 60s memory+sessionStorage, ghi đè in_stock/price/compare_at/flash/labels/far_expiry; lỗi → giữ dữ liệu build. Dùng trong `ProductCard` và `ProductBuy`. Mock handler đã thêm |
| P0-4 | Catalog scale | HTML `/danh-muc` chỉ chứa 24 SP đầu. `/catalog/index.json` (chỉ mục gọn) + `/catalog/N.json` (shard 48 SP) sinh lúc build, tải lười khi tìm/lọc/"Xem thêm"; debounce 200ms; nút "Xem thêm" |
| P0-5 | Bỏ React khỏi trang tĩnh | Huy hiệu giỏ, toast, nút Chat là Astro + script vanilla. Trang chủ vẫn hydrate card flash/best seller (cần) |
| P0-6 | UX | Flash/toast/nút Chat (từ TASK-S-03), thêm ô tìm kiếm mobile ở header (mọi trang trừ SP/giỏ) |
| P0-7 | Phí ship | Bỏ chữ "báo sau": trang chủ, giỏ, thành công, trang SP hiển thị "Miễn phí giao hàng" |
| P0-8 | JSON-LD | Product (sku, offer theo từng đơn vị, itemCondition, priceValidUntil, shippingDetails 0đ, MerchantReturnPolicy), BreadcrumbList (SP, danh mục), Store đầy đủ (PostalAddress, telephone, giờ mở cửa, sameAs, logo) ở `lib/seo.ts` |
| P0-9 | Analytics | `lib/analytics.ts`: view_item/add_to_cart/begin_checkout/purchase; Cloudflare Web Analytics khi có `PUBLIC_CF_BEACON_TOKEN`; sendBeacon `/store/events` khi `PUBLIC_EVENTS=1` |
| P0-10 | Font | Be Vietnam Pro 400/600/700 self-host (`public/fonts`, subset Latin + Việt), preload 2 file, `font-display: swap` |
| P0-11 | Thông tin shop | `lib/config.ts`: Sỹ Mai Shop, Nguyễn Thị Mai, Thị Tứ Thọ Thành - Yên Thành - Nghệ An, hotline/Zalo 0965789728 |
| S-03 | Card A | Code đã có từ trước (xem `TASK-S-03.md`); thêm lớp phủ tươi cho card |

## Còn thiếu / việc cho luồng khác (chuyển plan/backend)
1. **API chưa có trong openapi 0.6.3:** `GET /store/availability?slugs=` (trả `items[{slug, units[{unit_id,price,compare_at_price,in_stock}], flash|null, labels, far_expiry_label}]`, CDN cache 60s) và `POST /store/events` (không PII). Storefront chạy được khi thiếu (404 → bỏ qua).
2. `StoreProduct` và `Promotion` trong openapi vẫn thiếu `labels[]`, `flash` (đã báo ở TASK-S-03).
3. **Link Messenger/Facebook thật:** chủ shop chưa cung cấp username/link Facebook "Nguyễn Mai"; đang mặc định `https://m.me/symaishop`. Đặt `PUBLIC_MESSENGER_URL` và `PUBLIC_FACEBOOK_URL` khi build production. Tọa độ `geo` của Store chưa có.
4. Nội dung chính sách đổi trả "7 ngày" là mẫu; JSON-LD `merchantReturnDays: 7` cần khớp số ngày chủ shop chốt.
5. Biến môi trường production: `PUBLIC_API_URL`, `PUBLIC_TURNSTILE_SITEKEY`, `PUBLIC_FLAGS`, `PUBLIC_CF_BEACON_TOKEN`, `PUBLIC_MESSENGER_URL`.
6. Rebuild đêm + deploy hook Cloudflare Pages (giới hạn 500 build/tháng) là việc deploy, chưa làm.
7. Chưa làm (P1): trang SSG theo hãng/size/tuổi, nhóm size O-14, tìm kiếm viết tắt ("mej 0"), related/mua kèm, bottom-sheet lọc. P0-12 (Lighthouse trên dữ liệu thật) chờ dữ liệu KiotViet thật.

## Kết quả kiểm (07/12/2026)
- `astro check` sạch; `vitest run src` 12/12; build mock 29 trang + `/catalog/*.json`; build production (không `--mode mock`) không còn `mockServiceWorker.js`/msw trong dist, trang chính sách không tải JS framework.
- Playwright 3 viewport (phone/tablet/desktop): 62 test, lần chạy đầu 52 pass + 10 fail do test cũ lệch theo thay đổi (selector, JSON-LD `offers` giờ là mảng, nút hết hàng của card A) và 1 flake loyalty; đã sửa test, chạy lại các test liên quan: 30/30 pass. Chưa chạy lại toàn bộ lần thứ hai, chưa chạy Lighthouse/screenshot so mockup A (TASK-S-03 giữ `PLANNED`).

- 2026-12-07 (plan) spec 0.6.5: StoreProduct thêm labels[], flash, nearest_expiry_month, sku, gtin, updated_at (far_expiry_label deprecated); thêm GET /store/availability?slugs= (≤50, CDN 60s), POST /store/events (JSON hoặc text/plain, ≤20 sự kiện, không PII), GET /reports/store-funnel; schema.sql mục 20 store_events. Backend: handoff/TASK-B-30.md (xếp ngay sau B-09).

- 07/12 (plan) openapi 0.6.7: thêm mã lỗi RETURN_QTY_EXCEEDED/ORDER_NOT_RETURNABLE/NO_OPEN_SHIFT, GET /print/agents, OrderReturn.items[].order_discount_share. Chạy lại pnpm gen:api.

- 07/12 (plan) schema/openapi 0.6.6: thêm seed settings.shop_facebook_url (link Facebook shop) và nhắc trong TASK-B-29 AC7.

- 07/12 (plan) openapi 0.6.8: xác nhận StoreProduct.labels[] + flash (FlashInfo) và Product.labels[] đã có từ 0.6.0/0.6.3; mới: PATCH /admin/labels/{id} dùng ProductLabelPatch (partial, mọi trường tùy chọn); GET /products có filter label_id. Chạy lại pnpm gen:api.
