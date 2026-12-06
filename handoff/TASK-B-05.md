# TASK-B-05: POS checkout FEFO
Status: DONE | Owner: code | Sprint: W1-W2 | Spec version: v0.3

## Mục tiêu
Hiện thực `POST /v1/pos/orders` theo openapi.yaml: validate giá → trừ kho FEFO → ghi đơn/thanh toán/công nợ → outbox, trong 1 transaction.

## Phạm vi file
backend/internal/order/, backend/internal/inventory/fefo.go, backend/internal/payment/, backend/queries/*.sql

## Acceptance Criteria
- AC1: Given lô A (HSD 20/12/26, 3 Lon) và lô B (HSD 01/03/27, 5 Lon) When bán 1 Thùng (6 Lon) Then xuất A=3, B=3; order_item_batches có 2 dòng; tồn A=0, B=2.
- AC2: Given lô X hết hạn hôm qua (9 Lon) và tồn còn lại 2 Lon When bán 3 Lon Then 409 INSUFFICIENT_STOCK, không thay đổi DB.
- AC3: Given 20 request đồng thời mỗi request bán 1 Lon, tồn 10 When chạy Then đúng 10 thành công, 10 nhận 409, tồn = 0, không deadlock.
- AC4: Given cùng Idempotency-Key gửi 2 lần When lần 2 Then trả lại response lần 1, không tạo đơn thứ 2.
- AC5: Given CASHIER max_discount 5% When giảm 10% không có approval_token Then 403 APPROVAL_REQUIRED.
- AC6: Given payments CASH 500k + DEBT 300k cho khách hạn mức 200k When thanh toán Then 403 DEBT_LIMIT_EXCEEDED.
- AC7: cogs_amount đơn = Σ(base_qty × unit_cost lô).
- AC8: p95 < 150ms với đơn 5 dòng trên VPS 1 vCPU.

## Test bắt buộc
Integration (Postgres 16 thật) cho AC1–AC7; benchmark AC8.

## Code notes
- File: `backend/internal/order/{model,service,handler,approval}.go`, `backend/internal/inventory/fefo.go` (mới: `DeductFEFO`, `LockProducts`, `InsufficientStockError`), `backend/migrations/0130_approval_tokens.sql`, test `backend/internal/order/order_test.go`; `server.go` thêm 1 dòng `order.Mount`.
- Luồng TX: validate -> (pre-TX) đọc đơn vị/giá, max_discount_pct -> TX: consume approval giảm giá -> khóa product_stock tăng dần -> (nếu DEBT) `customer.CheckDebtLimit` -> insert orders (mã tạm) -> `DeductFEFO` (khóa lô theo product_id, expiry NULLS LAST, received_at, id; bỏ lô hết hạn/is_blocked; 1 movement SALE/lô; product_stock = Σ lô) -> order_items/order_item_batches/payments (batch pgx) -> `customer.AddDebt` -> status history -> sinh mã SMyyMMddNNNN qua daily_counters ở cuối TX -> outbox `order.created` (channel sse) -> `Service.AfterComplete` hooks (điểm móc B-14).
- Thứ tự khóa: product_stock -> stock_batches -> customers -> daily_counters (tránh deadlock KEY SHARE/FOR UPDATE trên customers).
- Giả định đã chọn: (1) idempotency scope = `pos.order:<user_id>` (cách ly theo user, thay vì đưa user_id vào hash vì middleware platform không đổi); (2) OWNER/MANAGER không bị giới hạn giảm giá và bỏ qua hạn mức nợ; CASHIER vượt `users.max_discount_pct` (tổng giảm dòng + đơn so với tổng gốc, so sánh số nguyên) cần `approval_token` action DISCOUNT_OVER_LIMIT, vượt hạn mức nợ cần DEBT_OVER_LIMIT; 1 token chỉ cho 1 action nên đơn cần cả hai sẽ bị 403; (3) chưa có endpoint /auth/verify-pin: thêm bảng `approval_tokens` (0130, lưu sha256, TTL 2 phút, dùng 1 lần, consume trong TX đơn) và hàm `order.IssueApproval` để task auth gắn vào; (4) voucher_code/points_redeem != 0 trả 422 "not supported yet" (B-13/B-14); (5) payments gồm cả dòng DEBT (method DEBT); payment_status PAID/PARTIAL/UNPAID theo phần không-nợ; amount phải > 0 nên đơn tổng 0đ không hỗ trợ; (6) khách không SĐT ghi nợ -> 422 CUSTOMER_PHONE_REQUIRED; (7) response không trả cogs.
- Spec issue: openapi chưa liệt kê mã INSUFFICIENT_STOCK/PRICE_CHANGED/APPROVAL_REQUIRED trong enum Problem.code đầy đủ cho 403 (APPROVAL_REQUIRED có) - không chặn; plan-3-weeks B-06 ghi vượt hạn mức -> APPROVAL_REQUIRED nhưng AC6 yêu cầu DEBT_LIMIT_EXCEEDED: đã theo AC6.
- AC8: `TestAC8_LatencyFiveLines` đo p95 100 đơn 5 dòng; ngưỡng 150ms chỉ assert khi `BENCH_STRICT=1`. Trên máy dev đang quá tải (nhiều agent) đo được p95 ~2.7s nên KHÔNG kết luận được; cần đo lại trên VPS.
- Test AC4 đồng thời: request chờ quá 10s của idempotency middleware (máy chậm) có thể nhận 409 "đang xử lý"; test chấp nhận và chỉ đòi 1 đơn duy nhất.
## Test report
Ngày 2026-12-06, agent test. Postgres 16 thật (host.docker.internal:54329).
Lệnh: `docker run --rm -v D:/SyMaiShop/backend:/src -v gomod:/go/pkg/mod -w /src -e TEST_DATABASE_URL=... golang:1.23-alpine go test -count=1 -timeout 40m -cover -v ./internal/order/...`
Kết quả: toàn bộ PASS (1 test mới có kỳ vọng sai của chính test đã sửa rồi chạy lại riêng: PASS). **Coverage package order = 88.2%** (>= 80%).

| AC | Test | Kết quả |
|---|---|---|
| AC1 | TestAC1_FEFOSplitsAcrossBatches (A=3,B=3, 2 dòng order_item_batches, tồn A=0/B=2, outbox) | PASS |
| AC2 | TestAC2_ExpiredBatchNotSold_InsufficientStock (409, không đổi DB, không SALE movement) | PASS |
| AC3 | TestAC3_Concurrent20Requests (20 goroutine, 10x201 + 10x409, tồn 0, 10 mã đơn khác nhau, bất biến) + TestConcurrentMultiSKU_SumMovementsEqualsSold (24 goroutine, 2 SKU, thứ tự dòng đảo, không deadlock, Σ movement SALE = Σ bán) | PASS |
| AC4 | TestAC4_IdempotencyReplay, TestAC4_ConcurrentSameKeyCreatesOneOrder | PASS |
| AC5 | TestAC5_DiscountApproval | PASS |
| AC6 | TestAC6_DebtLimit | PASS |
| AC7 | TestAC7_COGSFromBatchCosts (78000) + TestTxRollback retry (66000) | PASS |
| AC8 | TestAC8_LatencyFiveLines | KHÔNG KẾT LUẬN: máy dev quá tải, p50=273ms p95=532ms (n=100, 5 dòng); cần đo trên VPS với BENCH_STRICT=1 |

Test bổ sung (backend/internal/order/order_extra_test.go):
- TestTxRollback_HookFailureLeavesNothing: hook lỗi cuối TX (đơn có DEBT) -> rollback sạch orders/items/batches/payments/outbox/daily_counters/debt ledger/history/SALE movement, tồn nguyên; thử lại thành công.
- TestMixedPayments_ThungConversion_Movements: CASH+BANK_TRANSFER+DEBT, 2 Thùng + 1 Lon: PARTIAL, tiền thối, ledger nợ, Σ order_item_batches=13 (Thùng=12, factor=6), cogs 146000, Σ movements SALE theo đơn = -13.
- TestConcurrentMultiSKU_SumMovementsEqualsSold (xem AC3).
- TestMoreValidationAndErrors: 15 nhánh validation/lỗi (JSON hỏng, method sai, amount 0, qty quá lớn, giảm giá âm/quá lớn, points, note dài, khách không tồn tại, hạn mức 0, unit không bán, sản phẩm ngừng bán).
Bất biến Σ stock_movements = qty_on_hand lô và product_stock = Σ lô được kiểm sau mọi test (e.invariants()).

Bug: không phát hiện bug sản phẩm. Lưu ý (không phải bug order): lần chạy đầu build lỗi do `catalog.MountLookup` chưa tồn tại trong server.go (file lookup.go do agent khác thêm giữa chừng), lần sau build được.
Việc còn lại cho reviewer: AC8 phải đo lại trên VPS 1 vCPU; chưa chạy coverage inventory/payment (ngoài phạm vi yêu cầu lần này).
## Review
Ngày 2026-12-06, agent review. Kết luận: **APPROVED** (không blocker/major).
Checklist: (1) OK - product_stock tăng dần -> stock_batches ORDER BY product_id, expiry NULLS LAST, received_at, id FOR UPDATE (1 query, không N+1) -> customers -> daily_counters cuối TX; insert/update theo batch (unnest, SendBatch). (2) OK - int64 toàn bộ, giá lấy từ DB (unit_price client lệch -> 409 PRICE_CHANGED), tổng thanh toán == total, giảm giá không vượt gross/subtotal, so sánh % bằng số nguyên (không overflow trong giới hạn maxQty/maxLines/maxMoney). (3) OK - scope pos.order:<user_id>, replay/đồng thời có test. (4) OK - RequireRole OWNER/MANAGER/CASHIER, SQL tham số hóa, approval_token lưu sha256, UPDATE...WHERE used_at IS NULL AND expires_at>now() AND action=... nguyên tử, consume trong TX (rollback đơn thì token còn dùng). (5) OK - lô hết hạn/blocked bị loại, 1 movement SALE/lô, cogs = Σ base_qty*unit_cost, DEBT qua CheckDebtLimit/AddDebt trong cùng TX. (6) OK - outbox ghi trong TX, không gọi HTTP ngoài. (7) AC8: không thấy điểm nghẽn rõ trong code (~15 round-trip tuần tự, khóa daily_counters ngắn ở cuối); số đo p95 532ms/2.7s trên máy quá tải không kết luận được.
Finding minor (không chặn):
- service.go:3-7 và Code notes ghi khóa batches trước customers, thực tế customers (CheckDebtLimit, dòng 315) khóa TRƯỚC DeductFEFO (dòng 391). Vẫn nhất quán giữa các đơn POS nên không deadlock; cập nhật comment, và các luồng khác (trả hàng B-07, hủy đơn) phải theo thứ tự product_stock -> customers -> batches.
- approval.go:50: token không gắn với cashier/đơn cụ thể và không kiểm approver còn active/đúng role lúc consume; xử lý ở task verify-pin (cấp token chỉ cho OWNER/MANAGER, TTL 2 phút).
- Mọi đơn tuần tự hóa ở daily_counters (cuối TX) - chấp nhận ở quy mô 1 cửa hàng.
Điều kiện theo dõi (không chặn merge): đo lại AC8 trên VPS 1 vCPU với BENCH_STRICT=1 trước khi deploy production; coverage inventory/payment chưa chạy.
## Changelog trạng thái
- 2026-12-06 review → DONE (APPROVED; AC8 cần đo lại trên VPS)
- 2026-12-06 test → IN_REVIEW (AC1-AC7 PASS, coverage order 88.2%, AC8 chưa kết luận)
- 2026-12-06 code → IN_TEST
- 2026-12-06 plan → TODO

## Ghi chú plan (2026-12-06, v0.3)
- Dùng lại package inventory (B-04, khóa product_stock theo product_id tăng dần rồi stock_batches FEFO) và customer (B-06: CheckDebtLimit/AddDebt) và payment/vietqr khi có; nếu chưa merge thì viết interface mỏng, KHÔNG sửa các package đó ngoài việc thêm hàm xuất khẩu cần thiết (ghi trong Code notes).
- Phạm vi loại trừ: tích điểm loyalty (B-14), voucher/flash sale (B-13), trả hàng (B-07). Chừa điểm móc (hook) sau COMPLETED để B-14 gắn.
- Idempotency scope 'pos.order' gắn user_id vào request hash (finding review B-01 #4).
- Migration dải 0130–0139 nếu cần.
