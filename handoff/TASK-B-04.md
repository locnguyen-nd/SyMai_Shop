# TASK-B-04: Inventory (phiếu nhập, lô/HSD, cảnh báo)
Status: IN_TEST | Owner: test | Sprint: W1 | Spec version: v0.3

## Mục tiêu
Phiếu nhập (DRAFT → complete) tạo/cộng stock_batches, ghi stock_movements, cập nhật product_stock trong 1 TX; /inventory/batches, /inventory/alerts, /inventory/adjustments (kiểm kê/điều chỉnh theo lô, lý do bắt buộc). Chỉ phần v0.2/v0.3 đã có trong openapi cho các path này; stocktake scan (B-14) KHÔNG nằm trong task.

## Phạm vi file
backend/internal/inventory/**, thêm đăng ký route trong backend/internal/platform/server/server.go (chỉ thêm), migration dải 0100–0199 nếu cần. Không sửa package catalog (đang có thread khác làm song song): với test dùng INSERT trực tiếp products/product_units.

## Acceptance Criteria
- AC1: Given sản phẩm base Lon, unit Thùng factor=6 When nhập 2 Thùng, batch_code B1, HSD 2027-06-01 và complete Then stock_batches B1 qty_on_hand=12, stock_movements RECEIPT +12, product_stock.qty_on_hand += 12, goods_receipt_items.batch_id gán, unit_cost lô = giá nhập thùng / 6 (làm tròn, ghi quyết định).
- AC2: Given lô cùng (product, batch_code, expiry) đã có When nhập tiếp Then cộng dồn vào lô đó (unique), không tạo lô trùng.
- AC3: complete idempotent: gọi lần 2 không cộng lại (409 hoặc trả kết quả cũ, ghi quyết định); phiếu CANCELLED không complete được.
- AC4: track_expiry=true mà thiếu expiry_date → 422; HSD quá khứ → 422 trừ khi role OWNER/MANAGER có cờ cho phép (ghi quyết định).
- AC5: GET /inventory/alerts trả low_stock (available = on_hand − reserved ≤ min_stock) và near_expiry với bucket EXPIRED/LT_90/LT_180 đúng ranh giới ngày.
- AC6: adjustments: complete cần OWNER/MANAGER, thay đổi qty_on_hand về actual_qty, ghi movement ADJUST (delta), cập nhật product_stock; luôn giữ Σ stock_movements = qty_on_hand mỗi lô.
- AC7: Khóa theo thứ tự product_id rồi lô; test đồng thời 2 phiếu nhập cùng lô không mất cập nhật.
- AC8: unit_cost chỉ trả cho OWNER/MANAGER (ẩn với CASHIER) trong /inventory/batches.

## Test bắt buộc
Integration Postgres thật cho AC1–AC8, kiểm tra bất biến Σ movements = qty_on_hand.

## Code notes
Code: `backend/internal/inventory/` (common.go, receipt.go, adjustment.go, query.go, handler.go, inventory_test.go). Route gắn bằng 1 dòng trong `platform/server/server.go`. Không có migration mới (schema v0.3 đủ). Dùng pgx thuần như `platform/auth` (chưa dùng sqlc).

Endpoint: `POST /inventory/receipts`, `POST /inventory/receipts/{id}/complete` (OWNER/MANAGER/WAREHOUSE); `POST /inventory/adjustments` (OWNER/MANAGER/WAREHOUSE, tạo DRAFT); `POST /inventory/adjustments/{id}/complete` (OWNER/MANAGER); `GET /inventory/batches`, `GET /inventory/alerts` (mọi staff, unit_cost chỉ OWNER/MANAGER).

Khóa/TX: mọi ghi kho trong 1 TX: khóa dòng chứng từ -> `product_stock` theo product_id tăng dần (INSERT ON CONFLICT DO NOTHING rồi SELECT FOR UPDATE) -> stock_batches `FOR UPDATE` theo thứ tự item (product_id, expiry NULLS LAST, batch_code/id). Khóa product_stock là điểm tuần tự hóa theo sản phẩm nên 2 phiếu cùng lô không mất cập nhật và không deadlock khi đảo thứ tự SP.

Quyết định:
1. Làm tròn giá vốn: lô mới `unit_cost = round_half_up(qty * giá_nhập_unit / base_qty)` (vd 100.000/6 = 16.667). Cộng vào lô đã có: bình quân gia quyền theo tồn hiện tại, `round_half_up((on_hand*cost_cũ + qty*giá_nhập) / (on_hand + base_qty))`. Giá vốn lô chỉ là số nguyên VND/đơn vị gốc nên sai số tối đa 0,5đ/đơn vị; `goods_receipt_items.unit_cost` và `total_amount` giữ đúng giá nhập, không bị làm tròn.
2. HSD quá khứ: HSD < hôm nay (giờ VN, UTC+7) -> 422; HSD = hôm nay hợp lệ. Cờ `allow_past_expiry: true` trong body create và/hoặc complete chỉ OWNER/MANAGER dùng được (role khác gửi cờ -> 403). Complete kiểm lại HSD (có thể đã qua từ lúc lập DRAFT) nên cần cờ ở cả hai bước nếu HSD đã quá khứ. Điều chỉnh (adjustments) KHÔNG chặn HSD quá khứ (kiểm kê có thể thấy hàng đã hết hạn), chỉ bắt buộc có HSD khi track_expiry.
3. `track_expiry=false`: expiry_date luôn lưu NULL (bỏ giá trị client gửi), batch_code mặc định `NOLOT`. `track_expiry=true` thiếu HSD -> 422.
4. Complete lần 2: phiếu COMPLETED trả 200 + nội dung cũ, không cộng lại (an toàn cho retry/đồng thời, khóa dòng phiếu FOR UPDATE); phiếu CANCELLED -> 409 CONFLICT; không tồn tại -> 404. Áp dụng tương tự cho adjustments.
5. Adjustment: `system_qty` lúc tạo chỉ tham khảo, complete tính lại dưới khóa (`delta = actual_qty - qty_on_hand hiện tại`); delta = 0 không ghi movement. Movement luôn type `ADJUST` (kể cả kind=OPENING). Item không có batch_id: tìm lô theo (product, batch_code, expiry) hoặc tạo lô mới (cần actual_qty > 0; `unit_cost` tùy chọn, mặc định 0). Không cho trùng 1 lô trong 1 phiếu.
6. Cảnh báo: low_stock cộng product_stock mọi kho, `available = on_hand - reserved <= min_stock`, SP is_active (SP chưa có tồn và min_stock=0 cũng vào list, đúng view v_low_stock). near_expiry tính theo ngày VN: EXPIRED (HSD < hôm nay), LT_90 (< hôm nay+90), LT_180 (< hôm nay+180); lô qty=0 bị bỏ; giới hạn 1000 dòng.
7. `GET /inventory/batches` mặc định chỉ lô còn tồn (`include_empty=true` để lấy cả lô hết); tối đa 1000 dòng; không cursor (openapi chưa có).
8. Không bắt Idempotency-Key cho receipts/adjustments (không phải tạo đơn/thanh toán; complete đã idempotent theo trạng thái).
9. `paid_amount` chỉ lưu vào phiếu (0..total), chưa ghi công nợ NCC (thuộc task công nợ NCC).

Spec issue (chuyển plan): openapi v0.3 không có endpoint complete cho adjustments dù mô tả "COMPLETE cần OWNER/MANAGER". Tạm thêm `POST /inventory/adjustments/{id}/complete`; cần bổ sung vào openapi. Ngoài ra openapi chưa có response schema cho receipts/adjustments, endpoint cancel receipt, và field `allow_past_expiry`.
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST (go build/vet/gofmt sạch; 9 integration test inventory PASS)
