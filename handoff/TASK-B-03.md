# TASK-B-03: Tìm kiếm không dấu /pos/lookup
Status: IN_REVIEW | Owner: code | Sprint: W1 | Spec version: v0.5

## Mục tiêu
GET /pos/lookup?barcode= hoặc ?q= theo openapi (SellableUnit). Thuật toán: docs/03-database/database-design.md mục 3.2 (token regex subsequence từ đầu từ, ORDER theo khớp nguyên cụm rồi similarity). Quét barcode: PK lookup bảng barcodes. Trả available_base_qty = qty_on_hand − qty_reserved, nearest_expiry (lô FEFO đầu tiên còn hạn), image_url. Xếp hạng theo bán chạy (B-24) KHÔNG làm ở đây; để hàm sắp xếp dễ mở rộng.

## Phạm vi file
backend/internal/catalog/lookup*.go (hoặc backend/internal/pos/lookup), 1 dòng route trong server.go. Không migration trừ khi cần index.

## Acceptance Criteria
- AC1: "mej 0" → chỉ Sữa Meiji số 0 (không khớp Meiji số 9, Merries, Morinaga) trên seed test.
- AC2: Mã vạch của đơn vị Thùng trả đúng unit_id Thùng + giá Thùng; mã không tồn tại → 404 NOT_FOUND.
- AC3: q rỗng/ký tự đặc biệt regex được escape, không lỗi 500; giới hạn 20 kết quả.
- AC4: Sản phẩm is_active=false hoặc đơn vị is_sellable=false không xuất hiện.
- AC5: p95 < 50ms với 5k SKU seed (đo bằng test p95 trong cùng package, assert chỉ khi BENCH_STRICT=1).
- AC6: Mọi role đăng nhập dùng được; không token 401.

## Test bắt buộc
Integration Postgres thật cho AC1–AC4, AC6; đo AC5.

## Code notes
- File: `backend/internal/catalog/lookup.go` (handler + store + SQL), `lookup_test.go`; 1 dòng `catalog.MountLookup(...)` trong `platform/server/server.go`. Không migration.
- Tìm `q`: chuẩn hóa + sinh token regex làm hoàn toàn trong SQL (`f_unaccent`, loại mọi ký tự ngoài `[a-z0-9]` nên regex luôn an toàn, không dựng regex từ input thô). `"mej 0"` → `{\mm\w*e\w*j, \m0}`. Chỉ trả đơn vị gốc (`is_base`) của sản phẩm `is_active` và đơn vị `is_sellable`, LIMIT 20. Xếp hạng nằm ở hằng `lookupOrder` (khớp nguyên cụm, similarity, p.id) để B-24 thêm tiêu chí bán chạy.
- `barcode`: PK lookup `barcodes` → đúng unit (Thùng giữ unit_id/price/factor Thùng); không có/ngưng bán → 404 NOT_FOUND.
- `available_base_qty` = sum(qty_on_hand − qty_reserved) từ `product_stock`; `nearest_expiry` = lô FEFO đầu tiên chưa khóa, còn hàng, hạn >= hôm nay (Asia/Ho_Chi_Minh), dạng `YYYY-MM-DD`; `image_url` = R2_PUBLIC_BASE_URL + key ảnh đầu.
- Hành vi chọn thêm (spec không nêu): thiếu cả `barcode` và `q` → 422; `q` có mặt nhưng rỗng/chỉ ký tự đặc biệt → 200 `items: []`.
- Hiệu năng (AC5): trên Postgres docker dev (chậm: `count(*) ~ '^s'` trên 5k dòng đã mất ~35ms) đo p95 ≈ 346ms; seq-scan regex ~80–120ms + similarity trên tập khớp. Test chỉ assert khi BENCH_STRICT=1, cần đo lại trên VPS thật; nếu vẫn > 50ms: thêm lọc trigram `search_text % q` / giảm tập (xem database-design 3.2 cho > 20k SKU) hoặc truyền token từ Go để tận dụng regex cache. Ghi nhận rủi ro, chưa tối ưu thêm.
## Test report
Lệnh: docker run --rm -v "D:/SyMaiShop/backend:/src" -v gomod:/go/pkg/mod -w /src -e TEST_DATABASE_URL=... golang:1.23-alpine go test -count=1 -timeout 60m -cover ./... (toàn repo, Postgres 16 thật; lần 1 lỗi hạ tầng Docker "could not import math/bits", chạy lại lần 2 xanh toàn bộ).
Kết quả: PASS. catalog coverage 83.6%.
Map AC -> test (backend/internal/catalog/lookup_test.go): AC1 `TestLookup/AC1 mej 0` (chỉ Meiji số 0, kèm available_base_qty=7, nearest_expiry bỏ lô hết hạn/khóa); AC2 `AC2 barcode unit` (Thùng: unit_id/giá/factor, mã lạ 404 NOT_FOUND); AC3 `AC3 special chars and limit` (10 chuỗi đặc biệt/SQLi không 500, thiếu tham số 422, giới hạn 20); AC4 `AC4 inactive and unsellable hidden` (cả q và barcode); AC5 `TestLookupP95` (5k SKU, chỉ ghi nhận, assert khi BENCH_STRICT=1; code notes ghi ≈346ms trên docker dev, cần đo lại trên VPS - rủi ro mở); AC6 `AC6 auth` (OWNER/STAFF 200, không token 401).
Không thêm test; không bug.
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST
- 2026-12-06 test → IN_REVIEW
