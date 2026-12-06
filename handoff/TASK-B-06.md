# TASK-B-06: Khách hàng + công nợ
Status: PLANNED | Owner: code | Sprint: W1-W2 | Spec version: v0.3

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
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
