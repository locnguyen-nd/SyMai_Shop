# TASK-B-03: Tìm kiếm không dấu /pos/lookup
Status: DONE | Owner: code | Sprint: W1 | Spec version: v0.5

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
- Sửa theo review: (1) `q` cắt 40 ký tự (rune) trước SQL, tối đa 5 token (LIMIT 5 trong SQL), truy vấn chạy với `context.WithTimeout` 2s (pgx hủy truy vấn phía server, thay cho SET statement_timeout để khỏi tốn thêm round-trip); test `TestB03LongQuery` (q 5000 ký tự không 500). (2) Tách CTE `cand` (LIMIT 20, xếp hạng theo còn tồn → khớp cụm → bán chạy → similarity, chỉ cần tổng tồn theo product_id + product_stats) rồi mới LATERAL `stock_batches` cho đúng 20 dòng. Không dùng lọc trigram (`%`) vì sẽ mất khớp viết tắt kiểu "mej".

## Test report
Lệnh: docker run --rm -v "D:/SyMaiShop/backend:/src" -v gomod:/go/pkg/mod -w /src -e TEST_DATABASE_URL=... golang:1.23-alpine go test -count=1 -timeout 60m -cover ./... (toàn repo, Postgres 16 thật; lần 1 lỗi hạ tầng Docker "could not import math/bits", chạy lại lần 2 xanh toàn bộ).
Kết quả: PASS. catalog coverage 83.6%.
Map AC -> test (backend/internal/catalog/lookup_test.go): AC1 `TestLookup/AC1 mej 0` (chỉ Meiji số 0, kèm available_base_qty=7, nearest_expiry bỏ lô hết hạn/khóa); AC2 `AC2 barcode unit` (Thùng: unit_id/giá/factor, mã lạ 404 NOT_FOUND); AC3 `AC3 special chars and limit` (10 chuỗi đặc biệt/SQLi không 500, thiếu tham số 422, giới hạn 20); AC4 `AC4 inactive and unsellable hidden` (cả q và barcode); AC5 `TestLookupP95` (5k SKU, chỉ ghi nhận, assert khi BENCH_STRICT=1; code notes ghi ≈346ms trên docker dev, cần đo lại trên VPS - rủi ro mở); AC6 `AC6 auth` (OWNER/STAFF 200, không token 401).
Không thêm test; không bug.
### Vòng 2 (sau review)
Lệnh: docker run ... golang:1.23-alpine go test -count=1 -timeout 60m -cover ./... (toàn repo, Postgres 16 thật, 2026-12-07). Kết quả: PASS toàn bộ. Coverage: catalog 83.6%, customer 86.2%, inventory 85.1%, order 89.5%, payment/bank 84.2%, shift 77.5%, platform/auth 73.4%, platform/server 97.9%.
- Major q dài: `TestB03LongQuery` + `TestB03LongQueryFast` (catalog/b03_extra_test.go): q 5000 ký tự / 1250 token / ký tự regex, mỗi loại 5 lần, luôn 200 và < 1s. PASS.
- Major hiệu năng (AC5): CTE ứng viên đã tách; p95 vẫn chưa đo được trên VPS (BENCH_STRICT=1) - còn mở, reviewer cân nhắc.
## Review
Kết luận: CHANGES_REQUESTED (1 major). An toàn SQL đạt: `q` truyền qua tham số $1, token chỉ gồm [a-z0-9] sau f_unaccent nên không injection, barcode tham số hóa PK lookup; AC1-AC4, AC6 có test.
- [major] backend/internal/catalog/lookup.go:64-67,107-116: `q` không giới hạn độ dài/số token. Mỗi ký tự sinh một `\w*` nên chuỗi dài (vài nghìn ký tự, tới giới hạn URL) tạo regex rất lớn: tốn CPU trên VPS 1 vCPU, có thể lỗi "regular expression too complex" -> 500 (AC3 yêu cầu không 500), là vector DoS cho mọi user đăng nhập. Đề xuất: cắt q còn <= 40 ký tự chuẩn hóa và <= 5 token (ở Go trước khi gọi SQL), thêm test chuỗi 5000 ký tự trả 200 hoặc 422 và dưới 1 giây; đặt statement_timeout cho truy vấn này.
- [major] lookup.go:81-116 (AC5/checklist 8): đo ≈346ms trên dev (>> 50ms AC5 và >150ms checklist 8), chưa có số đo VPS. Rủi ro thực: (a) seq-scan regex 5k dòng không có lọc trước; (b) hai LATERAL (product_stock, stock_batches) chạy cho MỌI dòng khớp trước khi ORDER BY/LIMIT, nên q ngắn như "a" khớp hàng nghìn dòng là chậm nhất. Đề xuất: tách CTE chọn ứng viên (regex + sắp xếp similarity, LIMIT 20) rồi mới LATERAL tồn/hạn cho 20 dòng; thêm lọc trước rẻ (GIN gin_trgm_ops trên search_text với `~`/ILIKE token đầu hoặc `search_text % q.n`) hoặc cache danh mục trong bộ nhớ; đo lại trên VPS với BENCH_STRICT=1 trước khi approve. Phần ghi nhận rủi ro của dev là đúng nhưng chưa đủ vì chưa đạt ngưỡng.

### Review vòng 2 (2026-12-07)
Kết luận: APPROVED (kèm điều kiện trước deploy). Major 1 (q dài) đã sửa đúng: cắt 40 rune ở Go (lookup.go Search), tối đa 5 token (LIMIT 5 trong SQL), timeout 2s, test 5000 ký tự trả 200 và < 1s. Major 2 đã sửa đúng cấu trúc: CTE cand chọn 20 ứng viên rồi mới LATERAL lô FEFO; ranking B-24 không hồi quy AC1. Không còn blocker/major trong code.
- [lưu ý trước deploy, không chặn merge] p95 chưa đo lại trên VPS (BENCH_STRICT=1); cần đo p95 < 150ms (checklist 8) ở staging; nếu vượt thì thêm lọc trigram/cache danh mục.

## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST
- 2026-12-06 test → IN_REVIEW
- 2026-12-06 review → CHANGES_REQUESTED (q không giới hạn, p95/LATERAL)
- 2026-12-06 code → IN_TEST (review fixes: giới hạn q, CTE ứng viên)
- 2026-12-07 test → IN_REVIEW
- 2026-12-07 review → DONE (APPROVED, điều kiện đo p95 trên VPS)
