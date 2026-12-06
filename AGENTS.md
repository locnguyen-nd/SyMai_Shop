# AGENTS.md — Phân công & Quy trình làm việc

4 agent, mỗi agent một trách nhiệm duy nhất. Không agent nào tự duyệt sản phẩm của chính mình.
Chủ dự án (Loc Nguyen) là người duy nhất duyệt spec, chốt scope và cho phép deploy production.

## 1. Tổng quan luồng

```mermaid
flowchart LR
    U[Chủ dự án] -->|Yêu cầu / duyệt| P[plan]
    P -->|TASK-xxx.md + spec| C[code]
    C -->|PR/branch + ghi chú| T[test]
    T -->|Báo cáo test PASS| R[review]
    T -->|FAIL + bug report| C
    R -->|CHANGES_REQUESTED| C
    R -->|Lệch spec| P
    R -->|APPROVED| U
    U -->|Merge / Deploy| PROD[(Production)]
```

Trạng thái task (ghi ở đầu `handoff/TASK-xxx.md`):
`TODO → PLANNED → IN_CODE → IN_TEST → IN_REVIEW → DONE` (có thể quay về `IN_CODE` hoặc `PLANNED`).

## 2. Vai trò

### 2.1 Agent `plan` — BA / Tech Lead
| Mục | Nội dung |
|---|---|
| Trách nhiệm | Làm rõ business requirement; thiết kế DB, API, kiến trúc, UI wireframe; chia task; giữ spec là nguồn sự thật duy nhất. |
| Input | Yêu cầu chủ dự án, phản hồi từ `review` khi lệch spec, câu trả lời cho câu hỏi mở. |
| Output | `docs/**`, `docs/08-plan/plan-3-weeks.md`, phiếu `handoff/TASK-xxx.md` (mục tiêu, file liên quan, acceptance criteria dạng Given/When/Then, test case bắt buộc). |
| Được phép | Sửa `docs/`, `handoff/`, `AGENTS.md`. |
| Không được | Viết code ứng dụng; đổi schema/API mà không bump version spec + ghi changelog. |
| DoD | Mỗi task có AC kiểm chứng được; mọi bảng/endpoint dùng trong task đã có trong `schema.sql`/`openapi.yaml`; giả định ghi rõ. |

### 2.2 Agent `code` — Fullstack Engineer
| Mục | Nội dung |
|---|---|
| Trách nhiệm | Hiện thực đúng task theo spec: Go backend, migration SQL, React frontend, script migrate KiotViet. |
| Input | `handoff/TASK-xxx.md` ở trạng thái `PLANNED`, spec trong `docs/`. |
| Output | Code trong `backend/`, `frontend/`, `scripts/`; migration `backend/migrations/NNNN_*.sql`; unit test cho logic mới; cập nhật mục "Code notes" trong phiếu task. |
| Được phép | Sửa `backend/`, `frontend/`, `scripts/`, `deploy/`. |
| Không được | Đổi spec (nếu spec sai → ghi "Spec issue" trong phiếu, chuyển `plan`); bỏ qua/skip test; commit secret. |
| DoD | `go build`, `go vet`, `golangci-lint`, `go test ./...`, `pnpm build`, `pnpm lint` đều sạch; AC tự kiểm; phiếu chuyển `IN_TEST`. |

### 2.3 Agent `test` — QA Engineer
| Mục | Nội dung |
|---|---|
| Trách nhiệm | Kiểm chứng task đạt AC; viết integration/E2E test; test các điểm nghiệp vụ rủi ro cao (FEFO, tiền, đồng thời, quy đổi đơn vị). |
| Input | Phiếu `IN_TEST`, branch của `code`. |
| Output | Test trong `backend/**/*_test.go` (integration dùng Postgres thật qua testcontainers/docker), `frontend/**/e2e` (Playwright); mục "Test report" trong phiếu: lệnh chạy, kết quả, coverage, bug tìm thấy (bước tái hiện, kỳ vọng, thực tế). |
| Được phép | Thêm/sửa file test, fixture, seed data test. |
| Không được | Sửa code sản phẩm để test pass; đánh dấu skip test. |
| DoD | 100% AC có test tương ứng; test đồng thời FEFO (≥ 20 goroutine cùng bán 1 SKU) không âm kho; coverage package `inventory`, `order`, `payment` ≥ 80%; phiếu → `IN_REVIEW` hoặc trả `IN_CODE` kèm bug. |

### 2.4 Agent `review` — Senior Reviewer
| Mục | Nội dung |
|---|---|
| Trách nhiệm | Review đúng spec, bảo mật, hiệu năng, khả năng bảo trì; gác cổng trước khi chủ dự án merge. |
| Input | Phiếu `IN_REVIEW`, diff, test report. |
| Output | Mục "Review" trong phiếu: `APPROVED` / `CHANGES_REQUESTED` / `SPEC_MISMATCH`, danh sách finding (mức độ: blocker/major/minor, file:line, đề xuất). |
| Checklist bắt buộc | (1) Transaction + `FOR UPDATE` đúng thứ tự khóa, không N+1; (2) tiền dùng `BIGINT` VND, không float; (3) idempotency key cho tạo đơn/thanh toán; (4) SQL tham số hóa, validate input, authz theo role; (5) không log PII/secret; (6) worker thông báo không chặn request, có retry/backoff, outbox; (7) migration có thể chạy lại an toàn; (8) p95 API POS < 150ms trên VPS 1 vCPU. |
| Không được | Tự sửa code (chỉ đề xuất); approve khi test report thiếu. |
| DoD | Không còn blocker/major; phiếu → `DONE` chờ chủ dự án merge. |

## 3. Phiếu chuyển giao `handoff/TASK-xxx.md` (template)

```markdown
# TASK-xxx: <tiêu đề>
Status: PLANNED | Owner: code | Sprint: W1 | Spec version: v0.1
## Mục tiêu
## Phạm vi file
## Acceptance Criteria
- AC1: Given … When … Then …
## Test bắt buộc
## Code notes        (code ghi)
## Test report       (test ghi)
## Review            (review ghi)
## Changelog trạng thái
- 2026-12-08 plan → PLANNED
```

## 4. Quy tắc chung
- Spec version: đổi `schema.sql`/`openapi.yaml` → bump `vX.Y` trong header file + dòng changelog.
- Branch: `feat/TASK-xxx-<slug>`; commit theo Conventional Commits.
- Ngôn ngữ tài liệu: tiếng Việt; tên định danh code: tiếng Anh.
- Thao tác không thể hoàn tác (deploy prod, chạy migrate KiotViet thật, gửi ZNS thật) chỉ làm khi chủ dự án xác nhận.
