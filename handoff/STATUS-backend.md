# STATUS backend (cập nhật 2026-12-07, kết thúc lô 2 phần ưu tiên)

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
- Migration đã có: 0001 (v0.2), 0002 (v0.3), 0130 approval_tokens, 0140–0141 roles/PIN/devices/settings, 0150 shift, 0160 below-cost, 0170 product_stats.  0180 order_refs, 0190 approval reason/requested_by + RETURN_OVER_WINDOW. Số kế tiếp: 0200+.
- Tài khoản dev: user `owner` đã seed trên DB dev (mật khẩu không lưu; đặt lại bằng SQL bcrypt cost 12 hoặc xóa user rồi `SEED_OWNER_PASSWORD=... ./scripts/dev.sh seed`).

## DONE (code + test + review APPROVED), toàn repo `go test ./...` PASS ngày 07/12
B-01 nền tảng/auth/idempotency · B-02 catalog · B-03 /pos/lookup · B-04 kho · B-05 POS checkout FEFO · B-06 khách + công nợ · B-08 VietQR + webhook SePay · B-18 OWNER/STAFF + PIN + thiết bị · B-19 chốt ca · B-20 chặn dưới giá vốn · B-24 lịch sử khách + xếp hạng bán chạy.
Coverage: catalog 83.6, customer 86.2, inventory 85.1, order 89.5, payment/bank 84.2, shift 77.5, platform/auth 73.4, platform/server 97.9.

## LÔ 2 (07/12) – đã xong, test PASS (order, auth, bank; toàn repo lô 1 PASS trước đó)
- `GET /orders` (lọc channel/status/from/to/q, cursor = id), `GET /orders/{id}` (kèm lô); `GET /reports/sales` (OWNER; day/channel/method/product, điền ngày trống); `GET/POST /suppliers`.
- `GET/PATCH /settings`, `GET/PUT /settings/{key}` (value JSON, secret che `***`, khóa lạ PATCH 400 / PUT 404, audit), `GET /settings/public`. Thêm khóa shop_hours, shop_zalo_url, shop_messenger_url (spec Settings chưa liệt kê: plan cần bổ sung).
- `/users` GET/POST, GET/PATCH `/{id}` (OWNER cuối cùng: 409 LAST_OWNER; khóa/đổi vai trò thu hồi phiên), PUT `/{id}/password`, POST `/{id}/pin/unlock`. GET /users trả MẢNG theo openapi (mock FE đang trả {items}). Thiết bị PIN không gắn theo user nên không thu hồi theo user.
- `/auth/verify-pin`: nhận `reason` (bắt buộc với BELOW_COST/RETURN_OVER_WINDOW), trả approval_token, action, expires_at, approver; lưu reason/requested_by, audit approval.issue.
- VietQR: `POST /pos/vietqr` bỏ trống ref → cấp mã từ daily_counters (bảng order_refs, TTL 30 phút); cùng ref + amount mới → QR mới; ref lạ/của người khác/hết hạn → 409; amount tối thiểu 1000. Checkout nhận `order_ref` (dùng làm orders.code, chỉ dùng 1 lần, 409 nếu sai; lỗi checkout thì ref chưa tiêu) và tự khớp CK đã về trước (cùng tiền) vào dòng BANK_TRANSFER. Webhook đến sau khi POS đã ghi dòng CK cùng tiền thì gắn vào dòng đó, không cộng đôi.
- PRICE_CHANGED / INSUFFICIENT_STOCK: `meta.lines[]` (line_index, unit_id, reason, requested_qty, available_qty theo đơn vị bán, client_price/server_price); giữ khóa cũ product_id/unit_id/price. APPROVAL_REQUIRED vẫn dùng meta.actions + meta.lines (spec ghi meta.action: plan thống nhất).
- CHƯA LÀM (đã có phiếu): B-07 trả hàng, B-09/10 Store+state machine, B-17 in, B-23, B-25, B-27..29, I-02 outbox, S-01 nhãn (chờ spec v0.6), M-02. Mỗi phiếu là việc lớn: giao sang lô 3.

## Lỗi/rủi ro đã biết
- p95 chưa đo trên máy sạch: /pos/lookup (mục tiêu 50ms; dev 346ms trước khi tối ưu CTE), /pos/orders (150ms; dev 261–532ms lúc quá tải), /customers/lookup (50ms). Đo trên VPS 1 vCPU với `BENCH_STRICT=1` trước go-live.
- Webhook SePay: header HMAC `X-Signature` là giả định, xác nhận định dạng thật trước khi bật production; regex mã đơn `SM\d{10}` cần ranh giới sau 10 số; `transferAmount` dạng "100000.00" bị 422.
- Thiếu rate limit đăng nhập (429), `RealIP` tin X-Forwarded-For (chỉ an toàn sau Caddy/Cloudflare), idempotency middleware chưa gắn user (order dùng scope `pos.order:<user_id>`), token duyệt chưa gắn đơn cụ thể.
- B-07 (trả hàng) phải khóa theo thứ tự product_stock → customers → batches.
- Code chết order/service.go (~510): nhánh OWNER trong 403 BELOW_COST: bỏ.
- Spec openapi chưa đồng bộ code (chuyển agent plan): brands/categories, `/inventory/adjustments/{id}/complete`, `/bank-transactions*`, `/cash-entries` vs `/cash/entries`, `PATCH /customers/{id}`, mã lỗi INTERNAL_ERROR/METHOD_NOT_ALLOWED/SERVICE_UNAVAILABLE/LOCKED, AMOUNT_EXCEEDS_DEBT là 409, `/auth/refresh` schema, `next_before_id` ở debt, history rút gọn, CustomerQuick thiếu total_spent/order_count.
- File tạm `D:\tmp_b19.txt` ở gốc ổ D: xóa tay.

## Việc kế tiếp (thứ tự ưu tiên, POS trước; cập nhật 2026-12-07 bởi plan, spec 0.6.2)
Mọi phiếu ở `handoff/TASK-*.md`; số migration kế tiếp đã gán sẵn để các luồng không đụng nhau.
1. **TASK-B-28** hợp đồng API 0.6.1/0.6.2 (0181: approval_tokens BELOW_COST/RETURN_OVER_WINDOW + order_refs, VietQR ref, PUT /settings/{key}, meta.lines, LOCKED) — chặn thread giao diện. 1,5d
2. **TASK-B-29** API giao diện đang chờ: GET /orders, /orders/lookup, /reports/sales, /settings, /settings/public, /users*. 2d
3. **TASK-B-07** trả hàng theo hóa đơn (0182_order_returns.sql). 1,5d
4. **TASK-B-17** in hóa đơn ESC/POS + print_jobs + Print Agent (0200_printing.sql). 2,5d
5. **TASK-B-09** Store API + đặt hàng web. 1,5d → **TASK-B-30** store availability + events + trường mới StoreProduct (0185_store_events.sql, storefront đang chờ) 1d → **TASK-B-10** state machine + hết hạn giữ chỗ 1d → **TASK-I-02** outbox + Zalo Bot/Web Push/SSE (0190_notifications.sql) 1,5d: đường găng đơn online.
6. **TASK-S-01** nhãn sản phẩm (0192_product_labels.sql), sau B-09 vì cùng chạm payload catalog; S-02/S-03 là phía giao diện.
7. **TASK-B-25** sổ quỹ (0210_cashbook.sql) · **TASK-B-27** đặt hàng NCC (0220_purchase_orders.sql). 1,5d + 1,5d
8. **TASK-M-02** importer KiotViet (0230_migration_runs.sql): bắt đầu muộn nhất 21/12 để kịp import thử lần 2; không import dữ liệu thật khi chưa có xác nhận. Sau đó **TASK-B-23** OCR phiếu NCC (0240, flag ocr_receipt, cần PoC TASK-P-02 trước khi bật).
9. Chưa có phiếu (viết khi tới lượt): B-14 loyalty, B-15 kiểm kho mobile, B-16 công nợ NCC, B-11 báo cáo lãi theo lô + stock-value, B-12 marketing API (+ PUT/DELETE admin, flash-sales), B-13 voucher/flash sale, B-21 tạo SP nhanh, B-22 gợi ý nhập, B-26 nhóm size, I-01 PoC Zalo Bot.
Lưu ý spec mới (0.6.2): thêm bảng `order_returns`/`order_return_items`/`orders.returned_amount` (mục 19), `push_subscriptions`/`messenger_threads` (mục 18), thông báo + webhook `/webhooks/zalo-bot`, `/push/*`, `/notifications/*`, `/admin/outbox*`.

- 2026-12-07 (plan) spec 0.6.3: (1) Không thu phí ship (BR-25): shipping_fee luôn 0, bỏ FREESHIP/free_shipping/shipping_fee trong transition, storefront hiện "Miễn phí giao hàng" (backend: B-09 AC7 migration 0183 CHECK shipping_fee=0). (2) Thông tin shop thật seed vào settings (shop_name/owner/address/phone/facebook_name; backend B-29 AC7 migration 0184); hóa đơn/footer đọc từ settings, không hard-code; thêm Settings.shop_owner_name/shop_facebook_name/shop_facebook_url. (3) OCR: đồng ý gửi ảnh ra AI ngoài, model rẻ/miễn phí, provider đổi được (ocr_provider gemini|anthropic|openai_compat, ocr_model, ocr_base_url); mặc định PoC gemini-2.5-flash-lite bậc miễn phí; phiếu handoff/TASK-B-23.md, tài liệu docs/06-integrations/ocr.md; flag ocr_receipt mặc định tắt.

- 2026-12-07 (plan) spec 0.6.4: Settings thêm shop_hours, shop_zalo_url, shop_messenger_url (string; rỗng = không hiển thị), có trong /settings/public; seed rỗng trong schema.sql, backend thêm vào migration seed 0184 (TASK-B-29 AC7, ON CONFLICT DO NOTHING). Chủ shop điền giá trị thật trong Cài đặt.

- 2026-12-07 (plan) spec 0.6.5: StoreProduct thêm labels[], flash, nearest_expiry_month, sku, gtin, updated_at (far_expiry_label deprecated); thêm GET /store/availability?slugs= (≤50, CDN 60s), POST /store/events (JSON hoặc text/plain, ≤20 sự kiện, không PII), GET /reports/store-funnel; schema.sql mục 20 store_events. Backend: handoff/TASK-B-30.md (xếp ngay sau B-09).

## LÔ 3 (07/12) – B-07 và B-17 code xong, toàn repo `go vet` + `go test ./...` PASS
- **B-07 trả hàng** (0182_order_returns.sql, order/return.go, inventory/restore.go, customer LockCustomer/ReduceDebtForReturn): AC1–AC8 có test, gồm 10 request đồng thời. Hook `AfterReturn` rỗng (chờ B-14). Giả định: OWNER tự duyệt trả quá hạn; giảm giá cấp đơn không phân bổ khi hoàn tiền (có thể hoàn nhiều hơn khách trả; plan cần quyết). Mã lỗi mới: RETURN_QTY_EXCEEDED, ORDER_NOT_RETURNABLE, NO_OPEN_SHIFT (409), 422 DEBT không có khách (openapi chưa có).
- **B-17 in** (0200_printing.sql, internal/printing, cmd/print-agent, deploy/print-agent/README.md): RECEIPT + PACKING_SLIP (SHELF_LABEL/DAILY_REPORT 422); BLUETOOTH/BROWSER không tạo job (client in bằng format=escpos). Thêm print_jobs.available_at, unique print_agents.token_hash, GET /print/agents (spec chưa có: plan bổ sung). AC8: `printing.AutoPrintPacking` có sẵn, chờ B-10 gọi khi đơn CONFIRMED. Chưa xem bằng mắt PNG tiếng Việt; máy in thật là T-05. Dependency mới: x/image 0.23.0, go-qrcode, x/sys 0.30.0.
- Coverage: catalog 83.6, customer 83.5, inventory 80.0, order 85.9, bank 83.9, auth 75.7, server 98.4, printing 83.2, shift 77.5. Chưa chạy golangci-lint (không có trong Docker). Review gộp chưa làm: phiếu B-07/B-17 để IN_TEST.
- CHƯA LÀM trong lô 3: B-09 → B-10 → I-02 (đơn online, outbox; migration 0183/0190 notifications), dừng ở ranh giới phiếu. Số migration tiếp: 0183 (B-09), 0184 (B-29 AC7 seed settings), 0190_notifications.

- 07/12 (plan) spec 0.6.7: BR-26 hoàn tiền trả hàng phân bổ giảm giá cấp đơn theo tỉ lệ giá trị dòng (floor, dòng cuối nhận dư), không hoàn vượt số đã trả; order_return_items.order_discount_share (cột mới, migration 0182 cần thêm); mã lỗi RETURN_QTY_EXCEEDED/ORDER_NOT_RETURNABLE/NO_OPEN_SHIFT; GET /print/agents; print_jobs.available_at; print_agents.token_hash UNIQUE. Xem AC8-9 TASK-B-07, AC cuối TASK-B-17. Chạy lại pnpm gen:api.

- 07/12 (plan) schema/openapi 0.6.6: thêm seed settings.shop_facebook_url (link Facebook shop) và nhắc trong TASK-B-29 AC7.

- 07/12 (plan) openapi 0.6.8: xác nhận StoreProduct.labels[] + flash (FlashInfo) và Product.labels[] đã có từ 0.6.0/0.6.3; mới: PATCH /admin/labels/{id} dùng ProductLabelPatch (partial, mọi trường tùy chọn); GET /products có filter label_id. Chạy lại pnpm gen:api.

## LÔ 4 (07/12) – B-09, B-30 (AC1–6), B-10, I-02 code xong, IN_TEST; toàn repo `go vet` + `go test ./...` PASS
- **B-09 Store API** (0183_no_shipping_fee.sql, internal/store): catalog/products/orders/lookup, reservation 24h, test 20 request đồng thời đúng 10 đơn. Outbox `order.created` ghi 3 dòng (zalo_bot, webpush, sse). Giả định: COD cũng trả `vietqr` khi đã cấu hình ngân hàng.
- **B-30** (0185_store_events.sql): `/store/availability`, `/store/events` (cờ `store_events` mặc định TẮT: owner bật), `/reports/store-funnel`, job xóa 90 ngày. AC7 (đo p95) chưa đo. `labels` trả `[]` cho tới khi S-01 tạo `product_labels` (schema.sql đặt tên 0180_product_labels trùng số 0180_order_refs: plan đổi số).
- **B-10** (order/transition.go, inventory/reservation.go, worker/reservations.go): transition + If-Match (`Order.updated_at` RFC3339Nano), cron 5 phút hủy reservation, hook AutoPrintPacking. Orders chưa lưu payment_method nên phần chưa thu khi COMPLETED coi là tiền mặt.
- **I-02** (0191_notifications.sql, internal/outbox, internal/notify): dispatcher, Zalo Bot, Web Push (webpush-go 1.4.0), SSE, `/admin/outbox`, `POST /events/ticket` (thêm, openapi chưa có). `outbox_events.channel` giữ TEXT, không CHECK. Chưa gửi tin thật; API base/secret Zalo Bot là giả định chờ PoC I-01; mã ghép cặp chưa giới hạn đoán sai.
- DB dev đã áp 0183/0185 sau 0190/0200: goose cho phép lệch thứ tự. Migration kế: 0192+ (0184 seed settings B-29 AC7 nếu chưa làm).
- Chưa chạy golangci-lint. Review gộp B-07/B-17/B-09/B-10/I-02 chưa làm (đều IN_TEST).
- Spec issue chuyển plan: openapi thiếu 409 CONFLICT/INSUFFICIENT_STOCK meta.lines của `/store/orders` và `/orders/{id}/transition`, thiếu `/events/ticket`; Settings thiếu `notify.zalo_bot_recipients`, `notify.vapid`.
- **Việc FE yêu cầu, chưa làm**: `GET /orders/lookup` bị trùng route `/orders/{id}` (đăng ký route tĩnh trước param); `Order` trả thêm `returned_qty` theo dòng.

## LÔ 5 (07/12) – B-25, B-27 code + test xong; toàn repo `go vet`, `golangci-lint` v1.62, `go test ./...` PASS (chưa commit)
- Verify: `lookup_test.go` sửa package `order_test`; sửa 4 lỗi lint (events.go, store_test.go, shift_test.go); `GET /orders/lookup` + `returned_qty` PASS. Chạy lint: `docker run --rm -v D:/SyMaiShop/backend:/src -v gomod:/go/pkg/mod -v golint:/root/.cache -w /src golangci/golangci-lint:v1.62-alpine golangci-lint run --timeout 15m ./...` (không có `--timeout` lớn + cache thì lần đầu bị timeout).
- p95 `GET /store/availability` 50 slug (DB riêng 120 SP, curl trên Windows, gồm spawn curl + mạng Docker): tuần tự p50 68ms / p95 170ms / p99 223ms; song song 4: p95 260ms. B-30 AC7 vẫn cần đo lại trên VPS bằng client keep-alive.
- **B-25 sổ quỹ** (0210_cashbook.sql, internal/cash): `/cash/categories`, `/cash/entries` (+Idempotency-Key, `/{id}/confirm`, `/{id}/cancel` thêm mới, đã vào openapi), `/cash/recurring` (POST/GET/PATCH), `/reports/cashbook`, `/reports/net-profit`; chỉ OWNER. Job `RunDaily` 06:00 VN + sinh bù khi khởi động, idempotent (UNIQUE recurring_id+entry_date). Test AC1–AC6 PASS (coverage 66.9%). Chưa làm: badge PENDING ở `/me/home`, nhắc Zalo trong báo cáo ngày (AC6 phần cuối); `/cash-entries` cũ của shift vẫn giữ cho POS.
- **B-27 đặt hàng NCC** (0220_purchase_orders.sql, internal/purchasing, hook `advancePurchaseOrder` trong inventory.CompleteReceipt, `on_order_base_qty` ở `/inventory/alerts`): from-low-stock, CRUD, send (text dán Zalo; `pdf_url` đang null: chưa có dịch vụ PDF), receive, cancel (thêm mới, đã vào openapi). Test AC1–AC6 PASS gồm nhận 2 lần PARTIAL → RECEIVED và phiếu nhập hủy không cộng nhận (coverage 77.2%). `goods_receipts.scan_id` để B-23 (0240).
- Spec 0.6.8 đã sửa theo code: `POST /events/ticket`, 409 meta.lines cho `/store/orders` và transition, `returned_qty`, đổi `0180_product_labels` → `0192_product_labels` (schema.sql, TASK-S-01, STATUS).
- CHƯA LÀM: TASK-S-01 nhãn (0192), B-23 OCR, phiếu B-14/15/16/11/12/13/21/22/26 chưa có; M-02 KiotViet theo yêu cầu chủ dự án không làm. Chưa bổ sung openapi theo mục "Lô 4" của STATUS-frontend (schema response categories/recurring, sửa/xóa danh mục, voucher.free_shipping).

### Cập nhật cuối lô 5 (08/12, đã commit local, chưa push lúc ghi)
- **B-12** nội dung storefront: `/store/home`, `/store/promotions[/{slug}]`, `/store/posts[/{slug}]`, `/store/pages/{slug}` (markdown an toàn, CacheShort). Test PASS.
- **S-01 nhãn** (0192_product_labels.sql, internal/label): CRUD nhãn + icon + gán hàng loạt + `PUT /admin/products/{id}/labels`; nhãn AUTO "Date xa" tính lại mỗi 15 phút (`RunAuto`). Test AC1–AC8 PASS (coverage 72%). Chưa làm: lọc `label_id` ở catalog storefront; tính lại AUTO ngay khi nhập/bán hết lô (hiện chỉ job 15 phút). Test store cũ `TestLabelsWhenTableExists` đã chuyển sang bảng thật.
- **B-23 OCR phiếu NCC** (0240_receipt_scans.sql, internal/receiptscan + provider/{gemini,anthropic,openai_compat}): `POST /inventory/receipt-scans` (202, Idempotency-Key, hạn mức ngày 429), `GET .../{id}`, `PATCH .../lines/{line_no}`; worker `Run` trong main (retry 3 lần, timeout 60s, JSON hỏng → 1 lần sửa lỗi rồi FAILED); khớp mã vạch rồi pg_trgm + `v_last_receipt_item` (view này chưa có ở migration cũ, 0240 tạo mới); cờ `ocr_receipt` mặc định tắt (404); luôn phiếu nhập DRAFT; `ocr_calls` ghi token/thời gian; cảnh báo Zalo (`ocr.quota`) khi qua 80% hạn mức. Cần: bật cờ + `ocr_api_key` trong Cài đặt; PoC 10 phiếu thật (TASK-P-02) chưa chạy; chưa gọi API thật (test dùng provider giả + httptest).
- **Sổ quỹ**: thêm `PATCH/DELETE /cash/categories/{id}` (xóa chỉ khi chưa dùng, 409 `CATEGORY_IN_USE`).
- **Openapi 0.6.9**: schema response cho categories/recurring/cashbook/net-profit/PurchaseOrder, hủy PO, sửa/xóa danh mục, `voucher.free_shipping` deprecated, ReceiptScan đầy đủ.
- Toàn repo: `go vet`, `golangci-lint` v1.62, `go test ./...` PASS.

## Hàng đợi lô 6 (chưa làm)
Endpoint admin cho khuyến mãi / voucher / banner / bài viết; kiểm kho (stocktake) mobile; `batch-profit`; `stock-value`; loyalty; `suppliers/{id}/debt`; `product-groups`; `receipt-suggestions`; CORS /v1 (luồng Oracle); badge PENDING `/me/home`; PDF đơn đặt hàng NCC; đo p95 trên VPS.

## LÔ 6 (08/12) – code xong, `go build` + `go vet` (gồm test) sạch; CHƯA chạy test tích hợp, CHƯA chạy golangci-lint
**Lý do:** Docker Desktop hỏng kho image (`input/output error` ở containerd content store) nên không có Postgres/Go trong container. Build/vet chạy bằng Go 1.23.4 cài ở thư mục tạm (`GOTOOLCHAIN=local`). Việc cần làm ngay khi Docker khỏe lại: chạy `go test ./...` (lệnh ở mục Môi trường chạy) và golangci-lint, sửa lỗi test nếu có (test viết chưa từng chạy; seed của test có thể thiếu cột bắt buộc).
- **Nhóm A** (migration 0250_product_groups.sql): `internal/marketing` (OWNER): `/admin/banners|promotions|flash-sales|vouchers|posts|pages` đầy đủ CRUD theo spec (PROMOTION_OVERLAP / PROMOTION_IN_USE / CODE_EXISTS / VOUCHER_IN_USE / LIMIT_BELOW_USED; flash sale cần cờ `flash_sale`; `RunScheduler` mỗi phút chuyển bài SCHEDULED → PUBLISHED). `internal/loyalty` + `store/loyalty.go`: `GET /customers/{id}/loyalty`, `POST .../adjust`, `POST /store/loyalty/lookup` (5/giờ/IP, redeem_token HMAC 15 phút, secret `STORE_REDEEM_SECRET`), tích điểm qua hook `order.AfterComplete` (idempotent theo order_id), thu hồi qua `AfterReturn`. `GET/POST /product-groups`, `PATCH /{id}` (catalog/groups.go). `GET /inventory/receipt-suggestions` (inventory/suggest.go; 200 `found:false` khi chưa từng nhập).
- **Nhóm B** (migration 0260_batch_profit_vn_day.sql, thay view `v_batch_profit` để `day` theo giờ VN): `/inventory/stocktakes` (list/create/get/scans/variance/submit/apply; scan idempotent theo client_scan_id; apply OWNER + Idempotency-Key, sinh stock_adjustments STOCKTAKE), `GET /reports/batch-profit` (json + xlsx), `GET /reports/stock-value`, `GET /suppliers/{id}/debt`, `POST /suppliers/{id}/payments` (422 AMOUNT_EXCEEDS_DEBT), `CompleteReceipt` ghi ledger RECEIPT.
- **Chưa làm:** đổi điểm khi đặt đơn (web/POS vẫn từ chối `points_redeem`; `VerifyRedeemToken` sẵn), job hết hạn điểm, outbox `site.rebuild` (chưa có notifier Cloudflare deploy hook), `/suppliers/returns`, hủy phiên kiểm kho (CANCELLED), SePay đối soát tự động, badge PENDING `/me/home`, PDF đơn NCC, đo p95 trên VPS, migration receipt_scans (đã có từ 0240).
- **Spec issue chuyển plan** (openapi 0.6.9 chưa cập nhật các route lô 6): mã lỗi STOCKTAKE_SCOPE_BUSY/NOT_REVIEW/NOT_COUNTING, PRODUCT_OUT_OF_SCOPE, PROMOTION_OVERLAP/IN_USE, VOUCHER_IN_USE, LIMIT_BELOW_USED; list admin bọc `{items}`; FlashSaleInput.per_customer_limit lưu vào cột per_order_limit; voucher JSON `total_limit` ↔ cột usage_limit, FREESHIP bị từ chối; receipt-suggestions thêm same_supplier/price_changed/price_variance_pct/supplier_id; scan bỏ qua `barcode`; stock-value dùng giá vốn lô hiện tại kể cả `as_of` quá khứ; trả CASH NCC không trừ expected_cash ca; công nợ NCC chỉ OWNER; settings mới `receipt_price_variance_pct`, `loyalty_earn_per_vnd` (xem code).
- Số migration kế: 0270+.
## Nhánh feat/lucky-draw (08/12): TASK-P-03 chương trình B "Quay lấy số"
Code xong, IN_TEST: migration `0280_campaigns.sql`, `internal/campaign`, openapi/schema 0.7.0. Chưa chạy được test tích hợp (không có Postgres): chạy `go test ./internal/campaign/` trên DB thật trước khi review. Chương trình A (check/spin) chưa làm. Chi tiết: `handoff/TASK-P-03.md`.
