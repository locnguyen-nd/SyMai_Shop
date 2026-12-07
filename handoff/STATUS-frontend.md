# Trạng thái frontend (cập nhật 06/12/2026, chiều)

Quy ước làm việc: tối đa 2 agent Sonnet 5.5 song song; mock MSW bám `docs/04-api/openapi.yaml` (v0.5); vai trò OWNER/STAFF; e2e 3 viewport chạy 1 lần cuối lô; commit chỉ `frontend\`. Hướng dẫn chạy: `frontend\README.md`. Danh mục trang: `frontend\PAGES.md`.

## Đã xong và đã commit (trên mock)
- F-01 + F-13a: khung POS/Admin (Vite 8, React 18, Tailwind 4), đăng nhập theo vai trò (đã khớp backend thật), layout responsive (sidebar/drawer/menu đáy), DataTable→thẻ, PWA, gói `@symai/api` (types sinh từ OpenAPI + client + mock).
- F-02: sản phẩm (form đơn vị + mã vạch + ảnh), nhập hàng, tổng quan.
- F-03/F-13b: POS (quét camera liên tục, nhiều tab đơn, thanh toán tiền mặt/CK/nợ/kết hợp, PIN, in K80/K58).
- F-04/F-07/F-09b: storefront Astro 29 trang (trang chủ, danh mục, SP, giỏ/checkout, khuyến mãi, blog, giới thiệu, điểm của tôi).
- F-11: kiểm kho điện thoại + quét liên tục (camera ghim, +1 mỗi lần quét).
- F-05/F-05b/F-03b + khách/công nợ/điểm: đơn hàng kanban, khách, CK chưa gán, đổi trả.

## Đang dở khi ngắt (chưa commit nếu chưa thấy trong `git log`)
- Admin lô B (agent): NCC (F-12), báo cáo + lãi theo lô (F-06), CMS marketing (F-08/F-10), cài đặt (O-17, máy in F-14a), migrate, F-15 (PIN, màn chính).
- Nối POS/Admin với API thật (agent): dựng backend nền :8080, seed dữ liệu, chạy luồng bán 1 đơn, sửa lệch spec. Container backend để chạy nền.
- Kiểm tra `git status frontend` để biết file chưa commit.

## Rủi ro / việc người dùng cần biết
- Chưa thử trên điện thoại thật: quét camera (rung, flash, tự +1), in K80. Camera cần HTTPS.
- `astro check` không chạy được (thiếu `@emnapi/core`); đang dùng `tsc` + `astro build`.
- Chưa chạy `pnpm build/lint` toàn workspace và e2e tổng sau khi gộp các lô.
- Spec issue đã ghi trong báo cáo từng agent (chưa tổng hợp cho plan): thiếu `/brands` `/categories`, `GET/PUT /customers/{id}`, schema response của receipts/returns/lookup, `RETURN_OVER_WINDOW` cho verify-pin, enum lỗi VOUCHER/ALREADY_ASSIGNED, ticket SSE, cách cấp mã đơn trước cho VietQR.
- Placeholder cần chủ shop: địa chỉ, hotline, Zalo/Messenger, MST, số ngày đổi trả, hạng/tỉ lệ điểm.

## Kế hoạch ngày mai 07/12 (theo thứ tự ưu tiên)
1. Nhận báo cáo lô B + nối API thật; commit; chạy `tsc -b`, `eslint`, `vitest`, `pnpm build` toàn workspace; sửa lỗi.
2. POS chạy thật với backend: bán 1 đơn tiền mặt + VietQR + ghi nợ, tồn giảm đúng lô FEFO; ghi lỗi backend cho thread backend.
3. Nối API thật lần lượt: sản phẩm/nhập hàng/tổng quan → khách/công nợ → đơn web → CK chưa gán (khi backend bàn giao B-07/B-09/B-10).
4. F-14a/b: in từ điện thoại (cấu hình máy in, Chia sẻ PDF/ảnh; BLE/RawBT sau flag).
5. Storefront nối API thật (`PUBLIC_API_URL`), Turnstile, ảnh R2, `astro check`.
6. e2e tổng 3 viewport 1 lần + review gộp (security: authz, PIN, idempotency); sau đó test thiết bị thật.

- 2026-12-07 (plan): docs/04-api/openapi.yaml sửa trùng key components.schemas.User (gộp một schema), bản 0.5.2, validate OK (120 path); chạy lại `pnpm gen:api`.

- 2026-12-07 (plan): spec v0.6 — schema.sql thêm product_labels/product_label_links (migration 0180_product_labels.sql), openapi 0.6.0 (126 path, validate OK) thêm tag labels: /admin/labels*, /admin/products/{id}/labels, /admin/label-icons; Product.labels[] + Product.flash; Product.tags deprecated; mã lỗi LABEL_CODE_EXISTS/LABEL_IN_USE/LABEL_SYSTEM/ICON_UNKNOWN/LIMIT_REACHED.
