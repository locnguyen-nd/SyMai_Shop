# TASK-B-28: Hợp đồng API v0.6.1/0.6.2 (approval_tokens, VietQR ref, settings PUT, meta.lines)
Status: PLANNED | Owner: code | Sprint: W2 | Spec version: v0.6.2

## Mục tiêu
Đưa backend khớp các quyết định đã ghi trong STATUS-backend.md (mục "QUYẾT ĐỊNH spec openapi 0.6.1") để thread giao diện bỏ mock. Chỉ đọc: openapi `/auth/verify-pin`, `/pos/vietqr`, `/pos/orders`, `/settings/{key}`, schemas `ApprovalAction`, `ProblemLine`, `Problem.meta`; schema.sql mục 17.

## Phạm vi file
backend/migrations/0181_contract_v061.sql, backend/internal/order/**, backend/internal/platform/auth/pin.go, backend/internal/payment/**, backend/internal/platform/settings/** (hoặc package đang giữ settings), test liên quan.

## Acceptance Criteria
- AC1: Migration 0181 idempotent: `approval_tokens.action` thêm `BELOW_COST`, `RETURN_OVER_WINDOW`; thêm cột `requested_by`, `reason`; tạo `order_refs` (schema.sql mục 17). Chạy lại không lỗi.
- AC2: `POST /auth/verify-pin` nhận action mới; BELOW_COST/RETURN_OVER_WINDOW thiếu `reason` → 422; trả `approval_token`, `action`, `expires_at`, `approver{id,full_name}`; PIN sai tính vào bộ đếm người đang đăng nhập, 5 lần → 423 `LOCKED`; token chỉ dùng đúng action của nó.
- AC3: `POST /pos/vietqr` bỏ trống `ref` → cấp mã đơn BR-08 từ `daily_counters` scope `order`, ghi `order_refs` (hạn 30'), trả `ref`+`expires_at`; gọi lại cùng `ref` với `amount` mới → QR mới, ref giữ nguyên; ref của người khác/đã dùng/hết hạn → 409 `CONFLICT`.
- AC4: `POST /pos/orders` nhận `order_ref` → `orders.code = ref`, đánh dấu `used_order_id`; nếu đã có `bank_transactions` chưa gán chứa ref và đúng số tiền → tự khớp (không còn trong hàng đợi CK chưa gán). Nhận `approval_tokens[]` (mảng, tối đa 5); `approval_token` đơn giữ tương thích.
- AC5: 409 PRICE_CHANGED / INSUFFICIENT_STOCK / OUT_OF_STOCK và 403 APPROVAL_REQUIRED trả `meta.lines[]` (ProblemLine) cho MỌI dòng lỗi, không chỉ dòng đầu; không bao giờ có giá vốn trong body.
- AC6: `GET/PUT /settings/{key}`: `value` JSON bất kỳ đúng kiểu của khóa; khóa lạ 404, sai kiểu 422; khóa ngân hàng dạng `bank.bin`, `bank.account_no`, `bank.account_name` (di chuyển khóa cũ nếu đang khác); giá trị bí mật đọc trả `***`; ghi audit.

## Test bắt buộc
Integration Postgres thật AC1–AC6 gồm: 2 dòng lỗi cùng lúc trả đủ 2 trong meta.lines; ref cấp song song 20 request không trùng mã; không để lại thay đổi DB khi 403/409.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 1,5 ngày; ưu tiên 1, chặn thread giao diện)
