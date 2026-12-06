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
