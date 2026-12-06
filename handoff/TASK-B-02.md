# TASK-B-02: Catalog API
Status: IN_TEST | Owner: test | Sprint: W1 | Spec version: v0.3

## Mục tiêu
CRUD products + product_units + barcodes, brands, categories, presign R2 theo openapi.yaml (/products, /products/{id}, /products/{id}/images/presign, brands, categories nếu có trong spec; nếu thiếu endpoint brands/categories thì ghi Spec issue và làm tối thiểu GET/POST).

## Phạm vi file
backend/internal/catalog/**, backend/queries (nếu dùng sqlc), thêm đăng ký route trong backend/internal/platform/server/server.go (chỉ thêm, không đổi logic khác). Migration mới (nếu cần) đặt dải 0100–0199.

## Acceptance Criteria
- AC1: Given POST /products với units có đúng 1 is_base (factor=1) When gửi Then 201, lưu product + units + barcodes trong 1 TX. Thiếu/ thừa unit base → 422 VALIDATION_ERROR.
- AC2: Given barcode đã tồn tại (ở bất kỳ unit) When tạo/sửa Then 409 CONFLICT (hoặc PHONE... không) với meta chỉ ra barcode trùng; SKU trùng → 409.
- AC3: PUT /products/{id} đồng bộ units (thêm/sửa/xóa mềm unit đã dùng trong order_items không được xóa cứng → 409).
- AC4: GET /products?q=&brand_id=&category_id=&is_active= phân trang cursor; q dùng search_text (unaccent). Role CASHIER không thấy giá nhập (không có trong Product).
- AC5: Chỉ OWNER/MANAGER tạo/sửa; CASHIER/WAREHOUSE đọc được; không token 401.
- AC6: presign trả put_url R2 (S3-compatible SigV4, TTL 5 phút, key p/{id}/{uuid}-{size}.webp), content_type chỉ image/webp; cấu hình R2 qua env, thiếu cấu hình → 503 rõ ràng, không crash.
- AC7: slug sinh từ name không dấu, unique (thêm hậu tố nếu trùng).

## Test bắt buộc
Integration Postgres thật cho AC1–AC5, AC7; unit cho ký presign (AC6).

## Code notes
Package `backend/internal/catalog` (pgx v5 thuần, SQL tham số hóa; không cần migration mới, schema 0001 đủ):
- `model.go` (input + validate, 422 theo trường), `store.go` (Create/Update/List/Get, TX), `taxonomy.go` (brands/categories), `handler.go` (route + `Mount`), `slug.go`, `presign.go` (SigV4 query-presign tự cài, không thêm dependency).
- Route: `catalog.Mount(v1, pool, tokens, catalog.R2FromEnv(os.Getenv))` thêm 1 dòng + import vào `platform/server/server.go`. Đọc: mọi role đã đăng nhập; ghi (POST/PUT products, presign, POST brands/categories): OWNER/MANAGER.
- AC1: validate đúng 1 is_base, factor=1; product+units+barcodes trong 1 TX. AC2: pre-check `barcodes` rồi mới insert, 409 CONFLICT `meta.barcodes=[...]`; SKU trùng 409 `meta.field=sku`; fallback bắt 23505. AC3: PUT khóa `products` FOR UPDATE, đồng bộ unit theo `id` (hoặc theo tên nếu không có id); unit bị bỏ khỏi input sẽ bị xóa, nếu bị FK tham chiếu (order_items, ...) -> 409 và rollback toàn bộ. AC4: cursor = base64(id) sắp id giảm dần, `q` tách từ, `f_unaccent` + LIKE trên `search_text` (trgm) hoặc khớp barcode chính xác; units/barcodes nạp theo lô (2 query/trang, không N+1); Product không có giá nhập. AC6: `R2_ACCOUNT_ID|R2_ENDPOINT`, `R2_BUCKET`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_PUBLIC_BASE_URL` (dựng URL ảnh); thiếu -> 503 `SERVICE_UNAVAILABLE`; ký host + content-type, TTL 300s, key `p/{id}/{uuid}-{size}.webp`. AC7: Slugify bỏ dấu + hậu tố `-2`, `-3`; retry khi đụng unique do race.
- Quyết định: lock order không áp dụng (không đụng stock_batches).
### Spec issue (chuyển plan)
1. openapi v0.3 thiếu `GET/POST /brands`, `GET/POST /categories` -> làm tối thiểu (list trả `{items}`, POST 201 trả object; brand trùng tên 409).
2. `ProductInput` không có `is_active`/`is_web_visible` nên không thể ngừng bán SP; đã nhận thêm 2 field optional này (cần bump spec).
3. `product_units` không có cột xóa mềm; hiện xóa cứng unit không bị tham chiếu, bị tham chiếu -> 409 (đúng AC3). Nếu muốn "ngừng bán" unit đã dùng, cần cột `is_active` (hoặc dùng `is_sellable`).
4. Code lỗi `SERVICE_UNAVAILABLE` (503 presign) và `CONFLICT` cho SKU/barcode: openapi enum Problem.code chưa có `SERVICE_UNAVAILABLE`; presign response thêm `content_type`, `expires_in` (client phải gửi đúng header Content-Type khi PUT).
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST (gofmt, go build, go vet sạch; go test ./internal/catalog PASS 12/12; golangci-lint và pnpm chưa chạy trong môi trường này)
