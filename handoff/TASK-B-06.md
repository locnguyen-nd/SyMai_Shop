# TASK-B-06: Khách hàng + công nợ
Status: DONE | Owner: code | Sprint: W1-W2 | Spec version: v0.3

## Mục tiêu
Hiện thực /customers (GET tìm theo SĐT/tên không dấu, POST), /customers/{id}/debt (số dư + sổ ledger phân trang), /customers/{id}/debt-payments (thu nợ CASH/BANK_TRANSFER, in phiếu thu là việc FE), theo openapi.yaml v0.3 và BR-06, E-01..E-03.

## Phạm vi file
backend/internal/customer/**, 1 dòng đăng ký route trong server.go, migration số 0110–0119 nếu cần.

## Acceptance Criteria
- AC1: SĐT chuẩn hóa về 84xxxxxxxxx (nhận 0xxx, +84xxx, có khoảng trắng/dấu chấm); SĐT trùng → 409 PHONE_EXISTS; SĐT sai → 422.
- AC2: Số dư = Σ customer_debt_ledger.amount (v_customer_debt); không có API ghi đè số dư.
- AC3: Thu nợ tạo payments (order_id NULL) + ledger PAYMENT âm trong 1 TX, Idempotency-Key bắt buộc; amount > số dư → 409 AMOUNT_EXCEEDS_DEBT; amount ≤ 0 → 422.
- AC4: Hàm dùng chung cho B-05: `CheckDebtLimit(ctx, tx, customerID, add)` khóa hàng customer FOR UPDATE, tính số dư + add > debt_limit → lỗi DEBT_LIMIT_EXCEEDED (kiểu sentinel để B-05 map 403); khách không có SĐT không được ghi nợ (BR-06). `AddDebt(tx, ...)` ghi ledger SALE_ON_CREDIT.
- AC5: Đặt debt_limit chỉ OWNER/MANAGER; CASHIER xem/tạo khách, thu nợ được.
- AC6: Thu nợ 2 request đồng thời cùng tổng > số dư: chỉ đủ phần không vượt (không âm nợ).

## Test bắt buộc
Integration Postgres thật cho AC1–AC6.

## Code notes
- Package `backend/internal/customer` (service.go, handler.go, customer_test.go); route: 1 dòng `customer.Mount(v1, customer.NewService(d.Pool), d.Tokens, d.Idempotency)` trong server.go. Không cần migration mới.
- Endpoint: `GET/POST /v1/customers`, `GET /v1/customers/{id}/debt?limit&before_id` (phân trang keyset theo id giảm dần, trả `next_before_id`), `POST /v1/customers/{id}/debt-payments` (scope idempotency `payment`, 201). Quyền: OWNER/MANAGER/CASHIER; WAREHOUSE 403. `GET /customers` hỗ trợ thêm `limit`, `offset`. Tìm kiếm dùng `search_text` (unaccent) + chuyển token `0xxx`/`+84xxx` sang `84xxx`.
- SĐT chuẩn hóa `84[35789]xxxxxxxx` (`customer.NormalizePhone`); trùng -> 409 PHONE_EXISTS (bắt unique violation, an toàn đồng thời); sai -> 422. Mã khách tự sinh `KH` + id 6 chữ số.
- `debt_limit` khi tạo khách: khác 0 chỉ OWNER/MANAGER (CASHIER -> 403).
- Hàm dùng chung B-05: `customer.CheckDebtLimit(ctx, tx pgx.Tx, customerID, add)` (khóa customers FOR UPDATE, giữ đến hết TX; trả `ErrNoPhone`, `ErrDebtLimitExceeded`, `ErrCustomerNotFound` — dùng `errors.Is`) và `customer.AddDebt(ctx, tx, customerID, orderID, amount, createdBy, note)` ghi ledger SALE_ON_CREDIT. B-05 tự map lỗi (403 DEBT_LIMIT_EXCEEDED; MANAGER override thì bỏ qua gọi CheckDebtLimit nhưng vẫn phải kiểm ErrNoPhone/khóa hàng khách). Hạn mức 0 = không cho nợ.
- Thu nợ: khóa customer FOR UPDATE -> tính số dư từ ledger -> amount > số dư -> 409 AMOUNT_EXCEEDS_DEBT; ghi `payments` (order_id NULL, shift_id = ca đang mở của thu ngân nếu có) + ledger PAYMENT âm cùng TX. Phản hồi: payment_id, ledger_id, balance_after...
- Spec issue 1: openapi ghi `422 AMOUNT_EXCEEDS_DEBT` cho debt-payments, phiếu AC3 ghi 409; đã làm theo AC (409). Cần plan đồng bộ openapi.
- Spec issue 2: openapi chưa có endpoint sửa `debt_limit` sau khi tạo (AC5 "chỉ OWNER/MANAGER đặt"); mới áp dụng ở POST. Đề nghị plan thêm `PATCH /customers/{id}`.
- Spec issue 3: openapi debt response chưa có phân trang; thêm `next_before_id` (tương thích ngược).
- Test: 1 test top-level `TestCustomer` (subtest dùng chung 1 DB vì tạo DB test chậm khi máy tải) + `TestNormalizePhone`.
## Test report
Lệnh: `docker run --rm -v D:/SyMaiShop/backend:/src -v gomod:/go/pkg/mod -w /src -e TEST_DATABASE_URL=... golang:1.23-alpine go test -count=1 -timeout 40m -cover ./internal/catalog/... ./internal/customer/...` (Postgres 16 thật, DB tạo từ database mẫu; không lỗi do testutil/db.go).
Kết quả: PASS toàn bộ, coverage customer 86.1%. Test thêm: `backend/internal/customer/customer_extra_test.go`.
Map AC -> test:
- AC1: TestNormalizePhone, TestCustomer/CreateAndPhone (trùng 3 dạng -> 409 PHONE_EXISTS, sai -> 422), TestCustomerPhoneFormatsAPI (0xxx, +84, 84 cách, dấu chấm/gạch; sai -> 422)
- AC2: TestCustomer/DebtLedgerAndLimit (số dư = Σ ledger, phân trang), PayDebt (không có API ghi đè số dư)
- AC3: TestCustomer/PayDebt (thiếu Idempotency-Key 422, amount<=0 422, vượt nợ 409 AMOUNT_EXCEEDS_DEBT, payments order_id NULL + ledger, replay cùng key không ghi lại); TestCustomerPayIdempotentConcurrent (8 request đồng thời cùng key -> trừ 1 lần)
- AC4: TestCustomer/DebtLedgerAndLimit, ConcurrentDebtLimit (8 goroutine, đúng 3 thành công, ErrNoPhone, ErrCustomerNotFound, hạn mức 0)
- AC5: TestCustomer/DebtLimitPermission, TestCustomerWarehouseForbidden (WAREHOUSE 403, anon 401 mọi endpoint)
- AC6: TestCustomer/PayDebtConcurrent (10x30.000 trên nợ 100.000 -> đúng 3 thành công, dư 10.000)
Ghi chú: case SĐT có ngoặc "(+84) ..." bị 422 - ngoài phạm vi AC (chỉ khoảng trắng/dấu chấm), không coi là bug; đã đổi test sang "+84-912-345-675".
Bug: không có. Spec issue (409 vs 422 AMOUNT_EXCEEDS_DEBT, thiếu PATCH debt_limit, next_before_id) chuyển plan.
## Review
Kết luận: APPROVED (không blocker/major). Test report đủ, mọi AC có test, gồm đồng thời (AC6, 8 goroutine limit, 8 request cùng idempotency key).
Checklist: (1) mỗi thao tác chỉ khóa 1 khách FOR UPDATE rồi mới SUM ledger (service.go:341-351), không N+1; order.service.go:315 gọi CheckDebtLimit trong TX B-05 và AddDebt:473 cùng TX, đúng; (2) BIGINT, trần 100 tỷ; (3) debt-payments qua idempotency scope "payment", hash gồm method+path+body, thiếu key 422; (4) SQL tham số hóa, LIKE escape, authz OWNER/MANAGER/CASHIER, WAREHOUSE 403, debt_limit khác 0 chỉ OWNER/MANAGER (service.go:183); (5) không có log trong package, thông báo lỗi không chứa SĐT (trừ phản hồi cho chính client); (7) không migration.
Đã kiểm: chuẩn hóa SĐT 84[35789]xxxxxxxx; trùng bắt 23505 customers_phone_key -> 409 PHONE_EXISTS an toàn race; số dư = SUM ledger, không có API ghi đè; thu nợ amount > số dư -> 409 và ledger PAYMENT âm cùng TX payments; không âm nợ nhờ khóa trước khi đọc số dư (READ COMMITTED vẫn đúng vì khóa trước, snapshot sau).
Finding:
- minor service.go:341: bất biến "không âm nợ" chỉ đúng nếu mọi writer ledger khác (RETURN, ADJUST, OPENING ở task sau) cũng khóa hàng customers FOR UPDATE trước khi ghi. Đề xuất ghi vào quy ước và review khi các task đó vào.
- minor service.go:126-127: total_spent là subquery tương quan theo từng dòng (tối đa 200 dòng/trang) trên orders; cần index orders(customer_id, status) khi dữ liệu lớn; theo dõi p95 với 50k khách.
- minor service.go:230-236: tìm kiếm SĐT chuẩn hóa 0xxx/+84 nhưng không bỏ dấu chấm/khoảng trắng bên trong token (vd "0912.345"). Đề xuất dùng NormalizePhone từng phần hoặc bỏ ký tự phân cách.
- minor handler.go:74: GET /customers phân trang OFFSET (tối đa 1.000.000), chấp nhận cho MVP; khuyến nghị keyset khi lớn.
- phụ thuộc: handler.go:21 và service.go:214 cứng OWNER/MANAGER/CASHIER; spec v0.5 đổi sang OWNER/STAFF thì CanSetDebtLimit và nhóm role phải sửa theo, phân biệt "debt_limit chỉ OWNER" cần plan quyết định.
- SPEC: lệch 409 vs 422 AMOUNT_EXCEEDS_DEBT (openapi.yaml:1020, 1414), thiếu PATCH /customers/{id} để sửa debt_limit (AC5 mới đủ ở POST), next_before_id chưa có trong openapi. Làm theo AC của phiếu nên không chặn merge; plan cần đồng bộ openapi (gửi plan).
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST
- 2026-12-06 test → IN_REVIEW (customer PASS, cover 86.1%)
- 2026-12-06 review → DONE (APPROVED, chờ chủ dự án merge; spec issue chuyển plan)
