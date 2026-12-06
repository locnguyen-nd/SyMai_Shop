# STATUS backend (cập nhật 2026-12-06, cuối ngày 1)

Môi trường: Go chạy trong Docker (`./scripts/dev.sh`, xem README-RUN.md), Postgres dev cổng 54329. Mọi agent dùng Sonnet 5.5. Giới hạn: tối đa 2 agent song song, test theo package, test toàn repo một lần cuối lô, review gộp, bỏ qua minor.

## Đã xong (code + test + review APPROVED = DONE)
B-01 nền tảng/auth/idempotency · B-02 catalog · B-04 kho (phiếu nhập lô/HSD, cảnh báo, điều chỉnh) · B-05 POS checkout FEFO (20 goroutine đạt) · B-06 khách + công nợ · B-08 VietQR + webhook SePay.

## Đang dở
| Phiếu | Trạng thái | Việc kế |
|---|---|---|
| B-03 lookup không dấu | IN_REVIEW | review gộp đang chạy; AC5 p95 346ms trên máy dev, đo lại trên VPS |
| B-18 OWNER/STAFF + PIN | IN_REVIEW | review gộp đang chạy |
| B-19 chốt ca | IN_REVIEW | review gộp đang chạy |
| B-20 chặn dưới giá vốn | IN_TEST | cần agent test (chỉ có test của agent code), rồi review |
| B-24 lịch sử khách + xếp hạng bán chạy | IN_CODE (đang viết) | xong thì test + review |

Tất cả đã commit vào git cục bộ (nhánh main) trừ phần B-24 đang viết dở.

## Rủi ro
- p95 `/pos/lookup` (mục tiêu 50ms) và `/pos/orders` (150ms) chưa đo được trên máy sạch; cần đo trên VPS với BENCH_STRICT=1. Nếu lookup vẫn chậm: lọc trigram `search_text % q` trước khi quét regex.
- Coverage `inventory` 71,9% < 80% (DoD test): bổ sung test nhánh lỗi.
- Test chậm khi nhiều agent chạy chung Postgres; đã đổi testutil sang tạo DB từ database mẫu đã migrate (hiệu quả đã thấy: test nhanh hơn rõ).
- Webhook SePay: tên header HMAC là giả định, xác nhận trước khi bật production. Cần ngưỡng regex mã đơn thêm ranh giới sau 10 số.
- Spec chưa đồng bộ với code (chuyển agent plan): brands/categories, `/inventory/adjustments/{id}/complete`, `/bank-transactions*`, `/settings`, `PATCH /customers/{id}`, mã lỗi INTERNAL_ERROR/METHOD_NOT_ALLOWED/SERVICE_UNAVAILABLE/LOCKED, AMOUNT_EXCEEDS_DEBT là 409, `/cash-entries` vs `/cash/entries`.
- Còn trống cho B-07 (trả hàng): thứ tự khóa phải là product_stock → customers → batches. Token duyệt chưa gắn với đơn cụ thể.
- File tạm `D:\tmp_b19.txt` ở gốc ổ D (agent tạo, không xóa được bằng công cụ): bạn xóa tay.

## Kế hoạch ngày mai 07/12 (theo thứ tự ưu tiên, tối đa 2 agent code song song)
1. Đóng lô hiện tại: ghi kết quả review B-03/B-18/B-19; agent test + review cho B-20 và B-24 (một lô).
2. B-07 trả hàng/hủy đơn hoàn đúng lô (cần: B-05 xong, thứ tự khóa như trên, return_window_days từ settings).
3. B-17 in hóa đơn ESC/POS + print_jobs + API `/print/*`, `/agent/print/*` (spec v0.4; enum printer_kind 4 giá trị).
4. B-09/B-10 Store API + state machine đơn web, rồi I-02 outbox dispatcher (Zalo Bot/Web Push/SSE). Đây là đường găng cho đơn online.
5. B-14 loyalty, B-15 kiểm kho mobile API, B-16 công nợ NCC, B-11 báo cáo lãi theo lô.
6. Cuối ngày: test toàn repo một lần, bù test coverage inventory, cập nhật file này.
Tích hợp với giao diện: frontend sẽ nối POS vào API thật; bàn giao danh sách endpoint tại README-RUN.md và các phiếu `handoff/TASK-B-*.md` (mục Code notes liệt kê endpoint).
