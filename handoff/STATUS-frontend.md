# Trạng thái frontend (cập nhật 08/12/2026, cuối lô 6)

Quy ước: tối đa 2 agent Sonnet 5.5; mock MSW bám `docs/04-api/openapi.yaml` (0.5.2); vai trò OWNER/STAFF; e2e 3 viewport chạy 1 lần cuối lô; commit chỉ `frontend\`; không sửa `backend/`, `docs/`, `deploy/`. Thread mới đọc file này rồi làm tiếp. Chạy/kiểm: `frontend\README.md`; trang: `frontend\PAGES.md`.

## Lô 6 (08/12) — nối API thật lô 5–6 (nhánh feat/frontend-lot6, từ main có openapi 0.7.0)
- **Sổ quỹ**: báo cáo `/reports/cashbook` dùng response thật (`accounts[]` đầu/thu/chi/cuối kỳ + `by_source[]`, chọn cả hai quỹ); thêm **hủy phiếu** (`POST /cash/entries/{id}/cancel`), **tắt/bật/xóa danh mục** (409 `CATEGORY_IN_USE` → báo tắt thay vì xóa). Bỏ số dư chạy theo dòng vì backend không trả dòng sổ.
- **Đặt hàng NCC**: `from-low-stock` trả `{orders, unassigned}` (hiện cảnh báo SP chưa có NCC mặc định); **hủy đơn**; `pdf_url` null → ẩn nút "Mở PDF". `ReceiptsPage` vẫn chưa đọc `?draft=` vì spec chưa có `GET /inventory/receipts/{id}` (chuyển plan/backend).
- **Marketing** (backend dùng `DisallowUnknownFields` nên mỗi tab có `toInput` gửi đúng schema input): banner dùng `image_key` + thứ tự + bật/tắt; khuyến mãi (GIFT dùng `gift_unit_id/gift_qty`, bỏ bắt buộc giá cho quà; trạng thái SCHEDULED/ACTIVE/ENDED/DISABLED); flash sale (`per_customer_limit`); voucher (`total_limit`, lượt/SĐT, khách mới, công khai, bắt đầu/hết hạn; bỏ FREESHIP); bài viết (lưu qua PUT + `/publish` khi lên lịch, bỏ chuyên mục vì chưa có API, bỏ chèn ảnh data-URL); trang tĩnh nhận cả mảng lẫn `{items}`. Mã lỗi nghiệp vụ lô 6 có thông báo tiếng Việt ở `features/admin/http.ts` (`CODE_MESSAGE`), dùng cả ở kiểm kho.
- **Báo cáo**: lãi theo lô hiển thị `label` (backend trả `key` là id); giá trị tồn thêm bảng hàng tồn lâu (`slow_items`, spec chưa khai).
- **Công nợ NCC**: `/suppliers/{id}/debt` không kèm thông tin NCC → lấy tên/mã/SĐT từ `GET /suppliers`; "Trả hàng NCC" báo "máy chủ chưa hỗ trợ" vì backend chưa có `/suppliers/returns`.
- Đã khớp sẵn, không đổi: kiểm kho theo lô (list/scan/variance/submit/apply), tích điểm `customers/{id}/loyalty`, nhãn sản phẩm `/admin/labels`.
- **Chưa làm / spec issue**: upload ảnh banner/bài viết (chưa có presign chung → nhập `image_key`); danh mục bài viết (chưa có endpoint); `slow_items` thiếu trong openapi; chưa chạy e2e 3 viewport và chưa chạy với backend :8081 (Docker hỏng image store) — việc đầu tiên khi Docker khỏe lại: chạy `real-api` và duyệt tay các màn lô 6 với dữ liệu thật; chưa thử thiết bị thật.

## Lô 3 (07/12) — trả hàng, in hóa đơn, e2e thật
- Backend :8081 đã restart từ code hiện tại và chạy `migrate up` (0180–0200; dev DB trước đó thiếu). Types sinh lại từ openapi 0.6.7; sửa lỗi kiểu do spec mới (mock ship=0 theo BR-25, bỏ voucher FREESHIP ở mock, OCR provider thành select).
- **E2E thật** `real-api.spec.ts` 8/8 pass (thêm: bán → trả hàng hoàn chuyển khoản; in qua máy in mạng). Dev DB đã nạp thêm 120 Lon MEJ-900 (lô E2E-1207) vì test Thùng làm cạn kho; máy in dev #1 (NETWORK_AGENT, agent #1 offline) đã tạo.
- **VietQR theo spec 0.6.1**: không tự sinh ref nữa; `/pos/vietqr` bỏ trống ref → dùng `ref` server cấp, đổi tiền gọi lại cùng ref, checkout gửi `order_ref`; 409 CONFLICT (hết hạn 30') → tự cấp QR mới và báo thu ngân.
- **Trả hàng (B-07)**: BE chưa có `GET /orders/lookup` (bị trùng route `/orders/{id}` → 404 "invalid id") nên tìm đơn bằng `GET /orders?q&status=COMPLETED&from&to` (q = mã/SĐT). BE chưa trả `returned_qty` trong Order → tính từ `GET /orders/{id}/returns`. Dùng `OrderReturn` (refund_amount, code, items[]); thông báo cho RETURN_QTY_EXCEEDED / ORDER_NOT_RETURNABLE / NO_OPEN_SHIFT. Hoàn tiền mặt cần ca đang mở.
- **In (B-17)**: `lib/print.ts` + `lib/usePrint.ts`: máy in mặc định → NETWORK_AGENT tạo `POST /print/jobs` (Idempotency-Key, poll job; agent offline thì báo "đã xếp lệnh", không chờ), BROWSER → window.print. Dùng ở màn thanh toán (tự in + nút K80/K58, hiện kết quả) và nút "In lại hóa đơn" ở chi tiết đơn.
- **Cài đặt → Máy in**: thêm/đặt mặc định/xóa máy in, chọn Print Agent, trạng thái agent online/offline, In thử (job thật + trạng thái), danh sách Print Agent, tạo agent → hiện token một lần + tải `config.json` tạo sẵn + 4 bước cài đặt.
- **F-14b (code xong, chưa thử máy thật)**: BLE (Web Bluetooth, tìm characteristic ghi, chia gói 100 byte, nhớ thiết bị trong phiên) và RawBT (`rawbt:base64,...`), lấy byte từ `GET /orders/{id}/receipt?format=escpos`; chỉ chạy khi cờ `print_ble`/`print_rawbt` bật, ngược lại rơi về hộp thoại in. Lần đầu BLE cần bấm nút In (cử chỉ người dùng).
- Test "mej 0" chập chờn: nguyên nhân gõ từng ký tự làm dropdown đổi giữa lúc click; `searchAndPick` dùng `fill` + chờ option.
- Mock: thêm `GET /orders/:id/returns`, OrderReturn mới, `/print/agents`, `/print/jobs`, `/orders/:id/receipt`, `/pos/vietqr` cấp ref.

### Việc còn lại / chuyển plan-backend (lô 3)
- Backend: `GET /orders/lookup` chưa có (route trùng); Order chưa có `returned_qty`; `GET /print/agents` không trả `is_active`; `Printer` response có `ble_name` nhưng schema chưa khai; `q` của `/orders` có chuẩn hóa SĐT 0xxx→84xxx hay không chưa rõ (UI gửi nguyên văn).
- Chưa làm: file `print-agent.exe` để tải (chưa có chỗ host; README `deploy/print-agent/README.md` hướng dẫn build; UI chỉ tải `config.json`); thử BLE/RawBT/K80 trên điện thoại + máy in thật (T-05); BR-25 dọn UI phí ship (ô nhập phí ở chi tiết đơn, voucher FREESHIP ở VouchersTab/storefront còn); `auto_print` theo loại tài liệu và phiếu đóng gói qua job chưa có UI.

## Lô 2 (07/12) — đã xong, chưa test thiết bị thật
- Types sinh lại từ openapi 0.6.1; mock bám spec cho settings (phẳng + PATCH), users (mảng), migrate/*, stock-value, flash-sales, PUT/DELETE marketing; `admin/http.ts` dùng client có kiểu; gỡ cast ở PaymentModal/PinDialog.
- Nối API thật (fallback "—" khi 404 qua `lib/apiState.ts`): Sản phẩm, Nhập hàng, Khách, Tổng quan, Đơn hàng, báo cáo, NCC. Chưa chạy lại với backend :8081 sau lô backend 2 (orders, reports/sales, suppliers, settings, users) — việc đầu tiên lô sau.
- TASK-S-02 (admin Nhãn: CRUD, kéo-thả/↑↓, chọn icon+màu+xem trước, gán hàng loạt, lọc) trên mock; package dùng chung `frontend/packages/ui` (`@symai/ui`: LabelIcon, màu, splitCardLabels). TASK-S-03 (card A, flash, toast, nút Chat gom) trên mock storefront. Code notes đã ghi trong 2 phiếu (vẫn PLANNED — chuyển IN_TEST khi chủ duyệt).
- Kết quả cuối lô: `pnpm -r build` sạch; lint 0 lỗi (12 warning react-refresh; `astro check` chạy được, 0 lỗi); vitest: pos 141, storefront 12, ui 3 pass; e2e storefront 62 pass; e2e pos 3 viewport chạy lại các spec fail: 121 pass, 3 skipped, chỉ 1 test "mej 0" flaky khi máy tải (pass khi chạy riêng).

## Việc còn lại / spec issue (chuyển plan)
- `StoreProduct` trong openapi 0.6.1 thiếu `labels[]`/`flash` (mock đang mở rộng kiểu cục bộ `StoreProductX`); `PATCH /admin/labels/{id}` buộc gửi đủ trường; `GET /products` admin chưa có `labels[]`/`label_id` nên lọc nhãn phía client (≤200 SP).
- Storefront có `LabelIcon.tsx` riêng (9 icon) trùng `@symai/ui` (25 icon) → gộp dùng package chung. Trang chi tiết SP storefront vẫn dùng `far_expiry_label`/`tags`.
- Chưa: axe, Lighthouse a11y, screenshot so mockup A, đo bundle ≤5KB; số "Đã bán" flash chưa cập nhật runtime (chờ S-01); kéo-thả nhãn không chạy cảm ứng (có ↑↓).
- Tab Điểm thưởng chỉ còn 3 tham số, bỏ thông tin cuối hóa đơn/MST vì spec 0.6.1 không có.
- Vẫn còn: F-14b BLE/RawBT, storefront nối API thật (PUBLIC_API_URL, Turnstile, R2), thử điện thoại thật.

## Đã xong (đã commit, lô 1)
- Toàn bộ trang POS/Admin trên mock: khung + đăng nhập + PIN (F-15), Tổng quan, Sản phẩm, Nhập hàng, POS (quét camera liên tục, thanh toán, in K80/K58), Kiểm kho + quét liên tục, Đơn hàng kanban, Khách/công nợ/điểm, CK chưa gán, Đổi trả, NCC, Báo cáo + lãi theo lô, Marketing CMS, Cài đặt (O-17, máy in F-14a, flags), Migrate. Storefront Astro 29 trang trên mock.
- POS nối backend thật: `e2e/real-api.spec.ts` 6/6 pass (tiền mặt Lon/Thùng, VietQR, ghi nợ, tìm "mej", mã lạ); FEFO đúng lô hạn gần trước; xử lý APPROVAL_REQUIRED (PIN từng action, gồm BELOW_COST), INSUFFICIENT_STOCK, PRICE_CHANGED. Types đã sinh lại từ openapi 0.5.2.
- Sản phẩm, Nhập hàng, Khách tải được với API thật.

## Chạy với backend thật (dev)
- Docker Desktop phải bật. Container `symai-api` ở **:8081** (8080 bị `AgentService.exe` chiếm), DB `deploy-db-1`. Rebuild backend từ `backend/` khi code đổi.
- Frontend: `cd frontend\pos; $env:VITE_API_PROXY='http://localhost:8081'; npx pnpm@10.26.0 dev` (http://localhost:5173).
- Tài khoản dev `devowner`, mật khẩu ở `/tmp/symai_pw` (Git Bash), không commit. Seed: `SEED_USER=devowner SEED_PASSWORD=... API_BASE=http://localhost:8081 node scripts/seed-dev.mjs`.
- E2E thật: `E2E_REAL_API=1 E2E_BASE_URL=http://localhost:5173 E2E_USER=devowner E2E_PASSWORD=... npx pnpm@10.26.0 exec playwright test e2e/real-api.spec.ts --project=desktop`.
- Cấu hình ngân hàng dev (bank.bin/account_no/account_name) đã insert thẳng SQL vì `PUT /settings/{key}` chỉ nhận số nguyên.

## Lỗi/thiếu đã biết (chuyển plan/backend)
1. Backend chưa có `GET /v1/orders`, `GET /v1/reports/sales`, `GET /v1/suppliers` (404) → Đơn hàng kanban, Tổng quan (khối doanh thu), Nhập hàng (NCC) báo lỗi trên API thật.
2. VietQR: webhook khớp `SM\d{10}` (mã đơn sinh sau khi tạo) nhưng POS gọi `/pos/vietqr` trước khi có đơn; FE đang tự sinh ref. Cần chốt cách gắn ref vào đơn.
3. `PUT /settings/{key}` chỉ nhận số nguyên; cấu hình chuỗi (bank.*) cần endpoint.
4. Spec 0.5.2 thiếu `approval_tokens` trong PosOrderInput, `BELOW_COST` trong verify-pin.action, mô tả `Problem.meta` còn ví dụ `shortages` → FE còn cast kiểu ở `PaymentModal.tsx`, `PinDialog.tsx`; gỡ khi spec bổ sung.
5. Spec còn thiếu từ trước: `/brands` `/categories`, `GET/PUT /customers/{id}`, schema response receipts/returns/lookup, ticket SSE, StoreProduct thiếu category/factor.
6. Mock chưa cập nhật theo spec 0.5.1/0.6 cho: `/settings`, `/users`, `/migrate/*`, `/reports/stock-value`, `/admin/flash-sales`, PUT/DELETE marketing (mock đang tự định nghĩa, `features/admin/http.ts` là client không kiểu).

## Chưa làm / rủi ro
- Chưa test điện thoại thật (camera quét, rung, flash, in K80); camera cần HTTPS.
- Chưa chạy `pnpm build`/`lint` toàn workspace và e2e tổng 3 viewport sau khi gộp lô A+B+POS thật; M-04 chưa chạy cho /reports, /marketing, /settings, /migrate, màn PIN, màn chính STAFF.
- `astro check` lỗi thiếu `@emnapi/core` (dùng tsc + `astro build`).
- Placeholder cần chủ shop: địa chỉ, hotline, Zalo/Messenger, MST, số ngày đổi trả, hạng/tỉ lệ điểm.

## Việc kế tiếp (thứ tự)
1. Cập nhật mock + bỏ `admin/http.ts` cast theo spec 0.5.2/0.6 (settings, users, migrate, stock-value, flash-sales, PUT/DELETE).
2. Nối API thật khi backend bàn giao: orders, reports/sales, suppliers, khách/công nợ, CK chưa gán; kiểm Kiểm kho thật.
3. F-14b in BLE/RawBT sau flag; share PDF/ảnh.
4. Storefront nối API thật (`PUBLIC_API_URL`, Turnstile, R2), sửa `astro check`.
5. `pnpm -r build/lint/test`, e2e 3 viewport 1 lần, review gộp (authz, PIN, idempotency), rồi thử thiết bị thật.

- 2026-12-07 (plan) QUYẾT ĐỊNH spec openapi 0.6.1 (schema.sql mục 17):
  1. VietQR ref: `POST /pos/vietqr` bỏ trống `ref` → server cấp mã đơn BR-08 (bảng `order_refs`, hết hạn 30', trả `ref`+`expires_at`); đổi số tiền = gọi lại cùng ref; `POST /pos/orders` gửi `order_ref` → orders.code; ref sai/đã dùng/hết hạn/không phải của mình → 409 CONFLICT; CK về trước khi có đơn được tự khớp lúc checkout.
  2. `PUT/GET /settings/{key}` nhận `{value: <JSON bất kỳ>}` (chuỗi, số, boolean, object) kiểm kiểu theo khóa; khóa ngân hàng dạng dotted: `bank.bin`, `bank.account_no`, `bank.account_name`; khóa lạ → 404, sai kiểu → 422.
  3. `/auth/verify-pin` action thêm `BELOW_COST`, `RETURN_OVER_WINDOW` (kèm `reason` bắt buộc cho hai action này); trả `expires_at`, `approver`; token gắn đúng action; checkout nhận `approval_tokens[]` (mảng, `approval_token` đơn deprecated). Bảng `approval_tokens` cần migration mới thêm: action BELOW_COST/RETURN_OVER_WINDOW, cột `requested_by`, `reason` (0130 hiện chưa có).
  4. PRICE_CHANGED / INSUFFICIENT_STOCK / OUT_OF_STOCK / APPROVAL_REQUIRED(BELOW_COST): `meta.lines[]` = ProblemLine của MỌI dòng lỗi {line_index, unit_id, reason, requested_qty, available_qty, client_price, server_price, below_cost}; không bao giờ trả giá vốn; `meta.shortages` bỏ (deprecated 1 phiên bản).

- 2026-12-07 (plan) spec 0.6.3: (1) Không thu phí ship (BR-25): shipping_fee luôn 0, bỏ FREESHIP/free_shipping/shipping_fee trong transition, storefront hiện "Miễn phí giao hàng" (backend: B-09 AC7 migration 0183 CHECK shipping_fee=0). (2) Thông tin shop thật seed vào settings (shop_name/owner/address/phone/facebook_name; backend B-29 AC7 migration 0184); hóa đơn/footer đọc từ settings, không hard-code; thêm Settings.shop_owner_name/shop_facebook_name/shop_facebook_url. (3) OCR: đồng ý gửi ảnh ra AI ngoài, model rẻ/miễn phí, provider đổi được (ocr_provider gemini|anthropic|openai_compat, ocr_model, ocr_base_url); mặc định PoC gemini-2.5-flash-lite bậc miễn phí; phiếu handoff/TASK-B-23.md, tài liệu docs/06-integrations/ocr.md; flag ocr_receipt mặc định tắt.

- 2026-12-07 (plan) spec 0.6.4: Settings thêm shop_hours, shop_zalo_url, shop_messenger_url (string; rỗng = không hiển thị), có trong /settings/public; seed rỗng trong schema.sql, backend thêm vào migration seed 0184 (TASK-B-29 AC7, ON CONFLICT DO NOTHING). Chủ shop điền giá trị thật trong Cài đặt.

- 2026-12-07 (plan) spec 0.6.5: StoreProduct thêm labels[], flash, nearest_expiry_month, sku, gtin, updated_at (far_expiry_label deprecated); thêm GET /store/availability?slugs= (≤50, CDN 60s), POST /store/events (JSON hoặc text/plain, ≤20 sự kiện, không PII), GET /reports/store-funnel; schema.sql mục 20 store_events. Backend: handoff/TASK-B-30.md (xếp ngay sau B-09).

- 07/12 (plan) openapi 0.6.7: thêm mã lỗi RETURN_QTY_EXCEEDED/ORDER_NOT_RETURNABLE/NO_OPEN_SHIFT, GET /print/agents, OrderReturn.items[].order_discount_share. Chạy lại pnpm gen:api.

- 07/12 (plan) schema/openapi 0.6.6: thêm seed settings.shop_facebook_url (link Facebook shop) và nhắc trong TASK-B-29 AC7.

- 07/12 (plan) openapi 0.6.8: xác nhận StoreProduct.labels[] + flash (FlashInfo) và Product.labels[] đã có từ 0.6.0/0.6.3; mới: PATCH /admin/labels/{id} dùng ProductLabelPatch (partial, mọi trường tùy chọn); GET /products có filter label_id. Chạy lại pnpm gen:api.

## Lô 4 (07/12)
- **Storefront**: nối `/store/orders`, `/store/availability`, `/store/orders/lookup`; shortages đọc từ `meta.lines`; 409 `IDEMPOTENCY_CONFLICT` được xử lý (`lib/problem.ts`, `CheckoutView`, `LookupView`). `validateVoucher` đọc `free_shipping` bằng cast vì spec chưa khai báo trong response.
- **POS chuông**: SSE + Web Push (`features/notifications`, `public/push-sw.js`), có nút bật/tắt push theo thiết bị và OWNER gửi tin thử.
- **Chi tiết đơn**: xử lý 409 `CONFLICT` (backend trả 409, không phải 412, khi `If-Match` lệch) và `INSUFFICIENT_STOCK`.
- **Đổi trả**: dùng `GET /orders/lookup` + `returned_qty`.
- **Sổ quỹ `/cashbook`** và **đặt hàng NCC `/purchase-orders`**: mới chạy trên mock. Spec còn thiếu: schema response cho categories/recurring/cashbook/net-profit/PO; hủy PO; sửa/xóa danh mục. `from-low-stock` tạo PO DRAFT ngay. `ReceiptsPage` chưa đọc `?draft=`.
- **Kiểm tra**: `gen:api`, `pnpm -r build`, `-r lint`, `-r test` sạch (pos 166, storefront 17, ui 3 test pass; lint chỉ còn warning react-refresh). Đã sửa lỗi kiểu `PoEditor.tsx`, `lib/print.ts`, `CheckoutView.tsx` và lint `Bell.tsx`.

## Quản trị đợt 2 (09/12, PR 10)
- **Nguyên nhân "route not found"** (kiểm kho, khách, NCC, Marketing & Blog): `origin/main` chưa có backend lô 6; PR 10 gộp `feat/backend-lot6` vào. Merge PR 10 rồi deploy lại backend là hết.
- Tổng quan có "Đơn gần đây"; Đổi trả tìm theo SĐT (≥ 9 số tự tìm) rồi chọn hóa đơn; Đơn web có nút "Xác nhận tất cả".
- Sản phẩm: cột ảnh nhỏ bấm xem ảnh lớn, mã SKU tự gợi ý từ tên và không trùng (thêm `-2`, `-3`), nút Xóa = ngừng bán (`is_active=false`, `Bán lại` để khôi phục). Spec openapi thêm `is_active`, `is_web_visible` vào `ProductInput` (backend đã nhận sẵn).
- Cài đặt: tab "Menu" cho OWNER ẩn/hiện mục menu (khóa `menu_hidden`, backend thêm vào `settingDefs`, chưa biên dịch được ở máy này).
- Báo cáo: chọn nhanh kỳ, thẻ KPI so kỳ trước, tỉ trọng doanh thu theo kênh.
- **Thiếu backend (chưa làm nút Xóa)**: nhà cung cấp, khách hàng chưa có DELETE hoặc `is_active`; phiếu nhập/đơn đã có Hủy. Cần backend bổ sung rồi nối nút.
- Chưa chạy được e2e với backend thật (Docker treo, cần khởi động lại Docker Desktop).
