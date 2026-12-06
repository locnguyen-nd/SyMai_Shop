# Frontend Sỹ Mai Shop

Workspace pnpm gồm:

| Thư mục | Nội dung | Stack |
|---|---|---|
| `pos/` | App POS + Admin + kiểm kho (một app, phân quyền theo role), PWA — `pos.symaishop.vn` | React 18, Vite 8, Tailwind 4, React Router 7, TanStack Query, Zustand |
| `storefront/` | Website đặt hàng — `shop.symaishop.vn` (làm từ F-04/F-07) | Astro + React islands |
| `packages/api/` | Types sinh từ `docs/04-api/openapi.yaml`, client `openapi-fetch`, mock MSW bám spec | TypeScript, MSW 3 |

Yêu cầu: Node 24 (có sẵn). Không cần cài pnpm toàn cục, gọi qua `npx pnpm@10.26.0`.

## 1. Cài dependency (lần đầu, hoặc khi `package.json` đổi)

```powershell
cd D:\SyMaiShop\frontend
npx pnpm@10.26.0 install
```

## 2. Chạy POS/Admin với dữ liệu giả (không cần backend)

```powershell
cd D:\SyMaiShop\frontend\pos
npx pnpm@10.26.0 dev:mock
```

Mở http://localhost:5173. Mock (MSW) chạy ngay trong trình duyệt, trả dữ liệu đúng hình dạng `openapi.yaml`.

Tài khoản demo (chỉ tồn tại trong mock, mật khẩu chung `demo1234`):

| Tên đăng nhập | Vai trò | Vào trang | Thấy menu |
|---|---|---|---|
| `owner` | Chủ shop | Tổng quan | Tất cả (kể cả Cài đặt, Migrate) |
| `manager` | Quản lý | Tổng quan | Như chủ shop, trừ Cài đặt và Migrate |
| `cashier` | Thu ngân | Bán hàng (POS) | POS, Đơn hàng, Sản phẩm, Kiểm kho, Khách hàng |
| `kho` | Thủ kho | Tổng quan | Tổng quan (cận date), Sản phẩm, Nhập hàng, Kiểm kho |

Thử responsive: F12 → Toggle device toolbar, chọn 390×844 (điện thoại), 768×1024 (tablet), 1366×768 (máy quầy).

## 3. Chạy POS/Admin với backend Go thật

Backend do thread backend phụ trách (`backend/`, xem `handoff/TASK-B-01.md`). Khi API đã chạy ở `http://localhost:8080`:

```powershell
cd D:\SyMaiShop\frontend\pos
npx pnpm@10.26.0 dev
```

Vite proxy `/v1` → `http://localhost:8080` nên cookie `refresh_token` (Path=/v1/auth, SameSite=Strict) hoạt động như production. Đăng nhập bằng user OWNER đã seed ở backend (`symaishop seed-owner`). Backend chạy ở cổng khác: tạo `pos/.env.local` theo `pos/.env.example`.

## 4. Kiểm tra trước khi commit

```powershell
cd D:\SyMaiShop\frontend
npx pnpm@10.26.0 -r typecheck
npx pnpm@10.26.0 -r lint
npx pnpm@10.26.0 -r test
npx pnpm@10.26.0 -r build
```

E2E 3 viewport (Playwright, tự bật Vite mock ở cổng 5179):

```powershell
cd D:\SyMaiShop\frontend\pos
npx pnpm@10.26.0 e2e
```

## 5. Khi `openapi.yaml` đổi

```powershell
cd D:\SyMaiShop\frontend
npx pnpm@10.26.0 gen:api
```

Sinh lại `packages/api/src/schema.d.ts`; `typecheck` sẽ báo chỗ code/mock lệch spec mới.

## Quy ước

- Tiền: số nguyên VND, hiển thị bằng `formatVND`. Ngày giờ hiển thị múi giờ Asia/Ho_Chi_Minh.
- Access token chỉ giữ trong bộ nhớ; tải lại trang thì gọi `/auth/refresh` bằng cookie httpOnly. Gặp 401 thì client tự refresh 1 lần rồi gửi lại request.
- Lỗi API là `ApiError` (problem+json): đọc `err.code` (vd. `INSUFFICIENT_STOCK`) và `err.fieldErrors`.
- Responsive (M-01..M-06): sidebar ≥ lg, drawer md–lg, menu đáy < md; `DataTable` tự chuyển sang thẻ dưới md; `FormGrid` 1 → 2 → 3 cột; vùng chạm ≥ 44px.
- Phân quyền UI ở `pos/src/auth/roles.ts`; server vẫn là nơi chặn cuối (403).
