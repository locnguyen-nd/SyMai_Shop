# TASK-B-34: Driver SePay eInvoice
Status: PLANNED | Owner: code | Sprint: W3 | Spec version: v0.8

## Mục tiêu
Driver SePay eInvoice. Chỉ đọc: einvoice.md mục 3, 5, phụ lục kết quả E-01; developer.sepay.vn (eInvoice API v1).

## Phạm vi file
backend/internal/einvoice/sepay/**, test cờ build `sandbox`.

## Acceptance Criteria
- AC1: Auth `POST /v1/token`, cache + làm mới token; base URL theo `einvoice_env`; timeout 10s, không log token/payload buyer.
- AC2: Create (`/v1/invoices/create`, is_draft boolean thật, `reference_code`, `issued_date` = hiện tại, `invoice_series`=C{YY}) → Issue → Check; map đủ lỗi: 409 EINVOICE_DOCUMENT_EXISTED→coi như đã tạo; QUOTA_HAS_BEEN_USERD_UP/REGISTRATION_*→không retry; 5xx/timeout→retry.
- AC3: Replace/Adjust (`original_invoice_reference_code`), Download PDF/XML, Usage, provider-accounts cho nút 'Kiểm tra kết nối'.
- AC4: Map dòng hàng: line_type 1/2/3/4, quantity ≤ 2 chữ số thập phân, đơn giá/chiết khấu số nguyên đồng, tổng khớp; payment_method TM/CK/TM/CK/KHAC; người mua rỗng → 'Bán cho người tiêu dùng'.
- AC5: Contract test với sandbox thật (chỉ chạy khi có `SEPAY_EINVOICE_SANDBOX_TOKEN`), httptest fixtures cho CI.

## Test bắt buộc
Fixture httptest cho mọi nhánh lỗi AC2; 1 lượt E2E sandbox (create→issue→replace→PDF) có ghi trong báo cáo test.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-11 plan → PLANNED (docs/06-integrations/einvoice.md)
