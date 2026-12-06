# Giả định (v0.1)

| ID | Giả định | Ảnh hưởng nếu sai |
|---|---|---|
| A1 | 1 cửa hàng, 1 kho. Schema vẫn có `warehouse_id` để mở rộng. | Thêm logic chuyển kho (+3 ngày). |
| A2 | 1–3 máy POS đồng thời, < 500 đơn/ngày, < 5.000 SKU, < 20.000 khách. 1 vCPU/2GB đủ dư (ước tính < 5 TPS đỉnh). | Nếu lớn hơn 10x vẫn ổn; chỉ cần tune pool. |
| A3 | Máy quét mã vạch USB/HID (giả lập bàn phím, kết thúc bằng Enter). | Nếu dùng camera điện thoại → thêm lib ZXing. |
| A4 | Máy in nhiệt K80 cài driver trên Windows/macOS, in qua trình duyệt (Chrome kiosk-printing). | Nếu cần in ESC/POS trực tiếp → thêm print agent local. |
| A5 | Shop có Fanpage + Zalo OA đã xác thực (ZNS yêu cầu OA xác thực + template duyệt). | Không có ZNS → chỉ dùng nút Zalo/OA chat. |
| A6 | Đối soát CK tự động qua dịch vụ webhook (SePay/Casso, có gói miễn phí/rẻ). Nếu không → thu ngân xác nhận tay. | Thanh toán CK xác nhận chậm hơn. |
| A7 | KiotViet xuất được Excel: Hàng hóa (kèm ĐVT, mã vạch), Tồn kho theo lô/HSD (nếu shop bật lô-date), Khách hàng (kèm nợ), Nhà cung cấp. | Thiếu lô/HSD → nhập HSD tay khi kiểm kê đầu kỳ. |
| A8 | Không cần hóa đơn điện tử / kết nối thuế ở v1. | Thêm tích hợp nhà cung cấp HĐĐT. |
| A9 | Giá bán đồng nhất POS và web (có thể ghi đè `web_price`). | — |
| A10 | Giao hàng do shop tự giao/gọi ship ngoài, phí ship nhập tay. | Thêm tích hợp GHN/GHTK. |
