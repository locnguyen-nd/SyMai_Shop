# TASK-B-06: Khách hàng + công nợ
Status: IN_TEST | Owner: code | Sprint: W1-W2 | Spec version: v0.3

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
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST
