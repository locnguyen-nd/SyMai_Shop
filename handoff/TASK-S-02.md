# TASK-S-02: Nhãn sản phẩm – trang quản trị (CRUD, chọn icon/màu, gán, hàng loạt)
Status: PLANNED | Owner: code | Sprint: W2-W3 | Spec version: v0.5 (xem docs/05-ui/storefront-review.md mục 7.4)
Phụ thuộc: TASK-S-01 (API; có thể làm trước trên mock MSW).

## Mục tiêu
Trang "Nhãn sản phẩm" ở admin: danh sách kéo-thả, form thêm/sửa có lưới icon + bảng màu + xem trước card A, công tắc bật/tắt, xóa có cảnh báo; chọn nhãn trong form sản phẩm; gán/gỡ hàng loạt trong danh sách sản phẩm.

## Phạm vi file
frontend/pos/src (trang admin cài đặt/nhãn, form sản phẩm, danh sách sản phẩm), frontend/packages (thư viện icon dùng chung + component `LabelIcon`, `ProductCard` preview), packages/api mock + schema.

## Acceptance Criteria
- AC1: Given OWNER When mở Cài đặt → Nhãn Then thấy 3 nhãn hệ thống, kéo-thả/nút ↑↓ đổi thứ tự và lưu qua PUT /admin/labels/order.
- AC2: Given form thêm nhãn When chọn icon, màu, nhập tên Then bản xem trước card A hiển thị icon đúng màu ngay lập tức; lưu → xuất hiện trong danh sách.
- AC3: Given nhãn đang gán 23 SP When bấm Xóa Then hộp thoại cảnh báo 23 SP, mặc định hành động "Tắt nhãn"; nhãn hệ thống không có nút xóa.
- AC4: Given STAFF Then trang chỉ đọc (không có nút thêm/sửa/xóa/kéo thả).
- AC5: Given form sửa sản phẩm Then chọn nhiều nhãn bằng chip có icon; nhãn tự động hiển thị khóa với ghi chú "Tự động theo hạn dùng".
- AC6: Given chọn 10 SP trong danh sách When "Gán nhãn" Then gọi assign, toast "Đã gán cho 10 sản phẩm"; bộ lọc theo nhãn hoạt động.
- AC7: Responsive 360px → 1920px: drawer desktop, full-screen mobile, mọi nút ≥44px; a11y: lưới icon điều hướng bằng bàn phím, có nhãn đọc màn hình.

## Test bắt buộc
Playwright (360px và 1280px) cho AC1–AC6 trên mock; kiểm thử RBAC STAFF; axe không lỗi nghiêm trọng.

## Code notes (code ghi)
2026-12-07 (code FE, theo openapi 0.6.1 + mock MSW; chưa nối backend thật, chưa chạy e2e):
- **Package dùng chung `frontend/packages/ui` (`@symai/ui`)**: `LabelIcon` (role=img, aria-label, tooltip, style nội tuyến - không cần Tailwind), `LabelGlyph`, bộ 25 icon (`LABEL_ICONS`/`LABEL_ICON_KEYS`), bảng 7 màu (`LABEL_COLORS`, `colorOf`), `splitCardLabels` (3 icon + "+N"). Storefront (agent B) import `@symai/ui` thay vì `storefront/src/components/LabelIcon.tsx` (bản cục bộ có 9 icon, nên gộp vào đây). Thêm dependency: `"@symai/ui": "workspace:*"` trong `package.json` của app dùng.
- **Trang admin**: `pos/src/features/labels/` - `LabelsAdmin.tsx` (danh sách kéo-thả HTML5 + nút ↑↓ → `PUT /admin/labels/order`; bật/tắt; form thêm/sửa trong Modal: lưới icon điều hướng phím mũi tên/Home/End dạng radiogroup, bảng màu, xem trước card A cập nhật tức thì; hộp thoại xóa cảnh báo N SP, mặc định "Tắt nhãn", nhãn hệ thống không có nút Xóa; STAFF chỉ đọc), `LabelsPage.tsx` (route `/labels`, quyền `labels` = OWNER+STAFF; thêm vào menu), nhúng thêm ở Cài đặt → tab "Nhãn".
- **Form sản phẩm**: `LabelPicker.tsx` (chip có icon; nhãn tự động khóa "Tự động theo hạn dùng"; tối đa 6 nhãn; lưu riêng qua `PUT /admin/products/{id}/labels` nên STAFF cũng gán được). Đã gỡ khối "Nhãn nổi bật trên web" dựa trên `tags` (deprecated v0.6).
- **Danh sách sản phẩm**: cột Nhãn (icon), bộ lọc theo nhãn (lọc phía client trên `Product.labels`), chọn nhiều dòng (DataTable thêm prop `selection`) + `BulkAssignBar` (Gán/Gỡ → `POST /admin/labels/{id}/assign`, thông báo "Đã gán cho N sản phẩm").
- **Mock**: `packages/api/src/mock/labels.ts` (đăng ký ở `handlers.ts`): /admin/labels (GET/POST/PATCH/DELETE ?force), /order, /{id}/assign, /admin/products/{id}/labels, /admin/label-icons; giữ `Product.labels` đồng bộ trên sản phẩm mock; mã lỗi LABEL_CODE_EXISTS/LABEL_IN_USE/LABEL_SYSTEM/ICON_UNKNOWN/LIMIT_REACHED đúng spec.
- **Unit test**: `features/labels/logic.test.ts` (moveItem, nextGridIndex, codeFromName, validate, deletePlan, toggleLabelId), `packages/ui/src/ui.test.ts`. E2E đã viết `pos/e2e/labels.spec.ts` (AC1-AC6, RBAC STAFF) nhưng CHƯA chạy (chờ lượt e2e 3 viewport cuối lô); chưa có axe.
- **Spec issue** (chuyển plan): (1) `PATCH /admin/labels/{id}` dùng `ProductLabelInput` có `code,name,icon_key` bắt buộc → PATCH một phần (tắt/bật) phải gửi đủ trường; nên là schema partial. (2) `GET /products` (admin) cần trả `labels[]` và nên có query `label_id` để lọc ở server; hiện FE lọc client trên tối đa 200 SP. (3) `/admin/products/{id}/labels` và `labels/{id}/assign` có thể trả `LIMIT_REACHED`, nên mô tả `meta` (SP nào vượt). (4) Thiếu mã lỗi `LABEL_IN_USE.meta.product_count` trong schema `Problem.meta` (đang đọc qua index signature).
- Còn dở: kéo-thả cảm ứng (HTML5 DnD không chạy trên điện thoại - đã có nút ↑↓ thay thế); dùng `@symai/ui` trong storefront do agent B; chạy e2e + axe.
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 2,5 ngày FE)
