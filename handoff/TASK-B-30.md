# TASK-B-30: Store availability, sự kiện funnel, trường mới của StoreProduct
Status: IN_TEST | Owner: code | Sprint: W3 | Spec version: v0.6.5 (xếp ngay sau B-09; luồng storefront đang chờ)

## Mục tiêu
Cho storefront SSG lấy giá/tồn "tươi", gửi sự kiện funnel ẩn danh và có đủ dữ liệu SEO. Chỉ đọc: docs/05-ui/storefront-review.md P0-3, P0-8, P0-9; openapi `/store/availability`, `/store/events`, `/reports/store-funnel`, schemas `StoreProduct`, `StoreAvailabilityItem`, `StoreEvent`, `FlashInfo`, `LabelPublic`; schema.sql mục 20 (`store_events`); handoff/STATUS-storefront.md mục "Còn thiếu".

## Phạm vi file
backend/migrations/0185_store_events.sql, backend/internal/store/** (availability, events, mở rộng StoreProduct), backend/internal/report (funnel), backend/internal/worker (dọn 90 ngày), test liên quan.

## Acceptance Criteria
- AC1: `GET /store/availability?slugs=a,b,…` trả `items[]` đúng `StoreAvailabilityItem` (units: unit_id, price, compare_at_price, in_stock; flash; labels; nearest_expiry_month; updated_at) + `server_now`; slug lạ bị bỏ qua; > 50 slug → 422; header `Cache-Control: public, s-maxage=60, stale-while-revalidate=300`; 1 truy vấn gom theo product_id (không N+1).
- AC2: Không lộ số tồn, số lô, giá vốn; `in_stock` = on_hand − reserved − lô hết hạn/chặn > 0; giá áp dụng theo BR-10 (flash còn quota > KM > giá web).
- AC3: `StoreProduct` (catalog, products/{slug}, home, promotions) có thêm `labels[]` (chỉ nhãn bật, đúng thứ tự; nếu S-01 chưa xong trả mảng rỗng), `flash` (null nếu không), `nearest_expiry_month` (YYYY-MM của lô FEFO sắp bán), `sku`, `gtin` (mã vạch đơn vị gốc), `updated_at`; `far_expiry_label` giữ lại, đánh dấu deprecated.
- AC4: `POST /store/events`: nhận `application/json` và `text/plain` (sendBeacon), ≤ 20 sự kiện, ≤ 8 KB (413), rate limit 120/phút/IP (429), chỉ Origin storefront (CORS allowlist cấu hình), tên sự kiện ngoài danh sách bị bỏ; luôn 204 nhanh, ghi bất đồng bộ; KHÔNG lưu IP, User-Agent, SĐT hay tên; flag `store_events` tắt → 204 và bỏ qua.
- AC5: Migration 0185 tạo `store_events` (schema.sql mục 20) idempotent; job hằng đêm xóa bản ghi cũ hơn 90 ngày.
- AC6: `GET /reports/store-funnel` (OWNER) tổng hợp view_item → add_to_cart → begin_checkout → purchase theo ngày hoặc nguồn (utm.source/ref), đếm theo session_id duy nhất; STAFF → 403.
- AC7: Đo p95 `/store/availability` với 50 slug < 80ms trên dữ liệu 2.000 SKU (ghi kết quả, đo chính thức trên VPS).

## Test bắt buộc
Integration Postgres thật AC1–AC6: slug lạ, 51 slug, SP hết hàng/đang flash, nhãn tắt không xuất hiện, sự kiện text/plain, body quá lớn, rate limit, không lưu PII (kiểm cột), job xóa 90 ngày với đồng hồ giả.

## Code notes (code ghi)
Migration dùng: `0185_store_events.sql` (CREATE TABLE/INDEX IF NOT EXISTS, chạy lại an toàn; test chạy 2 lần). Không có `0184`.
Endpoint mới: `GET /store/availability` (1 truy vấn gom theo product_id cho mỗi loại dữ liệu, số truy vấn cố định ~7 bất kể số slug; `Cache-Control: public, s-maxage=60, stale-while-revalidate=300`; slug lạ bỏ qua; >50 slug hoặc rỗng -> 422), `POST /store/events` (204; json và text/plain; 8 KB -> 413; 120/phút/IP -> 429; Origin ngoài `STORE_ALLOWED_ORIGINS` -> 403, danh sách rỗng = không kiểm; OPTIONS preflight), `GET /reports/store-funnel` (OWNER, STAFF 403; `group_by=day|source`, đếm DISTINCT session_id, kèm `totals` tính trên toàn kỳ). Code: `internal/store/{catalog,events}.go`, `internal/report/funnel.go`, job xóa 90 ngày `store.PurgeEvents` chạy lúc khởi động + mỗi 24h trong `cmd/symaishop/main.go` (không có package `worker`).
StoreProduct mới: `labels[]`, `flash`, `nearest_expiry_month` (YYYY-MM lô còn hạn gần nhất), `sku`, `gtin` (mã vạch nhỏ nhất của đơn vị gốc), `updated_at`; `far_expiry_label` giữ (deprecated, tính khi HSD gần nhất >= 12 tháng).
`labels[]`: kiểm tra `product_labels`/`product_label_links` đã tồn tại chưa: CHƯA (S-01 chưa làm; schema.sql ghi 0180 nhưng số đó đã dùng cho order_refs), nên code dùng `to_regclass` lúc chạy: chưa có bảng -> `[]`; có bảng -> trả nhãn `is_active` theo `sort_order, id` (đã test bằng bảng tạm trong test).
Giả định: cờ `store_events` nằm trong `settings.feature_flags` (thêm tên cờ vào `featureFlagNames`, platform/auth/settings.go); cờ chưa đặt = TẮT (quy ước chung "cờ chưa đặt = false") nên owner phải bật trước khi thu sự kiện. Sự kiện: tên ngoài danh sách bị bỏ, >20 sự kiện chỉ lấy 20 đầu, JSON hỏng vẫn 204, `utm` chỉ giữ utm_source/medium/campaign/term/content/ref (<=100 ký tự), `order_code` chỉ khi purchase và đúng `SM\d{10}`, `ts` ngoài [-24h,+5m] thay bằng giờ server. Ghi DB bất đồng bộ (kênh đệm 1024, đầy thì bỏ), không lưu IP/UA. Rate limit sự kiện nằm trong bộ nhớ.
AC6: làm xong (có test). AC7 (đo p95 50 slug trên 2.000 SKU): CHƯA đo, để test/VPS.
Test: `internal/store/store_test.go` (availability, slug lạ, 51 slug, hết hàng/flash/hết quota flash, nhãn tắt không xuất hiện, text/plain, 413, 429, kiểm cột không PII, purge 90 ngày với mốc thời gian giả, funnel OWNER/STAFF).
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 1 ngày; ưu tiên sau B-09; storefront đã gọi endpoint này và chạy được khi 404)
- 2026-12-07 code -> IN_TEST (migration 0185; AC1-AC6 xong, AC7 chưa đo)
