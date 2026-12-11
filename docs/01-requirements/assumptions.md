# Giả định (v0.1)

| ID | Giả định | Ảnh hưởng nếu sai |
|---|---|---|
| A1 | 1 cửa hàng, 1 kho. Schema vẫn có `warehouse_id` để mở rộng. | Thêm logic chuyển kho (+3 ngày). |
| A2 | 1–3 máy POS đồng thời, < 500 đơn/ngày, < 5.000 SKU, < 20.000 khách. 1 vCPU/2GB đủ dư (ước tính < 5 TPS đỉnh). | Nếu lớn hơn 10x vẫn ổn; chỉ cần tune pool. |
| A3 | Máy quét mã vạch USB/HID (giả lập bàn phím, kết thúc bằng Enter). | Nếu dùng camera điện thoại → thêm lib ZXing. |
| A4 | Máy quầy desktop in được qua trình duyệt (Chrome kiosk-printing). Từ điện thoại in qua hàng đợi + Print Agent (xem A13). | Nếu không có PC nào bật thường xuyên trong cửa hàng → dùng mini-PC/Raspberry Pi (~1,5tr) hoặc máy in có CloudPRNT. |
| A5 | Shop có Fanpage + Zalo OA đã xác thực (ZNS yêu cầu OA xác thực + template duyệt). | Không có ZNS → chỉ dùng nút Zalo/OA chat. |
| A6 | Đối soát CK tự động qua dịch vụ webhook (SePay/Casso, có gói miễn phí/rẻ). Nếu không → thu ngân xác nhận tay. | Thanh toán CK xác nhận chậm hơn. |
| A7 | KiotViet xuất được Excel: Hàng hóa (kèm ĐVT, mã vạch), Tồn kho theo lô/HSD (nếu shop bật lô-date), Khách hàng (kèm nợ), Nhà cung cấp. | Thiếu lô/HSD → nhập HSD tay khi kiểm kê đầu kỳ. |
| A8 | ~~Không cần HĐĐT ở v1~~ **Thay thế 11/12/2026:** HĐĐT nằm trong phạm vi go-live. Giả định shop là HỘ KINH DOANH bán lẻ → hóa đơn từ máy tính tiền (NĐ 254/2026, TT 91/2026), qua nhà cung cấp có API (đề xuất SePay eInvoice). Xem docs/06-integrations/einvoice.md. | Nếu là doanh nghiệp: hóa đơn có mã + chữ ký số HSM + thuế suất (cấu hình `einvoice_model`). |
| A9 | Giá bán đồng nhất POS và web (có thể ghi đè `web_price`). | — |
| A10 | Giao hàng do shop tự giao/gọi ship ngoài; KHÔNG thu phí ship của khách (chủ shop chốt 07/12/2026), phí trả shipper ghi vào sổ quỹ. | Muốn thu phí → thêm cấu hình phí theo khu vực (+1 ngày) hoặc tích hợp GHN/GHTK. |
| A11 | Storefront không có tài khoản/OTP; đổi điểm trên web chỉ cho khi khách xác minh bằng 4 số cuối SĐT + mã một đơn cũ. Nếu cần chặt hơn → OTP Zalo ZNS (có phí). | Rủi ro bị đổi điểm hộ thấp vì điểm nhỏ. |
| A12 | Camera quét mã: Chrome Android dùng `BarcodeDetector`; Safari iOS dùng ZXing-js (WASM). Cần HTTPS. | Nếu máy nhân viên quá cũ → dùng máy quét Bluetooth. |
| A13 | Cửa hàng có máy in nhiệt 80mm có cổng LAN/Wi-Fi (RAW :9100, ESC/POS, thường ~1,2–2tr) và một máy luôn bật trong cùng mạng để chạy Print Agent (PC quầy là đủ). | Không có → chỉ in Bluetooth Android (BLE) hoặc chia sẻ PDF; iOS không in trực tiếp được. |
| A14 | Hỗ trợ cả 2 loại Bluetooth trên Android: BLE qua Web Bluetooth, Classic (SPP) qua app RawBT cài trên điện thoại. Phần lớn máy mini 58mm giá rẻ là Classic. iOS chỉ in qua máy in mạng hoặc chia sẻ PDF/ảnh. | Nếu RawBT không nhận được payload đủ lớn từ PWA → chia sẻ file sang RawBT (thêm 1 bước bấm). |
| A15 | STAFF được tạo phiếu nhập và nhập giá nhập lúc lập phiếu, nhưng không xem lại giá vốn/lãi ở bất kỳ màn nào; mọi xác nhận nhập kho có giá lệch > 10% được báo cho OWNER. | Nếu muốn OWNER duyệt mọi phiếu nhập → thêm bước duyệt (+0,5 ngày). |
| A16 | OCR phiếu NCC: chủ shop ĐỒNG Ý gửi ảnh ra dịch vụ AI ngoài, muốn model GIÁ RẺ hoặc MIỄN PHÍ (07/12/2026). Thiết kế provider trừu tượng (`ocr_provider` = gemini | anthropic | openai_compat, `ocr_model`, `ocr_api_key`). Mặc định đề xuất cho PoC: Gemini 2.5 Flash-Lite bậc miễn phí (0đ; nhưng Google dùng dữ liệu bậc miễn phí để cải thiện sản phẩm và có giới hạn tốc độ) → nếu phiếu NCC có giá nhập nhạy cảm thì chuyển bậc trả phí cùng model (khoảng $0,10/triệu token vào, $0,40 ra) hoặc Claude Haiku 5.5 ($0,10 vào, $0,50 ra khi prompt dưới 100K token); giá theo trang chính thức ngày 07/12/2026, cần kiểm lại khi triển khai. Ước tính ~30 ảnh/ngày × 30 ngày ≈ 900 ảnh/tháng, ~1,5K token vào + ~1,5K token ra mỗi ảnh ⇒ khoảng 0,7–0,9 USD/tháng (~20.000đ) ở bậc trả phí, 0đ ở bậc miễn phí; con số ước lượng chưa đo. Luôn là bản nháp. | ĐÃ ĐƯỢC CHẤP NHẬN 06/12; hạn mức ảnh/ngày chỉnh trong Cài đặt (`settings.ocr_daily_limit`). |
| A17 | KiotViet xuất được "mã hàng cha"/thuộc tính (size) cho hàng nhiều biến thể; nếu không, gom theo tên + size_label bằng quy tắc và duyệt tay. | Gom tay ~+0,5 ngày. |
| A18 | Có thể nhập chi phí cố định hằng tháng và danh mục chi hiện tại của shop trong W2 (số tiền thuê, lương, điện nước trung bình). | Sổ quỹ vẫn chạy, chỉ thiếu số liệu mẫu. |
