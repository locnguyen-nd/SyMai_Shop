# TASK-B-17: In hóa đơn ESC/POS, hàng đợi print_jobs, Print Agent
Status: PLANNED | Owner: code | Sprint: W2-W3 | Spec version: v0.6.2

## Mục tiêu
Cho điện thoại in hóa đơn qua máy in mạng (đường chính) và cấp byte ESC/POS cho Bluetooth (Android). Chỉ đọc: business-requirements mục N (N-01..N-08), system-design ADR-12 + mục 3.5, schema.sql mục 14, openapi tag `printing`, docs/05-ui/device-features-review.md mục 2 và TASK-P-01 (PoC) nếu đã có.

## Phạm vi file
backend/migrations/0200_printing.sql, backend/internal/printing/** (renderer, queue, handler), backend/cmd/print-agent/** (Go, 1 file thực thi, service Windows/systemd), test liên quan.

## Acceptance Criteria
- AC1: Migration 0200 tạo `printer_kind`, `print_doc_type`, `print_job_status`, `print_agents`, `printers`, `print_jobs` đúng schema.sql mục 14 (kind gồm BLUETOOTH_RAWBT); idempotent.
- AC2: `GET /orders/{id}/receipt?paper=58|80&format=escpos|png|pdf|html`: render một lần ở server, ESC/POS dạng ảnh raster (576 chấm K80, 384 chấm K58), tiếng Việt đủ dấu, có QR Zalo/Messenger và điểm/hạng nếu có; PNG/PDF dùng cho chia sẻ (iOS).
- AC3: CRUD `/print/printers` (OWNER), `POST /print/printers/{id}/test`, `POST /print/agents` trả token đúng 1 lần (chỉ lưu hash).
- AC4: `POST /print/jobs` + Idempotency-Key: bấm đúp không in 2 bản; `payload` lưu bytea để in lại giống hệt; máy in mặc định khi bỏ `printer_id`.
- AC5: `POST /agent/print/claim` long-poll ≤ 25s, chọn job QUEUED của máy in thuộc agent bằng `FOR UPDATE SKIP LOCKED`, cập nhật `last_seen_at`; token agent chỉ gọi `/agent/print/*`. `POST /agent/print/{id}/result` ok/error.
- AC6: Job CLAIMED quá 60s không có kết quả → về QUEUED (tối đa 3 lần: 5s, 15s, 60s) rồi FAILED; `POST /print/jobs/{id}/retry`; agent offline > 2 phút hiển thị qua `agent_online` của máy in.
- AC7: Print Agent (`cmd/print-agent`): cấu hình URL + token, claim, mở TCP tới `host:port`, ghi payload, báo kết quả, tự chạy lại sau lỗi mạng; cài như service Windows (kèm script/hướng dẫn trong `deploy/print-agent/README.md`).
- AC8: Tự in: máy in có `auto_print` chứa PACKING_SLIP → tự tạo job khi đơn web chuyển CONFIRMED (hook từ B-10; nếu B-10 chưa xong để TODO có test giả lập).

## Test bắt buộc
Integration Postgres thật AC1–AC6 (20 agent claim đồng thời, mỗi job một agent); test agent với máy in giả lập (TCP listener); golden-file cho ESC/POS (so byte); kiểm tra tiếng Việt bằng ảnh PNG đối chiếu. Test máy in thật là T-05 (thiết bị).

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 2,5 ngày gồm Print Agent; ưu tiên 3; FE là F-14a/b)
- AC (v0.6.7): `print_jobs.available_at` (mặc định now()) — claim chỉ lấy job `available_at <= now()`, backoff đặt `available_at` khi lỗi; `print_agents.token_hash` UNIQUE; `GET /print/agents` OWNER-only (không trả token/hash, `online` = last_seen ≤ 60s); chỉ RECEIPT/PACKING_SLIP tạo job, SHELF_LABEL/DAILY_REPORT → 422; máy BLUETOOTH_*/BROWSER không tạo job.
