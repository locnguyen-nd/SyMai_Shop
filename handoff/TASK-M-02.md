# TASK-M-02: Importer KiotViet (upload, validate, dry-run, import, đối soát)
Status: PLANNED | Owner: code | Sprint: W4 | Spec version: v0.6.2

## Mục tiêu
Nạp dữ liệu KiotViet vào hệ mới qua API `/migrate/kiotviet/*` và CLI. Chỉ đọc: docs/07-migration/kiotviet-migration.md (mục 2–4), mapping.yaml (M-01), openapi tag `migration`, schema.sql `migration_runs`, `kv_staging`, O-14 (gom nhóm size), assumptions A7/A17.

## Phạm vi file
backend/migrations/0230_migration_runs.sql, backend/internal/migrate/**, backend/cmd/symaishop (lệnh `migrate kiotviet`), test liên quan.

## Acceptance Criteria
- AC1: Migration 0230 tạo `migration_runs` + index duy nhất cho import thành công (chỉ chạy 1 lần); idempotent.
- AC2: `POST /migrate/kiotviet/uploads` (OWNER, multipart, kind products|stock|customers|suppliers|loyalty|supplier_debt) nạp `kv_staging.*`, giữ nguyên cột, báo thiếu cột; tải lại ghi đè.
- AC3: `validate` xuất `errors.csv`: trùng mã vạch, thiếu quy đổi đơn vị, SĐT sai, HSD trống, nhóm size nghi ngờ; không ghi bảng public.
- AC4: `dry_run` chạy transform + import trong TX rồi ROLLBACK, trả bảng đối soát (số SP, số mã vạch, tổng tồn theo SP, giá trị tồn ≤ 0,5%, tổng nợ khách, tổng điểm, tổng nợ NCC, 50 mã vạch ngẫu nhiên tra đúng) với `ok` từng dòng.
- AC5: `import` chỉ chạy khi dry_run gần nhất đạt, mỗi nhóm dữ liệu 1 TX, idempotent theo `kv_*_id`, lô `KV-OPENING` khi KiotViet không có lô/HSD; chạy lần 2 → 409.
- AC6: Gom hàng nhiều size thành `product_groups` theo mã cha/thuộc tính; trường hợp không chắc để `needs_review` thay vì đoán.
- AC7: KHÔNG chạy import trên dữ liệu thật trong test; dùng bộ fixture giả lập. Import production cần xác nhận của chủ shop (việc không hoàn tác).

## Test bắt buộc
Integration Postgres thật với fixture ~200 SP nhiều đơn vị, lô, khách nợ; kiểm ROLLBACK của dry_run không để lại dòng nào; kiểm đối soát phát hiện lệch cố ý.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 1,5 ngày importer + 1 ngày đối soát; bắt đầu muộn nhất 21/12 để kịp import thử lần 2)
