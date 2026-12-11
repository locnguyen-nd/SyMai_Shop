# Bộ nhận diện Sỹ Mai Shop

Nguồn: `logo-source.png` (ảnh gốc nền đen do chủ shop cung cấp). Các bản dưới đây được vector hóa từ ảnh gốc (potrace), màu đỏ thương hiệu `#d92b2d`.

| File | Dùng cho |
|---|---|
| `logo-red.svg` | Logo chính, nền sáng (in ấn, website, bảng hiệu) |
| `logo-white.svg` | Nền tối hoặc nền màu đậm |
| `logo-black.svg` | In đen trắng, dập nổi |
| `logo-red.png`, `logo-white.png`, `logo-black.png` | PNG nền trong suốt 1024px |
| `logo-red-on-white.png` | Ảnh đại diện Zalo/Facebook/Google Business (nền trắng) |
| `mark-512.png`, `favicon-512.png` | Biểu tượng rút gọn (mặt trăng + em bé) cho kích thước nhỏ |
| `logo-receipt-k80.png`, `logo-receipt-k58.png` | Logo 1-bit cho hóa đơn nhiệt (288px và 192px) |
| `og-default.png` | Ảnh chia sẻ 1200×630 |

Đã triển khai ở: `frontend/storefront/public` (favicon, apple-touch, icon 192/512/maskable, manifest, OG), `frontend/pos/public` (favicon, icon PWA, logo header, logo hóa đơn), `backend/internal/printing/assets` (logo ESC/POS).

Lưu ý: logo vector là bản dò từ ảnh 500px nên các nét chữ nhỏ ("cùng con yêu lớn khôn!") hơi mềm khi phóng rất lớn. Nếu có file thiết kế gốc (AI/PSD/PDF vector) từ người làm logo, nên thay vào `design/brand/` và chạy lại các bản xuất.
