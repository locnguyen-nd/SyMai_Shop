# TASK-B-23: Chụp phiếu NCC → phiếu nhập nháp (OCR bằng model AI giá rẻ/miễn phí)
Status: PLANNED | Owner: code | Sprint: W4-W5 | Spec version: v0.6.3 | Flag: `ocr_receipt` (mặc định tắt)

## Mục tiêu
Chụp 1–5 ảnh phiếu/hóa đơn NCC → đọc dòng hàng → khớp sản phẩm → tạo `goods_receipts` DRAFT để người dùng rà soát (BR-23: không bao giờ tự COMPLETED). Chủ shop đã đồng ý gửi ảnh ra AI ngoài và muốn model giá rẻ/miễn phí (A16, Q14). Chỉ đọc: O-08, BR-23, ADR-14, system-design mục 3.6, A16, schema.sql mục 15 (receipt_scans, receipt_scan_lines, goods_receipts.scan_id), openapi `/inventory/receipt-scans*`, schema `ReceiptScan`, Settings (`ocr_*`).

## Phạm vi file
backend/internal/receiptscan/** (service, worker, matcher, provider), backend/internal/receiptscan/provider/{gemini,anthropic,openai_compat}.go, backend/migrations/0240_receipt_scans.sql (tạo receipt_scans + receipt_scan_lines + cột goods_receipts.scan_id nếu 0220 chưa có; idempotent), test liên quan.

## Acceptance Criteria
- AC1: Provider trừu tượng `Extractor` (`Extract(ctx, images) (ParsedReceipt, error)`); chọn theo `settings.ocr_provider` (gemini | anthropic | openai_compat) + `ocr_model` (+ `ocr_base_url` cho openai_compat); khóa API đọc từ `ocr_api_key`, không log, đọc ra API chỉ `***`. Đổi provider không sửa code nghiệp vụ.
- AC2: Mặc định `gemini` / `gemini-2.5-flash-lite` (bậc miễn phí cho PoC). Ghi rõ trong tài liệu `docs/06-integrations/ocr.md`: bậc miễn phí có thể bị dùng để cải thiện sản phẩm của nhà cung cấp, nên chuyển bậc trả phí hoặc provider khác nếu phiếu NCC có giá nhập nhạy cảm; kèm bảng giá tham khảo ngày 07/12/2026 và ước tính ~0,7–0,9 USD/tháng ở bậc trả phí cho ~900 ảnh/tháng (chưa đo).
- AC3: Đầu ra provider ép theo JSON schema cố định (NCC, dòng: tên, SL, ĐVT, đơn giá, lô, HSD); số tiền VND nguyên; JSON hỏng/thiếu trường → thử lại 1 lần với prompt sửa lỗi, rồi FAILED. Prompt chỉ chứa ảnh phiếu, không kèm dữ liệu khách hay giá bán của shop.
- AC4: `POST /inventory/receipt-scans` (Idempotency-Key, ≤ 5 ảnh đã upload R2) → 202; worker xử lý bất đồng bộ (timeout 60s, retry 2 lần); vượt `ocr_daily_limit` (mặc định 30 ảnh/ngày) → 429; flag tắt → 404.
- AC5: Khớp sản phẩm: mã vạch trước, rồi `pg_trgm` + `v_last_receipt_item` (NCC + tên đã nhập lần trước); điểm ≥ 0,8 → MATCHED, thấp hơn → UNMATCHED (người dùng chọn hoặc "Tạo SP nhanh"); tự điền đơn vị/giá/HSD gợi ý từ lần nhập trước.
- AC6: Tạo `goods_receipts` DRAFT với dòng MATCHED, `scan_id` gắn phiếu; cờ cảnh báo giá lệch > `receipt_price_variance_pct` và SL bất thường; `PATCH /inventory/receipt-scans/{id}/lines/{line_no}` sửa/bỏ dòng và cập nhật phiếu nháp.
- AC7: Xác nhận phiếu đi theo luồng B-04 hiện có (không có đường tắt COMPLETED từ OCR); mọi lần gọi AI ghi bảng/ audit: provider, model, số token (nếu có), thời gian, thành công/lỗi, để theo dõi chi phí; cảnh báo Zalo khi dùng > 80% hạn mức ngày.
- AC8: PoC trước khi bật flag cho nhân viên (TASK-P-02): 10 phiếu thật, tỉ lệ dòng đúng ≥ 85% (tên/SL/giá/HSD); không đạt → để flag tắt, giữ gợi ý nhập O-07.

## Test bắt buộc
Integration Postgres thật với provider giả (httptest) cho AC3–AC7: JSON hỏng, timeout, vượt hạn mức, dòng không khớp, giá lệch; kiểm không bao giờ có phiếu COMPLETED do OCR. Test hợp đồng cho từng provider với response ghi sẵn (không gọi mạng thật trong CI). Chạy thật với API chỉ khi chủ shop cung cấp khóa và ảnh mẫu.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 2 ngày BE + 1 ngày FE; ưu tiên cuối, sau M-02; chủ shop chốt 07/12: đồng ý gửi ảnh ra AI, dùng model giá rẻ/miễn phí)
