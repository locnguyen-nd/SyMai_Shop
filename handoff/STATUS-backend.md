# STATUS backend (cập nhật 2026-12-07, kết thúc lô 1)

Thread mới cần đọc: file này, `AGENTS.md`, `README-RUN.md`, phiếu `handoff/TASK-B-*.md` (mục Code notes/Review), `docs/08-plan/plan-3-weeks.md`, `docs/04-api/openapi.yaml` (0.5.1).

## Quy tắc làm việc (người dùng yêu cầu)
- Mọi agent dùng Sonnet 5.5 (`model: sonnet`), tối đa 2 agent code song song.
- Agent chỉ đọc phiếu + đúng phần spec liên quan; test mỗi task chỉ chạy package đó; test toàn repo + coverage một lần cuối lô; review gộp theo lô, bỏ qua minor; không báo tiến độ trung gian.
- Sau mỗi lô: cập nhật file này, commit (chỉ file backend/handoff của mình; frontend do thread giao diện).
- Không làm việc không thể hoàn tác (deploy, migrate KiotViet thật, gửi ZNS thật) khi chưa có xác nhận.

## Môi trường chạy
- Máy Windows, không cài Go: Go 1.23 chạy trong Docker (`golang:1.23-alpine`). Postgres 16: `docker compose -f deploy/docker-compose.dev.yml up -d` (cổng 54329, user symai / symai_dev, db symaishop). Docker Desktop đôi khi tự tắt: mở lại `Docker Desktop.exe` rồi chờ `docker version` có Server.
- Script Git Bash: `./scripts/dev.sh {db|migrate|seed|serve|health|test|down|all}` (API cổng 8080). Từ PowerShell dùng lệnh docker trực tiếp (Git Bash làm hỏng `-w /src`, dùng `MSYS_NO_PATHCONV=1`).
- Test: `docker run --rm -v "D:/SyMaiShop/backend:/src" -v gomod:/go/pkg/mod -w /src -e TEST_DATABASE_URL="postgres://symai:symai_dev@host.docker.internal:54329/symaishop?sslmode=disable" golang:1.23-alpine go test -count=1 -timeout 60m -cover ./...` (`testutil.NewDB` nhân bản từ DB mẫu đã migrate, tên `tmpl_<hash migration>`).
- Cổng 8080 trên máy đang bị chiếm; thread giao diện dùng backend ở :8081. Dependency pin để chạy Go 1.23 (chi 5.2.1, pgx 5.7.2, goose 3.24.1, jwt 5.2.2, x/crypto 0.35.0): không nâng bản đòi Go ≥ 1.24.
- Migration đã có: 0001 (v0.2), 0002 (v0.3), 0130 approval_tokens, 0140–0141 roles/PIN/devices/settings, 0150 shift, 0160 below-cost, 0170 product_stats. Số kế tiếp: 0180+.
- Tài khoản dev: user `owner` đã seed trên DB dev (mật khẩu không lưu; đặt lại bằng SQL bcrypt cost 12 hoặc xóa user rồi `SEED_OWNER_PASSWORD=... ./scripts/dev.sh seed`).

## DONE (code + test + review APPROVED), toàn repo `go test ./...` PASS ngày 07/12
B-01 nền tảng/auth/idempotency · B-02 catalog · B-03 /pos/lookup · B-04 kho · B-05 POS checkout FEFO · B-06 khách + công nợ · B-08 VietQR + webhook SePay · B-18 OWNER/STAFF + PIN + thiết bị · B-19 chốt ca · B-20 chặn dưới giá vốn · B-24 lịch sử khách + xếp hạng bán chạy.
Coverage: catalog 83.6, customer 86.2, inventory 85.1, order 89.5, payment/bank 84.2, shift 77.5, platform/auth 73.4, platform/server 97.9.

## Lỗi/rủi ro đã biết
- p95 chưa đo trên máy sạch: /pos/lookup (mục tiêu 50ms; dev 346ms trước khi tối ưu CTE), /pos/orders (150ms; dev 261–532ms lúc quá tải), /customers/lookup (50ms). Đo trên VPS 1 vCPU với `BENCH_STRICT=1` trước go-live.
- Webhook SePay: header HMAC `X-Signature` là giả định, xác nhận định dạng thật trước khi bật production; regex mã đơn `SM\d{10}` cần ranh giới sau 10 số; `transferAmount` dạng "100000.00" bị 422.
- Thiếu rate limit đăng nhập (429), `RealIP` tin X-Forwarded-For (chỉ an toàn sau Caddy/Cloudflare), idempotency middleware chưa gắn user (order dùng scope `pos.order:<user_id>`), token duyệt chưa gắn đơn cụ thể.
- B-07 (trả hàng) phải khóa theo thứ tự product_stock → customers → batches.
- Code chết order/service.go (~510): nhánh OWNER trong 403 BELOW_COST: bỏ.
- Spec openapi chưa đồng bộ code (chuyển agent plan): brands/categories, `/inventory/adjustments/{id}/complete`, `/bank-transactions*`, `/cash-entries` vs `/cash/entries`, `PATCH /customers/{id}`, mã lỗi INTERNAL_ERROR/METHOD_NOT_ALLOWED/SERVICE_UNAVAILABLE/LOCKED, AMOUNT_EXCEEDS_DEBT là 409, `/auth/refresh` schema, `next_before_id` ở debt, history rút gọn, CustomerQuick thiếu total_spent/order_count.
- File tạm `D:\tmp_b19.txt` ở gốc ổ D: xóa tay.

## Việc kế tiếp (theo thứ tự ưu tiên)
1. **Thread giao diện đang chờ:** `GET /orders`, `GET /reports/sales` (đang 404); `GET/PATCH /settings` + `/settings/public`, `/users` (GET/POST, GET/PATCH /{id}, PUT password, POST pin/unlock; không hạ/khóa OWNER cuối cùng), mã LOCKED 423 cho /auth/pin.
2. VietQR trước khi có đơn: mã tham chiếu cấp trước (đề xuất sinh order code từ daily_counters khi POS gọi /pos/vietqr, đơn tạo sau nhận cùng mã qua `order_code`); webhook khớp theo mã. Ghi quyết định vào file này.
3. PRICE_CHANGED/INSUFFICIENT_STOCK: meta trả mảng mọi dòng lỗi (hiện 1 dòng). Xác nhận /pos/lookup sau khi FE build lại backend (file hiện không có byte lỗi 0x01).
4. B-07 trả hàng/hủy đơn hoàn đúng lô (return_window_days từ settings).
5. B-17 in hóa đơn ESC/POS + print_jobs + `/print/*`, `/agent/print/*`, `/orders/{id}/receipt` (spec v0.4; enum printer_kind NETWORK_AGENT, BLUETOOTH_WEB, BLUETOOTH_RAWBT, BROWSER).
6. B-09/B-10 Store API + state machine đơn web; I-02 outbox dispatcher (Zalo Bot/Web Push/SSE): đường găng cho đơn online.
7. B-14 loyalty, B-15 kiểm kho mobile, B-16 công nợ NCC, B-11 báo cáo lãi theo lô; `/migrate/kiotviet/*` + migration_runs; GET /reports/stock-value; marketing PUT/DELETE `/admin/*`, flash-sales; TASK-S-01 sau spec v0.6.
8. Chưa có phiếu cho: B-07, B-09, B-10, B-14..B-17, I-02, /settings, /users, orders list. Viết phiếu `handoff/TASK-*.md` (theo mẫu TASK-B-0x) trước khi giao code.
