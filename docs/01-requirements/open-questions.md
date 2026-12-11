# Câu hỏi mở — cần chủ dự án chốt trước khi code (hạn: hết ngày 1 của W1)

| # | Câu hỏi | Đề xuất mặc định của plan | Chặn task |
|---|---|---|---|
| Q1 | KiotViet hiện có bật quản lý **Lô/Hạn sử dụng** không? Có xuất được file tồn theo lô? | Nếu không: import tồn tổng vào 1 lô `KV-OPENING` với HSD tạm, kiểm kê thực tế gán HSD trong W3. | M-03 |
| Q2 | Số máy POS và hệ điều hành máy tính quầy? Model máy in K80? | 2 POS, Chrome trên Windows, in qua driver. | T-B06 |
| Q3 | Fanpage & Zalo OA đã xác thực chưa? Có muốn trả phí ZNS (~200–300đ/tin)? | Bật Messenger + Zalo OA chat cho chủ shop ngay; ZNS cho khách bật sau khi template được duyệt. | I-03 |
| Q4 | Tài khoản ngân hàng nhận CK + có dùng SePay/Casso? | SePay (webhook), fallback xác nhận tay. | I-04 |
| Q5 | Có cần quản lý ca/đối soát tiền mặt cuối ngày ở v1? | Có (Should, W2). | B-09 |
| Q6 | Domain đã có chưa? (vd `symaishop.vn`) | `shop.` storefront, `pos.` POS/Admin, `api.` backend. | D-01 |
| Q7 | Chính sách giá thùng/lốc: giá cố định hay % chiết khấu theo đơn vị gốc? | Giá cố định theo từng đơn vị. | A-03 |
| Q8 | Đơn online có trừ kho ngay khi đặt hay giữ chỗ? | Giữ chỗ 24h, trừ FEFO khi xác nhận đóng gói (BR-03, D-02). | O-02 |
| Q9 | Số lượng SKU, khách hàng, khách đang nợ ước tính? | ~2.000 SKU, ~5.000 khách. | M-* |
| Q10 | Ngày cắt chuyển (cut-over) mong muốn: dừng KiotViet vào cuối ngày nào? | Tối thứ 7 cuối W3, kiểm kê đêm, chạy hệ mới sáng CN. | Go-live |
| Q11 | Kênh báo đơn cho chủ shop sau thay đổi chính sách Zalo OA (API cần gói ~2,5tr/năm) và Messenger (cửa sổ 24h, tag POST_PURCHASE_UPDATE bị tắt 27/04/2026)? Xem `docs/06-integrations/integrations.md` mục 0. | ✅ ĐÃ CHỐT 06/12: Zalo Bot + Web Push + chuông POS (0đ); Messenger best-effort. | — |
| Q12 | Máy in hiện có (hãng/model)? Điện thoại chủ shop và nhân viên dùng Android hay iPhone? Có PC nào bật suốt ngày để chạy Print Agent? | ✅ 06/12: hỗ trợ CẢ máy in mạng và Bluetooth (BLE + Classic qua RawBT). Còn mở: model cụ thể, Android/iPhone, PC chạy agent. | N-* |
| Q13 | Chọn lịch go-live (27/12 chỉ lõi, hay 10/01/2027 đủ phạm vi v0.5)? Xem plan mục "Tác động v0.5". | ✅ 06/12: dời go-live sang 10/01/2027, đủ phạm vi v0.5. | Plan |
| Q14 | Chấp nhận gửi ảnh phiếu NCC ra dịch vụ AI bên ngoài để đọc (A16)? Hạn mức ảnh/ngày? | ✅ 06/12–07/12: đồng ý gửi ảnh phiếu NCC ra dịch vụ AI, ~30 ảnh/ngày (chỉnh trong Cài đặt); dùng model giá rẻ hoặc miễn phí, provider đổi được (A16). | O-08 |
| Q15 | Danh sách chi phí định kỳ hiện tại (thuê, điện, nước, internet, lương) và số tiền gần đúng; chi nào cần "chờ xác nhận số tiền" (điện/nước)? | Điện/nước chờ xác nhận, còn lại tự ghi. | O-13 |
| Q16 | Hạn mức giảm giá mặc định của nhân viên (%)? Số ngày cho phép đổi trả (30)? | ✅ 06/12: theo giả định NV 5%, đổi trả 30 ngày; cả hai chỉnh được trong Cài đặt. | O-03, O-04 |
| Q17 | ✅ 11/12: hộ kinh doanh, MST cung cấp sau (cấu hình trong Cài đặt), shop chủ động chọn xuất (OFF/ALL/ON_REQUEST). Gốc: HĐĐT: shop là hộ kinh doanh hay doanh nghiệp? MST, doanh thu năm? Thuế cơ sở yêu cầu xuất hóa đơn cho MỌI lần bán lẻ hay chỉ khi khách yêu cầu? Xem einvoice.md mục 2, 11. | Hộ kinh doanh, hóa đơn từ máy tính tiền, mode `ALL`. | E-01, B-31 |
| Q18 | ✅ 11/12: ~50 đơn/ngày. Gốc: số đơn bán/ngày trung bình (POS + web)? Quyết định gói hóa đơn (einvoice.md mục 4). | ~60 đơn/ngày → gói 20K + 3K (≈3,7tr/năm). | E-01 |
| Q19 | ✅ 11/12: dùng SePay eInvoice. Gốc: chọn nhà cung cấp HĐĐT và chấp nhận chi phí (gói hóa đơn + HSM nếu cần)? | SePay eInvoice, bắt đầu gói 3K–5K; dự phòng Viettel/MISA/Tingee. | E-01, B-34 |
| Q20 | Trả hàng đã có hóa đơn: kế toán/thuế muốn hóa đơn thay thế hay điều chỉnh giảm (BR-29)? | Thay thế (hóa đơn máy tính tiền). | B-33 |
