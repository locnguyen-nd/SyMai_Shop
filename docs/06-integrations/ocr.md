# OCR phiếu NCC bằng model AI giá rẻ/miễn phí (v0.6.3)

Chủ shop đồng ý gửi ảnh phiếu NCC ra dịch vụ AI ngoài (Q14, 07/12/2026) và muốn model giá rẻ hoặc miễn phí. Luôn ra phiếu nhập DRAFT (BR-23).

## Provider (đổi được trong Cài đặt, không đổi code nghiệp vụ)
| `ocr_provider` | Model gợi ý | Giá tham khảo (07/12/2026, kiểm lại khi triển khai) | Ghi chú |
|---|---|---|---|
| `gemini` (mặc định PoC) | `gemini-2.5-flash-lite` | Bậc miễn phí: 0đ. Trả phí: $0,10/triệu token vào, $0,40/triệu token ra | Bậc miễn phí: Google dùng nội dung để cải thiện sản phẩm, có giới hạn tốc độ |
| `anthropic` | `claude-haiku-5-5` | $0,10 vào, $0,50 ra mỗi triệu token (prompt dưới 100K token; trên 100K giá nhân 5) | Chưa xác nhận nguồn có nói rõ hỗ trợ ảnh; kiểm trong PoC |
| `openai_compat` | tùy `ocr_base_url` | tùy nhà cung cấp | Dùng cho dịch vụ rẻ/miễn phí khác theo chuẩn OpenAI |

Nguồn: ai.google.dev/gemini-api/docs/pricing; apidog.com/blog/claude-haiku-5-5-pricing.

## Ước tính chi phí (chưa đo)
~30 ảnh/ngày × 30 ngày = 900 ảnh/tháng; ~1,5K token vào + ~1,5K token ra mỗi ảnh ⇒ ≈ 1,35M token vào + 1,35M token ra ⇒ khoảng 0,7–0,9 USD/tháng (~20.000đ) ở bậc trả phí; 0đ ở bậc miễn phí. PoC đo token thật rồi cập nhật.

## Quyền riêng tư
Ảnh phiếu có giá nhập NCC. Bậc miễn phí của Gemini có thể dùng dữ liệu để cải thiện sản phẩm; nếu chủ shop không chấp nhận điều đó cho giá nhập thì đổi sang bậc trả phí hoặc provider khác. Prompt chỉ chứa ảnh phiếu, không kèm dữ liệu khách/giá bán.

## Cấu hình
`settings`: `ocr_provider`, `ocr_model`, `ocr_base_url` (openai_compat), `ocr_api_key` (bí mật, đọc trả `***`), `ocr_daily_limit` (mặc định 30), `receipt_price_variance_pct` (10). Feature flag `ocr_receipt` mặc định tắt cho đến khi PoC TASK-P-02 đạt ≥ 85% dòng đúng.
