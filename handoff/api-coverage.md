# Đối chiếu API: openapi ↔ backend ↔ frontend (09/12/2026)

Cách làm: `node scripts/api-coverage.mjs` lấy danh sách thao tác trong `docs/04-api/openapi.yaml`, route backend (`backend/internal/**`) và lời gọi ở `frontend/{pos,storefront,packages/api}`. Script so khớp tĩnh nên bỏ sót lời gọi viết nhiều dòng; bảng dưới đã rà tay từng mục.
Nhánh nối: `feat/wire-api` (gộp main + backend lô 6 + PR 8 quay số/vòng quay).

## 1. Đã nối trong đợt này
| Endpoint | Màn hình |
|---|---|
| `POST /pos/shifts/open`, `GET /pos/shifts/current`, `GET /pos/shifts`, `POST /pos/shifts/{id}/close` | POS → Ca làm việc (`/pos/shift`): mở ca, đếm két theo mệnh giá, lý do lệch, lịch sử |
| `GET /reports/store-funnel`, `GET /reports/gift-cost` | Báo cáo → tab Phễu website, Chi phí quà tặng |
| `GET /inventory/receipt-suggestions` | Nhập hàng: tự điền ĐVT/SL/giá/lô/HSD khi thêm SP |
| `GET /inventory/receipts/{id}` (0.7.2) | Nhập hàng: mở phiếu nháp `?draft=ID` (từ đơn đặt hàng NCC) |
| `POST /inventory/adjustments` + `/{id}/complete` | SP → Tồn theo lô → nút Điều chỉnh (hỏng/hết hạn/khác) |
| `POST /inventory/stocktakes/{id}/cancel` | Kiểm kho → trang chênh lệch: Hủy phiên |
| `GET/POST /product-groups`, `PATCH /product-groups/{id}` | SP → Nhóm size (`/products/groups`) |
| `GET /admin/outbox`, `POST /admin/outbox/{id}/retry`, `POST /notifications/zalo-bot/pairing-code` | Cài đặt → Zalo Bot & gửi lỗi |
| `POST /admin/uploads/presign` (0.7.2) | Marketing: tải ảnh banner/bài viết |
| `GET /admin/post-categories` (0.7.2) | Marketing → Bài viết: chọn danh mục |

Đã nối từ trước (script báo thiếu nhầm vì gọi động hoặc nhiều dòng): `/admin/{banners,promotions,vouchers,flash-sales,posts,pages}` (CrudTab), `/products/{id}/images/presign`, `/auth/pin*`, `/settings/public`, `/store/availability`, `/store/events`, `/events/stream`, quà tặng (`/admin/gift-promotions`, `/pos/quote`, `/store/cart/quote`), quay số/vòng quay (`/admin/campaigns*`, `/store/campaigns*`), sổ quỹ, NCC, đặt hàng NCC, kiểm kho, loyalty.

## 2. Chưa nối, có lý do
| Endpoint | Lý do / việc cần |
|---|---|
| `POST /inventory/receipt-scans`, `GET/PATCH .../receipt-scans/{id}[/lines/{n}]` (OCR phiếu NCC) | Backend thiếu endpoint cấp presigned URL cho ảnh phiếu (`/products/{id}/images/presign` chỉ cho ảnh SP; `/admin/uploads/presign` chỉ `banner|post`). Cần thêm `purpose=receipt` (key hợp lệ theo `reKey`) rồi FE mới chụp/tải được. Cờ `ocr_receipt` đang tắt, PoC P-02 chưa chạy |
| `GET /me/home`, `PATCH /me/preferences` | Màn chính STAFF đang dùng `/auth/me` + localStorage (`pin-login/prefs.ts`); chưa có thiết kế badge PENDING |
| `GET /admin/label-icons` | FE dùng bộ icon cục bộ `@symai/ui` (25 icon), không cần gọi |
| `GET /customers/lookup` | POS dùng `GET /customers?q=`; chưa có nhu cầu |
| `GET /orders/{id}/receipt` | Gọi qua `lib/print.ts` bằng `format=escpos`, chưa thử máy in thật |
| `/agent/print/*`, `/webhooks/*`, `GET /healthz` | Dành cho Print Agent, nhà cung cấp bên ngoài, giám sát: không phải của FE |

## 3. Lệch hợp đồng cần plan/backend xử lý
- openapi nhánh này (0.7.1) chưa có các route lô 6 phần 2 đã nằm trong bản 0.7.2 chưa commit ở thư mục chính (`/admin/uploads/presign`, `/admin/post-categories`, `GET /inventory/receipts/{id}`): FE gọi theo mô tả 0.7.2 bằng `call()` không kiểu. Khi 0.7.2 vào main thì gen lại types và đổi sang `api.GET/POST`.
- Response chưa có schema trong openapi: `/pos/shifts/*` (Shift, kết quả chốt ca), `/admin/outbox`, `/reports/store-funnel`, `/inventory/adjustments/{id}/complete`; FE khai kiểu cục bộ.
- `StoreProduct.gift_promos[].ends_at` đã sửa thành nullable trong openapi (backend trả null khi KM không có hạn).
- Servers/domain trong openapi đổi `api.symaishop.vn` → `api.symaishop.com`; URI `type` của Problem vẫn giữ `https://api.symaishop.vn/errors/...` (định danh, có test backend).
- Freeship chỉ Yên Thành: backend vẫn `shipping_fee = 0` (CHECK 0183). Ngoài Yên Thành, storefront ghi "shop sẽ gọi báo phí giao", không thu online. Nếu cần thu phí thật phải đổi BR-25 và migration.
- "Cắt đơn theo ngày": hiểu là giờ chốt đơn trong ngày, mặc định 17:00 (`PUBLIC_ORDER_CUTOFF_HOUR`); storefront hiện "giao trong ngày" hoặc "tính sang ngày mai". Chưa có ở backend/settings, chủ shop xác nhận giờ.
