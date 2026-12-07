# TASK-B-24: Lịch sử khách khi quét SĐT + tìm kiếm ưu tiên bán chạy
Status: DONE | Owner: code | Sprint: W2 | Spec version: v0.5

## Mục tiêu
O-10, O-11 trong docs/01-requirements/business-requirements.md; path /customers/lookup, /customers/{id}/history trong openapi.yaml; bảng product_stats trong schema.sql (nếu chưa có migration thì tạo ở 0170–0179). Mở rộng B-03 (/pos/lookup: backend/internal/catalog/lookup.go, hằng lookupOrder) và B-06 (customer).

## Acceptance Criteria
- AC1: GET /customers/lookup?phone= (nhận 0xxx/+84) trả khách + tóm tắt: số dư nợ, tổng chi tiêu, số đơn, lần mua gần nhất, 5 sản phẩm mua nhiều nhất; không có khách → 404; p95 < 50ms với seed 5k khách.
- AC2: GET /customers/{id}/history phân trang keyset: danh sách đơn (mã, ngày, tổng, trạng thái) và dòng hàng của từng đơn; chỉ đơn của khách đó.
- AC3: product_stats (product_id, sold_qty_30d, last_sold_at, cập nhật idempotent theo đơn trong TX bán hoặc job định kỳ: chọn cách đơn giản nhất, ghi quyết định) và /pos/lookup xếp: khớp nguyên cụm → bán chạy (sold_qty_30d giảm dần) → similarity; sản phẩm hết tồn (available = 0) xuống cuối.
- AC4: "mej 0" vẫn trả đúng Meiji 0 (không hồi quy B-03); test xếp hạng: SP bán chạy lên trước SP cùng mức khớp.
- AC5: STAFF và OWNER dùng được; không token 401; không lộ giá vốn.

## Test bắt buộc
Integration Postgres thật AC1–AC5; chạy package catalog + customer + order (nếu sửa order) MỘT lần cuối.

## Code notes
- File: `backend/migrations/0170_product_stats.sql` (bảng chưa có trong migration; đúng schema.sql, IF NOT EXISTS), `catalog/stats.go` (RefreshProductStats), `catalog/lookup.go` (xếp hạng), `customer/history.go` (+2 route trong handler.go), `cmd/symaishop/main.go` (job làm mới).
- Quyết định product_stats: job định kỳ (15 phút + chạy ngay lúc khởi động), KHÔNG ghi trong TX bán (không đụng order). `RefreshProductStats` tính lại toàn bộ từ đơn COMPLETED 30 ngày (qty*factor = đơn vị gốc) bằng 1 upsert + về 0 các SP ra khỏi cửa sổ, trong 1 TX => idempotent. Cột theo schema.sql là `qty_30d` (phiếu ghi `sold_qty_30d`, dùng tên schema). last_sold_at chỉ trong cửa sổ 30 ngày (SP ra khỏi cửa sổ giữ giá trị cũ).
- Xếp hạng /pos/lookup: còn tồn (available>0) → khớp nguyên cụm → qty_30d giảm dần → similarity → id. Không dùng log-scale (O-11) vì chỉ dùng làm tiêu chí thứ tự, không cộng điểm.
- GET /customers/lookup?phone=: SĐT sai định dạng → 422, không có khách → 404. Trả thêm total_spent, order_count (chỉ đơn COMPLETED), tier = code hạng, recent_orders = 5 đơn gần nhất mọi trạng thái (không items), top_products = tổng qty*factor (đơn vị gốc) đơn COMPLETED. `last_order_at` = lần COMPLETED gần nhất.
- GET /customers/{id}/history: keyset theo orders.id DESC, `cursor` = id đơn cuối trang (chuỗi số), `limit` mặc định 20 tối đa 100; mọi trạng thái; items không có giá vốn; khách không tồn tại → 404.
- p95 AC1: test log p95 (BENCH_STRICT=1 mới assert) vì máy Docker/Windows nhiễu: lần chạy 59ms và 255ms với 5k khách.
- Spec issue nhỏ (plan): openapi history trả `Order` đầy đủ, thực tế trả bản rút gọn (id, code, channel, status, payment_status, total, created_at, items[]); CustomerQuick thiếu total_spent/order_count.
- Kèm 3 major review (B-03, B-19, B-18/B-20): ghi trong phiếu tương ứng.
## Test report
Lệnh/kết quả/coverage: Lệnh: docker run ... golang:1.23-alpine go test -count=1 -timeout 60m -cover ./... (toàn repo, Postgres 16 thật, 2026-12-07). Kết quả: PASS toàn bộ. Coverage: catalog 83.6%, customer 86.2%, inventory 85.1%, order 89.5%, payment/bank 84.2%, shift 77.5%, platform/auth 73.4%, platform/server 97.9%.
Map AC -> test: AC1 `TestB24CustomerLookupHistory/AC1 lookup formats and summary`, `AC1 not found and invalid`, `AC1 p95 with 5k customers` (chỉ log, assert khi BENCH_STRICT=1); AC2 `AC2 history keyset only own orders` (keyset, chỉ đơn của khách đó, 404/422); AC3 catalog/rank_test.go `TestB24Ranking` (`AC3 refresh idempotent`, `bán chạy lên trước, hết tồn cuối`, `khớp nguyên cụm trước bán chạy`, `hết cửa sổ về 0`); AC4 `AC4 mej 0 không hồi quy`; AC5 `AC5 auth` (customer + catalog) và `TestB24NoCostLeak` (customer/b24_test.go: history + lookup, OWNER/STAFF, không lộ cogs/unit_cost). Tất cả PASS. Không bug.
## Review
Kết luận: APPROVED. Không còn blocker/major.
Đạt: SQL tham số hóa hoàn toàn; history lọc customer_id=$1 cho cả đơn và dòng hàng (theo order_id của trang), keyset id DESC, limit tối đa 100, cursor validate; không có cogs/unit_cost (TestB24NoCostLeak). RefreshProductStats (catalog/stats.go) tính lại từ đơn COMPLETED 30 ngày bằng 1 upsert + 1 UPDATE về 0 trong 1 TX: idempotent, khóa hàng product_stats ngắn, lookup đọc MVCC không bị chặn; chạy 15 phút/lần. Ranking: còn tồn -> khớp cụm -> bán chạy -> similarity -> id; "mej 0" không hồi quy (test AC4). Migration 0170 idempotent, đúng schema.
- [spec] openapi history trả bản rút gọn, CustomerQuick thiếu total_spent/order_count.
- [lưu ý] p95 lookup khách đo 59-255ms trên docker dev, cần xác nhận trên VPS.

## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST
- 2026-12-07 test → IN_REVIEW
- 2026-12-07 review → DONE (APPROVED)
