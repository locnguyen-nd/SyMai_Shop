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

## Cập nhật 07/12 (sau reset hạn mức)
- B-03/B-18/B-19 bị CHANGES_REQUESTED (major đã sửa trong lượt B-24). Đã commit B-24 + sửa. Đang chạy agent test lô B-03, B-18, B-19, B-20, B-24 (kèm bổ sung coverage inventory ≥ 80%, test race thu nợ vs đóng ca), rồi review lô cuối.
- OpenAPI 0.5.1 (120 path) thêm việc backend, xếp sau B-17 theo thứ tự: GET/PATCH /settings + GET /settings/public (+ mã LOCKED 423 cho /auth/pin); /users (GET/POST, GET/PATCH /{id}, PUT password, POST pin/unlock; không hạ/khóa OWNER cuối cùng); /migrate/kiotviet/* (uploads, runs validate|dry_run|import, errors.csv, bảng migration_runs); GET /reports/stock-value; marketing PUT/DELETE /admin/banners|promotions|vouchers|posts/{id}, POST posts/{id}/publish, /admin/flash-sales (DELETE mềm khi đã có dùng).
- Việc giao diện đang chờ backend: /settings và /users (màn Cài đặt, PIN) nên làm ngay sau lô test này.

- 2026-12-07 (plan): spec v0.6 — schema.sql thêm product_labels/product_label_links (migration 0180_product_labels.sql), openapi 0.6.0 (126 path, validate OK) thêm tag labels: /admin/labels*, /admin/products/{id}/labels, /admin/label-icons; Product.labels[] + Product.flash; Product.tags deprecated; mã lỗi LABEL_CODE_EXISTS/LABEL_IN_USE/LABEL_SYSTEM/ICON_UNKNOWN/LIMIT_REACHED.

## Chặn (07/12 sáng): Docker Desktop không khởi động
Daemon không lên (thiếu pipe dockerDesktopLinuxEngine, WSL docker-desktop Stopped). Không chạy được Go/Postgres nên đình chỉ test. Cần người dùng mở Docker Desktop thủ công (hoặc `wsl --shutdown` rồi mở lại).
Test đã viết nhưng CHƯA biên dịch/chạy: customer/shift_race_test.go, catalog/b03_extra_test.go, order/b20_invariant_test.go, customer/b24_test.go (TestB24NoCostLeak). Lệnh chạy: -run 'TestB20_RejectionLeavesNoTrace|TestPayDebtWaitsForShiftCloseLock|TestShiftCloseWaitsForInflightPayment|TestB03LongQueryFast|TestB24NoCostLeak' rồi test toàn repo một lần + coverage inventory ≥ 80%.

## Việc thêm từ luồng giao diện (xếp ngay sau lô test)
1. Kiểm /pos/lookup trả rỗng: lookup.go:114 trong file hiện tại không có byte 0x01 (đã kiểm), nghi FE đang chạy backend build cũ ở :8081; build lại và xác nhận "mej"/"sữa" trên DB thật.
2. Thiếu GET /orders và GET /reports/sales (404): làm trước, FE đang chờ.
3. VietQR trước khi có đơn: đề xuất sinh order code trước (cấp mã từ daily_counters khi mở giỏ/POST /pos/vietqr tạo `payment_ref` draft, đơn tạo sau nhận cùng mã qua trường `order_code`), webhook khớp theo mã. Cần quyết định ghi vào STATUS khi làm.
4. PRICE_CHANGED/INSUFFICIENT_STOCK: trả meta mảng mọi dòng lỗi.
5. Code chết order/service.go:510-513 (nhánh OWNER trong 403 BELOW_COST): bỏ.
6. TASK-S-01 (product labels) sau spec v0.6.

- 2026-12-07 (plan) QUYẾT ĐỊNH spec openapi 0.6.1 (schema.sql mục 17):
  1. VietQR ref: `POST /pos/vietqr` bỏ trống `ref` → server cấp mã đơn BR-08 (bảng `order_refs`, hết hạn 30', trả `ref`+`expires_at`); đổi số tiền = gọi lại cùng ref; `POST /pos/orders` gửi `order_ref` → orders.code; ref sai/đã dùng/hết hạn/không phải của mình → 409 CONFLICT; CK về trước khi có đơn được tự khớp lúc checkout.
  2. `PUT/GET /settings/{key}` nhận `{value: <JSON bất kỳ>}` (chuỗi, số, boolean, object) kiểm kiểu theo khóa; khóa ngân hàng dạng dotted: `bank.bin`, `bank.account_no`, `bank.account_name`; khóa lạ → 404, sai kiểu → 422.
  3. `/auth/verify-pin` action thêm `BELOW_COST`, `RETURN_OVER_WINDOW` (kèm `reason` bắt buộc cho hai action này); trả `expires_at`, `approver`; token gắn đúng action; checkout nhận `approval_tokens[]` (mảng, `approval_token` đơn deprecated). Bảng `approval_tokens` cần migration mới thêm: action BELOW_COST/RETURN_OVER_WINDOW, cột `requested_by`, `reason` (0130 hiện chưa có).
  4. PRICE_CHANGED / INSUFFICIENT_STOCK / OUT_OF_STOCK / APPROVAL_REQUIRED(BELOW_COST): `meta.lines[]` = ProblemLine của MỌI dòng lỗi {line_index, unit_id, reason, requested_qty, available_qty, client_price, server_price, below_cost}; không bao giờ trả giá vốn; `meta.shortages` bỏ (deprecated 1 phiên bản).
