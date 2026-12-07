# Trạng thái frontend (cập nhật 07/12/2026)

Quy ước: tối đa 2 agent Sonnet 5.5; mock MSW bám `docs/04-api/openapi.yaml` (0.5.2); vai trò OWNER/STAFF; e2e 3 viewport chạy 1 lần cuối lô; commit chỉ `frontend\`; không sửa `backend/`, `docs/`, `deploy/`. Thread mới đọc file này rồi làm tiếp. Chạy/kiểm: `frontend\README.md`; trang: `frontend\PAGES.md`.

## Đã xong (đã commit)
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
