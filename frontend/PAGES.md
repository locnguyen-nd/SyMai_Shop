# Danh mục trang frontend (breadth-first, chạy trên mock bám OpenAPI)

Trạng thái: ✅ xong · 🔄 đang làm · ⬜ chưa. Mỗi trang phải đạt M-01..M-06 (390×844, 768×1024, 1366×768).
Dùng chung: `DataTable`, `FormGrid`, `Card`, `Drawer`, `BarcodeScanner`. Vai trò chỉ còn OWNER/STAFF (`can()` ở `pos/src/auth/roles.ts`).

## POS/Admin (`pos/`)
| Route | Trang | Task | Trạng thái |
|---|---|---|---|
| /login | Đăng nhập (mock: owner/staff) | F-01 | ✅ |
| /login (PIN) | Chọn tên + bàn phím PIN, đăng ký thiết bị | F-15 | ✅ |
| / | Tổng quan: KPI, cận date, sắp hết | F-02 | ✅ |
| / (STAFF) | Màn chính 4 nút lớn + số đếm, màn mặc định theo người | F-15 | ✅ |
| /pos | Bán hàng: quét, giỏ nhiều tab, thanh toán, in K80/K58 | F-03/F-13b | 🔄 |
| /pos/returns | Đổi trả theo hóa đơn | F-03b | ✅ |
| /orders, /orders/:id | Đơn hàng: kanban đơn web, chi tiết, timeline | F-05 | ✅ |
| /products, /products/new, /products/:id | Sản phẩm | F-02 | ✅ |
| /receipts | Nhập hàng | F-02 | ✅ |
| /stocktakes, /:id, /:id/variance | Kiểm kho điện thoại | F-11 | 🔄 (dở) |
| /customers, /customers/:id | Khách hàng, sổ công nợ, điểm/hạng | F-05/F-09 | ✅ |
| /suppliers, /suppliers/:id | NCC: nợ, ledger, trả nợ, trả hàng | F-12 | ✅ |
| /purchase-orders | Đặt hàng NCC: gợi ý từ hàng sắp hết, gửi (văn bản Zalo + PDF), nhận hàng → phiếu nhập nháp (OWNER, mock) | O-15 | 🔄 mock |
| /cashbook | Sổ quỹ: phiếu thu/chi, chi định kỳ + xác nhận số thật, sổ quỹ CASH/BANK, lãi thực, danh mục (OWNER, mock) | O-13 | 🔄 mock |
| /unmatched-transfers | CK chưa gán | F-05b | ✅ |
| /reports (doanh thu, lãi gộp theo lô, top SP, giá trị tồn) | Báo cáo | F-06 | ✅ |
| /marketing (banner, khuyến mãi, flash sale, voucher, bài viết, trang tĩnh) | CMS | F-08/F-10 | ✅ |
| /settings (shop, VietQR, người dùng + PIN, thông báo, ngưỡng O-17, máy in F-14a, hạng/tỉ lệ điểm) | Cài đặt | F-06/F-09/F-14a | ✅ |
| /migrate | Migrate KiotViet | F-06 | ✅ |

## Storefront (`storefront/`)
Trang chủ, danh mục + lọc, chi tiết SP, giỏ, checkout, thành công, tra cứu đơn (F-04 🔄); khuyến mãi/flash sale, blog, bài viết, giới thiệu/chính sách, điểm của tôi, landing (F-07/F-09b/F-10 🔄 đã giao cho agent storefront).

