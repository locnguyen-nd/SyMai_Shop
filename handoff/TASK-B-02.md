# TASK-B-02: Catalog API
Status: DONE | Owner: test | Sprint: W1 | Spec version: v0.3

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
Lệnh: `docker run --rm -v D:/SyMaiShop/backend:/src -v gomod:/go/pkg/mod -w /src -e TEST_DATABASE_URL=... golang:1.23-alpine go test -count=1 -timeout 40m -cover ./internal/catalog/... ./internal/customer/...` (Postgres 16 thật, DB tạo từ database mẫu; không lỗi do testutil/db.go).
Kết quả: PASS toàn bộ, coverage catalog 83.2%. Test thêm: `backend/internal/catalog/catalog_extra_test.go`.
Map AC -> test:
- AC1: TestCreateProduct_AC1 (201, 422 thiếu/thừa base, factor, giá âm, trùng mã vạch trong input, không rò rỉ bản ghi)
- AC2: TestConflicts_AC2 (SKU 409, barcode 409 meta.barcodes, rollback TX, PUT dùng mã của mình/của SP khác)
- AC3: TestUpdateSyncUnits_AC3 (thêm/sửa/xóa unit, đổi mã vạch, hoán đổi tên, xóa unit đã dùng trong order_items -> 409 + rollback, 404); TestDeactivateAndNoCost_AC3_AC4 (is_active qua PUT)
- AC4: TestListSearchPaging_AC4 (q không dấu, barcode, brand_id, is_active, cursor, limit/cursor sai 422, không lộ giá nhập); TestDeactivateAndNoCost_AC3_AC4
- AC5: TestAuthz_AC5 (CASHIER/WAREHOUSE đọc 200, ghi 403, không token 401)
- AC6: TestPresignPut_* (ký SigV4 xác định, đổi theo key/content-type/time/secret, chưa cấu hình), TestPresignEndpoint_AC6 (503, TTL 300, content_type chỉ webp, 404), TestPresignKeyFormatAndMissingEnv_AC6 (regex key p/{id}/{uuid}-{size}.webp, thiếu từng biến env -> 503 SERVICE_UNAVAILABLE)
- AC7: TestSlug_AC7, TestSlugify, TestBrandsCategories
Bug: không có. Lưu ý: Spec issue code đã ghi (brands/categories, is_active, xóa mềm unit, SERVICE_UNAVAILABLE) chuyển plan.
## Review
Kết luận: APPROVED (không blocker/major). Test report đủ, mọi AC có test.
Checklist: (1) TX Create/Update đúng, Update khóa products FOR UPDATE, list 2 query/trang không N+1; (2) tiền BIGINT, không float; (3) n/a (không tạo đơn/thanh toán); (4) SQL tham số hóa (chỉ nối placeholder $n, LIKE đã escape), validate 422 theo trường, ghi chỉ OWNER/MANAGER; (5) không log PII/secret, lỗi 503 chỉ nêu tên biến env; (6)(7) n/a, không migration; (8) list dùng trgm + keyset id, ổn.
Đã kiểm: đúng 1 unit base + factor=1 (model.go:141-193, thêm ux_product_units_base); barcode pre-check + bắt 23505 (store.go:122,47) nên an toàn race; SKU 409; xóa unit bị tham chiếu -> 409 rollback toàn bộ (store.go:284); presign SigV4 TTL 300s, ký content-type;host, UNSIGNED-PAYLOAD, key p/{id}/{uuid}-{size}.webp, thiếu cấu hình -> 503 không panic (handler.go:269).
Finding:
- minor model.go:157,166: factor/min_stock kiểu int không chặn trên (cột INT 32-bit) và name/sku không giới hạn độ dài -> giá trị quá lớn gây 500 thay vì 422. Đề xuất cận trên (factor <= 100000, độ dài tên <= 200).
- minor store.go:320: PUT đổi factor/base của unit đã có order_items/stock_batches vẫn được phép, làm sai ý nghĩa quy đổi lịch sử. Đề xuất chặn đổi factor khi unit đã được tham chiếu (409) hoặc làm khi có cột is_active như Spec issue 3.
- minor store.go:171-179: Slugify rỗng cả với name và sku (toàn ký tự ngoài Latin) cho slug "" . Đề xuất fallback "sp-"+sku hash hoặc 422.
- minor presign.go:75: UNSIGNED-PAYLOAD không ràng buộc dung lượng ảnh; chấp nhận cho MVP, cân nhắc giới hạn bằng quota bucket.
- phụ thuộc: handler.go:34 dùng auth.RoleOwner/RoleManager cứng; spec v0.5 đổi sang OWNER/STAFF thì phải sửa cùng lúc với B-01 (auth) và bảng quyền, test AC5 cập nhật theo.
- SPEC: 4 Spec issue trong phiếu (brands/categories, is_active/is_web_visible, xóa mềm unit, SERVICE_UNAVAILABLE) chuyển plan bump openapi; không chặn merge.
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST (gofmt, go build, go vet sạch; go test ./internal/catalog PASS 12/12; golangci-lint và pnpm chưa chạy trong môi trường này)
- 2026-12-06 test → IN_REVIEW (catalog PASS, cover 83.2%)
- 2026-12-06 review → DONE (APPROVED, chờ chủ dự án merge; spec issue chuyển plan)
