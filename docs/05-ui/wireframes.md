# Thiết kế giao diện — Wireframe mô tả (v0.3)

> Bản thiết kế trực quan (mockup) nằm ở canvas: https://claude.ai/artifact/9jWw8NBSGgwXo2yAd1UewZ — file nguồn trong `design/project/`. v0.2 thêm các trang kéo khách: Trang chủ, Khuyến mãi, Blog kiến thức, Bài viết, Giới thiệu (xem business-requirements mục H).

Stack: React 18 + Vite + TailwindCSS + TanStack Query + Zustand (state giỏ POS) + React Router. 2 app trên Cloudflare Pages:
- `pos.symaishop.vn` — POS + Admin (cùng app, phân route theo role), PWA.
- `shop.symaishop.vn` — Storefront, mobile-first, **Astro SSG** (trang chủ, SP, khuyến mãi, blog, giới thiệu) + React islands cho giỏ hàng, lọc, checkout (ADR-11).

**Responsive cho toàn bộ dự án (v0.3, yêu cầu M-01..M-06):** mobile-first Tailwind, breakpoint `sm 640 / md 768 / lg 1024 / xl 1280`. Mẫu chung:
| Thành phần | < md (điện thoại) | md–lg (tablet) | ≥ lg (desktop) |
|---|---|---|---|
| Điều hướng Admin | Menu đáy 5 mục + drawer "Thêm" | Drawer trái | Sidebar cố định |
| Bảng dữ liệu | Danh sách thẻ (cột chính + hành động) | Bảng cuộn ngang | Bảng đầy đủ |
| POS | 1 cột, tổng + Thanh toán dính đáy, nút camera | 1 cột rộng / 2 cột ngang | 2 cột + phím tắt |
| Form | 1 cột | 2 cột | 2–3 cột |
| Storefront | Bottom nav | Bottom nav | Header menu ngang, lưới 4 cột |
Canvas có mẫu điện thoại: POS, kiểm kho (quét + lệch), Admin tổng quan, điểm thành viên; desktop: lãi gộp theo lô.

Design token: màu chủ đạo hồng pastel `#F472B6` + xanh mint `#34D399` (mẹ & bé), font Be Vietnam Pro, bo góc 12px, cỡ chữ tối thiểu 14px (POS 16px).

## 1. POS — Màn hình bán hàng (desktop 1366×768, ưu tiên bàn phím)

```
┌──────────────────────────────────────────────────────────────────────────────┐
│ Sỹ Mai Shop POS │ Ca: Lan (08:00) │ 🔔 2 đơn web │ [Đơn 1][Đơn 2][+]  │ ⚙ │
├───────────────────────────────────────────────┬──────────────────────────────┤
│ [🔍 Quét mã / tìm "mej 0"…            ] (F2)  │ KHÁCH: [🔍 SĐT/tên   ] (F4)  │
│ ┌ gợi ý dropdown ──────────────────────────┐  │  Chị Hoa – 0912…  Nợ: 350k   │
│ │ Sữa Meiji số 0 800g  Lon 520k  Tồn 8     │  ├──────────────────────────────┤
│ │ Sữa Meiji số 0 800g  Thùng 3,0tr Tồn 1   │  │ Tạm tính        2.080.000    │
│ └──────────────────────────────────────────┘  │ Giảm giá (F6)     -20.000    │
│ # │ Sản phẩm            │ĐVT  │SL  │Đ.giá │TT │ ─────────────────────────── │
│ 1 │ Meiji số 0 800g     │Lon ▾│[2] │520k  │1,04tr│ KHÁCH CẦN TRẢ  2.060.000  │
│   │ HSD gần nhất 20/12/26 ⚠ cận date          │                              │
│ 2 │ Bỉm Merries M58     │Bịch▾│[2] │520k  │1,04tr│ [ TIỀN MẶT  F8 ]          │
│   │                                           │ [ CHUYỂN KHOẢN F9 ]          │
│                                               │ [ GHI NỢ  F10 ]              │
│                                               │ [ KẾT HỢP ]                  │
│ F3: sửa SL  Del: xóa dòng  F7: treo đơn       │ Ghi chú: [              ]    │
└───────────────────────────────────────────────┴──────────────────────────────┘
```
Hành vi:
- Ô quét luôn focus; input kết thúc Enter trong < 50ms giữa ký tự → coi là quét mã → `GET /pos/lookup?barcode=`. Gõ tay → debounce 150ms → `?q=`.
- Đổi ĐVT trong dòng (Lon ↔ Thùng) → đổi giá theo unit.
- Cảnh báo vàng nếu lô FEFO sẽ xuất < 90 ngày (để nhân viên báo khách).
- Giỏ hàng lưu localStorage theo tab đơn (khôi phục khi F5/mất mạng).
- Mỗi lần mở modal thanh toán sinh `Idempotency-Key` mới; bấm lại khi timeout dùng lại key.

### Modal thanh toán
```
┌ THANH TOÁN – 2.060.000 ─────────────────────┐
│ Tiền mặt khách đưa: [ 2.100.000 ]           │
│ Gợi ý: [2.060k] [2.100k] [2.200k] [2.500k]  │
│ Tiền thừa:                40.000            │
│ ─────────────────────────────────────────── │
│ ☐ In hóa đơn K80   ☐ K58                    │
│            [Hủy Esc]   [Hoàn tất ⏎]          │
└─────────────────────────────────────────────┘
```
Chuyển khoản: hiển thị VietQR lớn + trạng thái "Đang chờ… ⏳" → SSE `payment.received` → "✅ Đã nhận 2.060.000" → tự hoàn tất. Nút "Xác nhận tay" (khi chưa dùng SePay).

### Hóa đơn K80 (72mm in được)
```
        SỸ MAI SHOP
  Sữa – Bỉm – Mẹ & Bé
  <địa chỉ> – <hotline>
--------------------------------
HĐ: SM2612060012   06/12/26 10:21
TN: Lan   KH: Chị Hoa
--------------------------------
Meiji số 0 800g (Lon)
  2 x 520.000         1.040.000
Merries M58 (Bịch)
  2 x 520.000         1.040.000
--------------------------------
Tạm tính              2.080.000
Giảm giá                -20.000
TỔNG                  2.060.000
Tiền mặt              2.100.000
Tiền thừa                40.000
Nợ cũ / Nợ mới         350k/350k
--------------------------------
 [QR Zalo]      [QR Messenger]
 Quét để đặt hàng lần sau
    Cảm ơn mẹ & bé! ♥
```
CSS: `@page { size: 80mm auto; margin: 0 }`, body width 72mm; K58 → 48mm. Chrome `--kiosk-printing` để in không hộp thoại.

## 2. Admin (cùng app POS, sidebar trái)
| Màn hình | Thành phần chính |
|---|---|
| Dashboard | 4 KPI (doanh thu hôm nay, số đơn, lãi gộp, đơn web chờ); bảng "Cận date" (tab <90 ngày đỏ / <180 vàng / hết hạn); bảng "Sắp hết hàng"; biểu đồ doanh thu 7/30 ngày theo kênh. |
| Sản phẩm | Bảng lọc (hãng, nhóm, trạng thái, còn/hết); form SP: thông tin, nhãn, ảnh (kéo thả, crop, resize WebP), **bảng đơn vị** (tên, quy đổi, giá POS, giá web, mã vạch – thêm nhiều), tồn theo lô (chỉ đọc). |
| Nhập hàng | Phiếu nhập: chọn NCC, quét mã thêm dòng, cột: ĐVT, SL, giá nhập, **số lô, HSD (bắt buộc nếu track_expiry)**; tổng tiền; Lưu nháp / Hoàn tất. |
| Kiểm kê | Chọn nhóm/hãng → danh sách lô + tồn hệ thống → nhập thực tế → chênh lệch → gửi duyệt. |
| Đơn hàng | Tab: Đơn web (kanban NEW/CONFIRMED/PACKING/SHIPPING) & Tất cả; chi tiết đơn có timeline trạng thái, lô đã xuất, nút chuyển trạng thái, in phiếu giao, mở Zalo/Messenger khách. |
| Khách hàng | Danh sách, lọc "đang nợ"; chi tiết: lịch sử mua, **sổ công nợ**, nút Thu nợ. |
| CK chưa gán | Danh sách giao dịch ngân hàng không khớp → gán vào đơn. |
| Báo cáo | Doanh thu, lãi gộp, top SP, giá trị tồn; xuất CSV/Excel. |
| Cài đặt | Thông tin shop (in hóa đơn), tài khoản ngân hàng VietQR, user & role, kênh thông báo, tồn an toàn, hạn giữ chỗ. |
| Migrate KiotViet | Upload file → preview lỗi → chạy thử (dry-run) → import (chỉ OWNER). |

## 3. Storefront (mobile 375px first)
```
┌───────────────────────────┐   ┌───────────────────────────┐
│ ☰  SỸ MAI SHOP     🔍  🛒2 │   │ ← Sữa Meiji số 0 800g      │
│ [🔍 Tìm sữa, bỉm…        ] │   │ [   ảnh lon sữa (swipe)  ] │
│ (Sữa bột)(Bỉm)(Ăn dặm)(…) │   │ 🏷 Date xa T12/2027 🎁     │
│ Bé: (0-6M)(6-12M)(1-3Y)(3Y+)│  │ 520.000đ  ̶5̶5̶0̶.̶0̶0̶0̶         │
│ ┌──────────┐┌──────────┐  │   │ Chọn: (Lon 520k)(Thùng 6  │
│ │ [ảnh]    ││ [ảnh]    │  │   │  lon 3.000k – tiết kiệm   │
│ │Meiji 0   ││Merries M │  │   │  120k)                    │
│ │520.000đ  ││520.000đ  │  │   │ SL: [-] 1 [+]             │
│ │🏷Date xa ││🎁Tặng quà│  │   │ Mô tả / thành phần …       │
│ │ [+ Giỏ]  ││ [+ Giỏ]  │  │   │                           │
│ └──────────┘└──────────┘  │   │ [Hỏi shop: Zalo][Messenger]│
│ [Bộ lọc ⚙: hãng, size, giá]│   │ [   THÊM VÀO GIỎ   ]       │
│                  (Zalo)◉  │   │                  (Zalo)◉  │
│                (Messenger)◉│   │                (Messenger)◉│
└───────────────────────────┘   └───────────────────────────┘
```
### Checkout 1 bước (1 trang, không tài khoản)
```
┌───────────────────────────┐
│ Giỏ hàng (2)              │
│ Meiji 0 – Lon x2  1.040k  │
│ ───────────────────────── │
│ Họ tên  [               ] │
│ SĐT     [               ] │
│ (●) Giao tận nơi  ( ) Lấy tại shop │
│ Địa chỉ [               ] │
│ Thanh toán: (●) COD ( ) Chuyển khoản VietQR │
│ Ghi chú [               ] │
│ [Turnstile ẩn]            │
│ Tổng: 1.040.000đ · Miễn phí giao hàng │
│ [      ĐẶT HÀNG      ]    │
└───────────────────────────┘
```
- Lưu tên/SĐT/địa chỉ vào localStorage cho lần sau.
- Validate SĐT VN trước khi gửi; lỗi 409 OUT_OF_STOCK → đánh dấu dòng hết hàng, cho sửa.

### Trang đặt hàng thành công
Mã đơn to + nút copy; nếu CK: VietQR + STK + nội dung = mã đơn + "Đã chuyển? Shop sẽ xác nhận"; nút **"Gửi mã đơn qua Zalo"** (`zalo.me/<OA>`) & **"Gửi qua Messenger"** (`m.me/<page>?ref=order_<code>`); link tra cứu đơn.

## 4. Hiệu năng frontend
- Storefront: ảnh R2 WebP 400px trong lưới, `loading=lazy`, `srcset`; bundle < 150KB gz; prefetch trang chi tiết khi hover/viewport.
- POS: danh sách SP cache TanStack Query; lookup barcode < 50ms server + render ngay.

## In ấn từ điện thoại (v0.4, mục N)
- Nút **In** (máy in mặc định) + menu "⋯": chọn máy in khác, In khổ 58/80, **Chia sẻ ảnh/PDF**, Gửi Zalo/Messenger. Hiện sau thanh toán, ở chi tiết đơn và trong Admin.
- Trạng thái job dưới dạng toast: Đang in… → ✓ Đã in / ✕ Lỗi + [In lại] [Chia sẻ thay thế].
- Cài đặt → Máy in: danh sách (tên, loại, khổ, trạng thái agent 🟢/🔴), [Thêm máy in], [In thử], đặt mặc định, bật "Tự in khi…".
- iOS ẩn tùy chọn Bluetooth trực tiếp, hiện gợi ý dùng máy in mạng.

## v0.5 — màn hình mới (điện thoại, 390px)
**Màn chính (O-05)**
```
┌──────────────────────────┐
│ Chào Lan · Ca 08:00      │
│ ┌────────┐ ┌────────┐    │
│ │ BÁN    │ │ NHẬP   │    │
│ │ HÀNG   │ │ HÀNG   │    │
│ └────────┘ └────────┘    │
│ ┌────────┐ ┌────────┐    │
│ │ KIỂM   │ │ ĐƠN WEB│ ③  │
│ │ KHO    │ │        │    │
│ └────────┘ └────────┘    │
│ (OWNER) Báo cáo · Sổ quỹ │
│ ⚙ Màn hình mở app: [Màn chính ▾] │
└──────────────────────────┘
```
**Đăng nhập PIN (O-09):** lưới tên nhân viên → bàn phím số 4–6 chữ số, nút "Dùng mật khẩu".
**Chốt ca (O-01):** tiền đầu ca, tiền mặt thu, hoàn, chi → "Hệ thống tính: 3.250.000", ô "Tiền đếm được", chênh lệch đỏ/xanh, ô lý do khi lệch, [Chốt ca] [In/Gửi Zalo].
**Duyệt bán dưới vốn / giảm giá (O-04):** hộp thoại "Đơn giá thấp hơn giá vốn 12.000đ" → [Nhập PIN chủ shop] [Sửa giá].
**Quét mã lạ (O-06):** "Chưa có mã 893…" → ô tên, đơn vị, giá bán, giá vốn (tuỳ chọn), [📷 Chụp ảnh], [Lưu & bán].
**Nhập hàng từ ảnh (O-08):** [📷 Chụp phiếu] → danh sách dòng: 🟢 khớp · 🟡 chọn SP / [Tạo SP nhanh] · 🔴 thiếu HSD; nút [Xác nhận phiếu nhập] chỉ sáng khi hết dòng đỏ.
**Sổ quỹ (O-13):** tab Hôm nay/Tháng; thẻ "Chờ xác nhận: Tiền điện ~800.000"; [+ Chi] [+ Thu]; báo cáo lãi thực: lãi gộp − chi phí = lãi thực.
**Đặt hàng NCC (O-15):** từ "Sắp hết" chọn nhiều → theo NCC, SL gợi ý sửa được → [Gửi Zalo]; khi hàng về: [Nhận hàng] → phiếu nhập nháp điền sẵn.
**Nhóm size (O-14):** trang SP có chọn size dạng nút (NB/S/M/L), mỗi nút hiện còn/hết hàng và giá.

