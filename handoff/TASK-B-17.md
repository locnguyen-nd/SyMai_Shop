# TASK-B-17: In hóa đơn ESC/POS, hàng đợi print_jobs, Print Agent
Status: IN_TEST | Owner: code | Sprint: W2-W3 | Spec version: v0.6.2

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
- Migration `backend/migrations/0200_printing.sql`: 3 enum (tạo trong DO block có kiểm tra tồn tại), `print_agents`, `printers`, `print_jobs`, `CREATE ... IF NOT EXISTS`; chạy lại an toàn (có test). Bổ sung so với schema.sql: unique index `uq_print_agents_token(token_hash)` (tra agent mỗi request) và cột `print_jobs.available_at` (backoff).
- Code: `backend/internal/printing/` (render.go renderer + ESC/POS/PNG/PDF/HTML, data.go nạp đơn + settings, queue.go hàng đợi/máy in/agent, handler.go route). Route gắn trong `internal/platform/server/server.go` (1 dòng) và reaper 10s trong `cmd/symaishop/main.go`.
- Renderer: ảnh xám Roboto Regular/Bold (OFL/Apache, nhúng `printing/fonts`, đủ dấu tiếng Việt, có test glyph), 576/384 chấm, QR (skip2/go-qrcode) Zalo/Messenger lấy từ settings `shop_zalo_url`/`shop_messenger_url`; tên/địa chỉ/SĐT từ `shop_name/address/phone`; điểm đơn/tổng điểm/hạng khi đơn có khách. ESC/POS: ESC @, GS v 0 chia dải 256 hàng, ESC d 4, GS V 66 0; ngưỡng đen gray<160. Thêm PACKING_SLIP (không giá). SHELF_LABEL/DAILY_REPORT: 422 "chưa hỗ trợ" (S-01 sau).
- `GET /orders/{id}/receipt` (OWNER/STAFF). `/print/printers` GET (OWNER/STAFF), POST/PATCH/DELETE/test (OWNER). `/print/agents` POST (token `pa_`+64 hex, lưu sha256); thêm `GET /print/agents` (OWNER; ngoài openapi, để FE chọn agent). `/print/jobs` POST (OWNER/STAFF, Idempotency-Key = `print_jobs.idem_key` UNIQUE, ON CONFLICT trả job cũ, không qua middleware idempotency chung), GET `/{id}`, `/{id}/retry` (FAILED/CANCELLED/PRINTED -> QUEUED, attempts=0; QUEUED/CLAIMED -> 409). `copies` = lặp payload. Chỉ máy NETWORK_AGENT dùng hàng đợi; BLUETOOTH_*/BROWSER tạo job -> 422 (client in trực tiếp bằng `format=escpos`).
- Claim: long-poll 25s (poll DB 700ms), heartbeat last_seen_at, `FOR UPDATE OF j SKIP LOCKED`; Reap mỗi lần claim + goroutine 10s: CLAIMED > 60s -> QUEUED với `available_at` +5s/+15s/+60s theo số lần claim, claim lần 4 lỗi -> FAILED (hiểu "tối đa 3 lần" = 3 lần thử lại sau lần đầu). `agent_online` = agent active và last_seen_at < 2 phút. Báo kết quả lỗi dùng cùng chính sách; kết quả lặp trên job đã kết thúc -> 204.
- Print Agent `backend/cmd/print-agent/` (agent.go, main.go, service_windows.go dùng x/sys/windows/svc, service_other.go): cờ -url/-token/-config hoặc env hoặc config.json cạnh exe; `install|uninstall|start|stop` trên Windows; hướng dẫn `deploy/print-agent/README.md` (Windows service + systemd).
- AC8: `printing.AutoPrintPacking(ctx, tx, orderID)` (idempotent theo uuid v5 máy in+đơn). TODO(B-10): gọi trong transaction chuyển CONFIRMED; hiện test giả lập gọi trực tiếp.
- Dependency mới (pin, Go 1.23): golang.org/x/image v0.23.0, github.com/skip2/go-qrcode v0.0.0-20200617195104-da1b6568686e, golang.org/x/sys v0.30.0.
- Spec issue: openapi thiếu `GET /print/agents`, `ble_name`/`is_active` trong Printer, cột `available_at`; chưa nêu lỗi 422 cho job vào máy Bluetooth.
- Test: `internal/printing` (render + golden sha256 ESC/POS K80/K58 với PNG tham chiếu `testdata/*.png` để mắt thường kiểm tiếng Việt; integration AC1-AC6, 20 claim đồng thời) và `cmd/print-agent` (TCP giả lập). Máy in thật là T-05.

## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 2,5 ngày gồm Print Agent; ưu tiên 3; FE là F-14a/b)
- 2026-12-07 code → IN_TEST
