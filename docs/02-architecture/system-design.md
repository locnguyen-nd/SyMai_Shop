# System Design (v0.1)

## 1. Kiến trúc tổng thể

```mermaid
flowchart TB
    subgraph Client
        POS[POS/Admin SPA<br/>pos.symaishop.vn]
        SF[Storefront SPA<br/>shop.symaishop.vn]
        SCAN[Máy quét USB] --> POS
        POS --> PRN[Máy in K80/K58]
        AGENT[Print Agent trong LAN cửa hàng] -- RAW TCP 9100 --> PRN
    end
    subgraph Cloudflare[Cloudflare Free]
        CDN[DNS + SSL + WAF + CDN]
        PAGES[Pages: static build]
        R2[(R2: ảnh SP + backup)]
        TS[Turnstile]
    end
    subgraph VPS[VPS Ubuntu 1-2 vCPU / 2GB]
        CADDY[Caddy :443<br/>Origin cert, chỉ nhận IP Cloudflare]
        API[symaishop binary Go 1.23<br/>chi router]
        W[Worker goroutines<br/>outbox dispatcher]
        SSE[SSE hub]
        PG[(PostgreSQL 16)]
        BK[cron: pg_dump → zstd → rclone R2]
    end
    subgraph External
        MSG[Meta Messenger Send API]
        ZALO[Zalo OA API / ZNS]
        BANK[SePay/Casso webhook]
        VQR[VietQR image API / tự sinh EMVCo]
    end
    POS & SF --> CDN
    CDN --> PAGES
    CDN -->|api.symaishop.vn| CADDY --> API
    SF -->|ảnh| R2
    API --> PG
    API -->|ghi outbox trong TX| PG
    W -->|poll/LISTEN| PG
    W --> MSG & ZALO
    BANK -->|webhook| API
    API --> SSE -->|đơn mới, CK đã nhận| POS
    BK --> PG
    BK --> R2
```

### Quyết định kiến trúc (ADR tóm tắt)
| # | Quyết định | Lý do | Đánh đổi |
|---|---|---|---|
| ADR-1 | **Modular monolith**, 1 binary Go | 1 VPS nhỏ, 1 dev team; deploy = copy binary + systemd restart | Không scale ngang — không cần ở quy mô A2 |
| ADR-2 | **Transactional Outbox** thay cho chỉ dùng buffered channel | Channel mất sự kiện khi process restart/crash. Ghi `outbox_events` cùng TX với đơn; channel chỉ là tín hiệu "wake up" + `LISTEN/NOTIFY` | Thêm 1 bảng + poll 2s fallback |
| ADR-3 | FEFO bằng `SELECT … FOR UPDATE` trên `stock_batches` (pessimistic lock) | Đúng tuyệt đối, tranh chấp thấp (A2) | Khóa theo hàng; sắp xếp khóa theo `product_id` tránh deadlock |
| ADR-4 | **SSE** (không WebSocket) cho chuông POS | Một chiều, đơn giản, qua Cloudflare OK (heartbeat 25s) | Cloudflare timeout 100s → client tự reconnect |
| ADR-5 | pgx v5 + **sqlc**, migration bằng **goose** | Type-safe, không ORM, nhanh | Viết SQL tay |
| ADR-6 | Tìm kiếm: `unaccent` + `pg_trgm` GIN trên cột `search_text` | Không cần Elasticsearch; < 50ms với 5k SKU | — |
| ADR-7 | Auth: JWT access 15' + refresh token (httpOnly cookie) cho staff; storefront ẩn danh | Stateless, đơn giản | Thu hồi qua bảng `sessions` |
| ADR-8 | Ảnh: upload presigned URL trực tiếp lên R2; resize WebP bằng Cloudflare Image Resizing **không có ở Free** → resize ở client (canvas) trước khi upload, 2 size 400/1200 | 0đ | Chất lượng phụ thuộc client admin |
| ADR-10 | Thông báo nội bộ: Zalo Bot + Web Push + SSE; Messenger/Zalo OA chỉ trong cửa sổ hội thoại (xem 06-integrations mục 0) | Chính sách Zalo OA 06/2026 + Meta 04/2026 | Cần PoC Zalo Bot |
| ADR-11 | **Storefront dùng Astro (SSG) + React islands** trên Cloudflare Pages thay cho SPA thuần | Blog/khuyến mãi là kênh kéo khách qua Google và chia sẻ Zalo/Facebook → cần HTML sẵn, meta OG; SPA thuần bị index kém, link chia sẻ không có ảnh | Rebuild khi đăng bài/đổi KM: outbox `site.rebuild` gọi Pages deploy hook (debounce 2'); giá/tồn vẫn lấy client-side từ API nên không cần rebuild khi bán |
| ADR-12 | **In từ điện thoại qua hàng đợi `print_jobs` + Print Agent (kéo ra ngoài qua HTTPS)**; Web Bluetooth chỉ là đường phụ cho Android; luôn có chia sẻ PDF/ảnh | Trình duyệt không mở được TCP tới máy in LAN và iOS Safari không có Web Bluetooth; VPS ở xa không thấy LAN. Agent chỉ gọi ra ngoài nên không phải mở cổng/NAT. Backend render ESC/POS raster một lần → tiếng Việt đúng trên mọi máy in, in lại giống hệt | Thêm 1 chương trình nhỏ (Go, chạy như service) + 3 bảng; cần 1 máy bật trong LAN; Web Bluetooth chỉ máy BLE |
| ADR-13 | **2 vai trò (OWNER/STAFF) + PIN trên thiết bị tin cậy**; vượt quyền bằng PIN OWNER, không thêm vai trò | Shop nhỏ, phân quyền nhiều tầng khó dùng và dễ cấu hình sai. PIN 4–6 số yếu nên chỉ hợp lệ cùng `device_token` do OWNER đăng ký, có khóa sau 5 lần sai, hash argon2id | Mất điện thoại đã đăng ký → OWNER phải thu hồi thiết bị; STAFF không có quyền riêng tinh chỉnh |
| ADR-14 | **OCR phiếu NCC qua vision LLM giá thấp, chạy bất đồng bộ (worker), luôn ra phiếu nhập DRAFT** | Phiếu NCC khổ/format không cố định, OCR truyền thống cần rule riêng từng NCC; LLM đọc tốt hơn nhưng không chắc chắn → người xác nhận. Kết quả khớp SP bằng `pg_trgm` + mã vạch | Chi phí theo ảnh, gửi ảnh ra ngoài (A16), độ chính xác hạn chế; có thể tắt bằng flag `ocr_receipt` |
| ADR-15 | **Sổ quỹ = view hợp nhất** (`v_cashbook` từ payments + supplier_payments + cash_entries) thay vì bảng sổ cái riêng; lãi thực tính ở view | Không nhân đôi nguồn sự thật, không lệch số; trả NCC không tính vào chi phí để tránh trừ giá vốn hai lần | View nặng khi dữ liệu lớn → thêm index theo ngày, đủ cho < 500 đơn/ngày |
| ADR-9 | Caddy chỉ chấp nhận IP Cloudflare + Authenticated Origin Pulls | Ẩn origin, chống bypass WAF | — |

## 2. Module backend (package Go)

```
backend/
├── cmd/symaishop/main.go        # http server + worker + migrate subcommand
├── internal/
│   ├── platform/  (config, db pool, logger slog, httpx, idempotency, auth/jwt, sse)
│   ├── catalog/   (products, units, barcodes, brands, categories, search)
│   ├── inventory/ (batches, receipts, adjustments, stocktake, FEFO allocator, reservations)
│   ├── order/     (POS sale, online order state machine, returns)
│   ├── payment/   (cash, vietqr, bank webhook, debt ledger)
│   ├── customer/
│   ├── notify/    (outbox dispatcher, messenger, zalo, zns, templates)
│   ├── report/
│   └── migration/ (KiotViet importer)
├── migrations/    # goose SQL
└── queries/       # sqlc
```

## 3. Data flow chính

### 3.1 Bán tại quầy (POS checkout)
```mermaid
sequenceDiagram
    participant C as POS UI
    participant A as API
    participant DB as PostgreSQL
    participant H as SSE Hub
    C->>A: POST /pos/orders (Idempotency-Key, items[unit_id,qty], payments[])
    A->>DB: BEGIN
    A->>DB: check idempotency_keys
    A->>DB: SELECT units+prices (validate giá, quyền giảm giá)
    loop mỗi product_id (sort tăng dần)
        A->>DB: SELECT ... FROM stock_batches WHERE product_id=$1 AND qty_on_hand>0 AND expiry_date>=today ORDER BY expiry_date, received_at FOR UPDATE
        A->>A: phân bổ FEFO; thiếu → ROLLBACK 409 INSUFFICIENT_STOCK
        A->>DB: UPDATE stock_batches; INSERT stock_movements, order_item_batches
    end
    A->>DB: INSERT orders, order_items, payments, (debt_ledger nếu ghi nợ)
    A->>DB: INSERT outbox_events(order.completed) ; COMMIT
    A-->>C: 201 {order, receipt}
    C->>C: window.print() K80
```

### 3.2 Đơn online
```mermaid
sequenceDiagram
    participant S as Storefront
    participant A as API
    participant DB as PostgreSQL
    participant W as Worker
    participant M as Messenger/Zalo
    participant P as POS (SSE)
    S->>A: POST /store/orders (Turnstile token, Idempotency-Key)
    A->>A: verify Turnstile, rate limit (IP, phone)
    A->>DB: BEGIN; upsert customer theo SĐT
    A->>DB: lock products (FOR UPDATE trên product_stock_summary), kiểm tồn khả dụng
    A->>DB: INSERT orders(NEW), order_items, stock_reservations(exp 24h)
    A->>DB: INSERT outbox_events(order.created); COMMIT; NOTIFY outbox
    A-->>S: 201 {code, total, vietqr}
    W->>DB: SELECT ... FROM outbox_events WHERE status='PENDING' FOR UPDATE SKIP LOCKED
    par
        W->>M: Messenger Send API (chủ shop)
        W->>M: Zalo OA message (chủ shop/nhóm)
    end
    W->>DB: status=SENT | retry backoff 5s,30s,2m,10m,1h (max 8) → DEAD
    A->>P: SSE event order.created (chuông)
    Note over P,DB: Nhân viên CONFIRM → PACKING: release reservation + trừ FEFO trong 1 TX
```

### 3.3 Đối soát chuyển khoản
`Bank (SePay) → POST /webhooks/bank` (verify API key/HMAC) → parse nội dung tìm `SM\d{10}` → `INSERT payments (idempotent theo bank_txn_id)` → nếu đủ tiền: `orders.payment_status=PAID` → outbox `payment.received` → SSE POS "Đã nhận CK".

### 3.4 Nhập hàng
Phiếu nhập DRAFT → thêm dòng (unit, qty, batch_code, expiry, cost) → `POST /receipts/{id}/complete` → TX: tạo/cộng `stock_batches` (unique `product_id, batch_code, expiry_date`), `stock_movements(RECEIPT)`, cập nhật giá vốn bình quân tham khảo.

### 3.5 In từ điện thoại (v0.4)
```mermaid
sequenceDiagram
  participant P as Điện thoại (PWA)
  participant API as Backend
  participant DB as print_jobs
  participant AG as Print Agent (LAN)
  participant PR as Máy in LAN
  P->>API: POST /print/jobs {printer_id, doc_type, ref_id} + Idempotency-Key
  API->>API: render ESC/POS raster (58/80mm)
  API->>DB: INSERT QUEUED (payload)
  API-->>P: 202 {job_id}
  AG->>API: POST /agent/print/claim (long-poll 25s, Bearer agent token)
  API->>DB: SELECT … FOR UPDATE SKIP LOCKED → CLAIMED
  API-->>AG: job + payload
  AG->>PR: RAW TCP :9100
  AG->>API: POST /agent/print/{id}/result {ok|error}
  P->>API: GET /print/jobs/{id} (hoặc SSE) → PRINTED / FAILED
```
- Bluetooth Classic (Android): PWA gọi cùng endpoint `format=escpos`, rồi mở `rawbt:base64,<payload>`; RawBT in qua kết nối SPP đã ghép. Payload lớn → chia sẻ file cho RawBT. Cần PoC trong W1.
- Đường Bluetooth BLE Android: PWA gọi `GET /orders/{id}/receipt?format=escpos&paper=58` rồi ghi byte vào characteristic (chunk 100–180 byte, có delay) bằng Web Bluetooth.
- Job CLAIMED quá 60s mà agent không báo kết quả → trả về QUEUED (tối đa 3 lần). Agent offline > 2 phút → UI hiện cảnh báo và đề nghị "Chia sẻ PDF".
- Bảo mật: token agent chỉ có quyền `/agent/print/*`, lưu hash; chỉ kéo job của máy in gắn với agent đó.

### 3.6 Phiếu nhập từ ảnh (O-08, ADR-14)
```mermaid
sequenceDiagram
  participant P as Điện thoại
  participant API as Backend
  participant W as Worker OCR
  participant AI as Dịch vụ vision (ngoài)
  P->>API: presign + upload 1–5 ảnh lên R2
  P->>API: POST /inventory/receipt-scans {image_keys}
  API-->>P: 202 {scan_id}
  W->>AI: ảnh → JSON {supplier, lines[name,qty,unit,price,batch,expiry]}
  W->>W: khớp SP (mã vạch, pg_trgm) → receipt_scan_lines
  W->>API: tạo goods_receipts DRAFT (dòng khớp)
  P->>API: GET /inventory/receipt-scans/{id} (poll/SSE)
  P->>API: PATCH lines (chọn SP, sửa SL/giá/HSD) → Xác nhận phiếu
```
- Timeout 60s, retry 2 lần; lỗi → status FAILED + nhập tay. Hạn mức ảnh/ngày ở `settings.ocr_daily_limit`.
- Prompt yêu cầu JSON theo schema cố định, số tiền VND nguyên; mọi giá trị ngoài khoảng hợp lý (giá lệch > 10% so lần trước, SL > 10× thường) gắn cờ vàng.

## 4. Non-functional
| Hạng mục | Thiết kế |
|---|---|
| Hiệu năng | pgx pool 10 conn; Postgres `shared_buffers=512MB`, `work_mem=8MB`; index trên mọi FK + truy vấn FEFO `(product_id, expiry_date) WHERE qty_on_hand>0`. Storefront catalog cache Cloudflare 60s (`Cache-Control: s-maxage=60, stale-while-revalidate=300`) + ETag. |
| Bảo mật | HTTPS end-to-end; CORS chỉ 2 origin; RBAC middleware; bcrypt cost 12; rate limit token-bucket in-memory; Turnstile; audit log; secret qua `/etc/symaishop/env` (chmod 600). |
| Độ tin cậy | systemd `Restart=always`; graceful shutdown 15s (drain worker); health `/healthz`, `/readyz`; UptimeRobot free ping. |
| Backup | 02:00 `pg_dump -Fc | zstd` → R2 (giữ 14 ngày + 8 tuần); thử restore tự động Chủ nhật vào DB tạm. Tùy chọn: WAL-G lên R2 cho PITR. |
| Logging/Monitor | slog JSON → journald; `/metrics` Prometheus (tùy chọn Grafana Cloud free). Cảnh báo lỗi worker DEAD → Messenger chủ shop. |
| Offline POS | v1: không offline. Mất mạng → hiển thị banner, giỏ hàng giữ trong localStorage. (Rủi ro R3, xem plan.) |

## 5. Triển khai
- Build: GitHub Actions → `GOOS=linux GOARCH=amd64 CGO_ENABLED=0` → scp binary + `systemctl restart` (hoặc pull artifact). Frontend: Cloudflare Pages git integration, 3 project (pos, storefront; admin gộp vào pos app theo route).
- Môi trường: `staging` (cùng VPS, DB `symaishop_staging`, port khác) + `production`.
- Chi phí: VPS ~120–150k; Cloudflare 0đ; R2 0đ (< 10GB); ZNS theo tin; domain ~300k/năm (ngoài 150k/tháng).
