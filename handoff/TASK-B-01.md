# TASK-B-01: Skeleton Go backend
Status: PLANNED | Owner: code | Sprint: W1 | Spec version: v0.2

## Mục tiêu
Dựng khung backend theo `docs/02-architecture/system-design.md` mục 2: config, pgx pool, goose migration (schema v0.2), slog, lỗi problem+json, idempotency middleware, auth JWT + RBAC, `/healthz` `/readyz`.

## Phạm vi file
backend/** (go.mod, cmd/symaishop, internal/platform/*, migrations/0001_init.sql), deploy/docker-compose.dev.yml

## Môi trường (không có Go trên máy)
Chạy mọi lệnh Go qua Docker, ví dụ:
`docker run --rm -v D:/SyMaiShop/backend:/src -w /src golang:1.23-alpine go test ./...`
Postgres dev: `docker compose -f deploy/docker-compose.dev.yml up -d` (host 54329, user symai / symai_dev, db symaishop). Test integration nối DB qua biến `TEST_DATABASE_URL`.

## Acceptance Criteria
- AC1: Given DB trống When chạy `symaishop migrate up` Then áp dụng toàn bộ schema v0.2 (nội dung từ docs/03-database/schema.sql); chạy lần 2 không lỗi.
- AC2: Given user đúng When POST /v1/auth/login Then trả access_token JWT 15' + cookie refresh httpOnly; sai mật khẩu → 401 problem+json code UNAUTHORIZED; bcrypt cost 12.
- AC3: Given refresh cookie hợp lệ When POST /v1/auth/refresh Then access token mới; sau /auth/logout refresh bị thu hồi (sessions.revoked_at).
- AC4: Given token CASHIER When gọi endpoint yêu cầu OWNER/MANAGER Then 403 FORBIDDEN; không token → 401.
- AC5: Given cùng Idempotency-Key + body gửi 2 lần When lần 2 Then trả lại response lần 1 (header Idempotent-Replayed: true); khác body cùng key → 409 IDEMPOTENCY_CONFLICT; thiếu header → 422 VALIDATION_ERROR.
- AC6: GET /healthz 200; /readyz 200 chỉ khi ping DB được.
- AC7: Mọi lỗi trả application/problem+json có field `code` theo openapi.
- AC8: Có lệnh seed tạo user OWNER đầu tiên từ biến môi trường (không hardcode mật khẩu).

## Test bắt buộc
Unit: JWT, RBAC middleware, problem+json. Integration (Postgres thật): migrate, login/refresh/logout, idempotency (kể cả 2 request đồng thời cùng key chỉ chạy handler 1 lần).

## Code notes
## Test report
## Review
## Changelog trạng thái
- 2026-12-06 plan → PLANNED
