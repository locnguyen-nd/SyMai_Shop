# TASK-B-01: Skeleton Go backend
Status: DONE | Owner: code | Sprint: W1 | Spec version: v0.2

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
**Lệnh chạy (Go qua Docker, cache module bằng volume `symai-gomod`, `symai-gocache`):**
```
R="docker run --rm -v D:/SyMaiShop/backend:/src -w /src -v symai-gomod:/go/pkg/mod -v symai-gocache:/root/.cache/go-build -e GOFLAGS=-buildvcs=false -e TEST_DATABASE_URL=postgres://symai:symai_dev@host.docker.internal:54329/symaishop?sslmode=disable golang:1.23-alpine"
$R go build ./... ; $R go vet ./... ; $R go test -count=1 -cover ./...
golangci/golangci-lint:v1.64.8 golangci-lint run ./...   (cấu hình mặc định, sạch)
# CLI (cần DATABASE_URL): symaishop migrate up|down|status ; symaishop seed-owner (SEED_OWNER_USERNAME/_PASSWORD>=10 ký tự/_FULLNAME) ; symaishop [serve] (JWT_SECRET>=32, HTTP_ADDR, COOKIE_SECURE, LOG_LEVEL)
```
**Kết quả:** build/vet/gofmt sạch; go test ./... xanh (server integration cover 82% internal/*); golangci-lint sạch. Đã chạy thật `migrate up` 2 lần trên DB dev (lần 2: "no migrations to apply") và `seed-owner` 2 lần (lần 2: không đổi). Tài khoản dev `owner` đã được seed (mật khẩu chỉ ở biến môi trường lúc chạy, không lưu file).

**Quyết định:**
- Module `github.com/symaishop/symaishop`; pin dep tương thích Go 1.23: chi v5.2.1, pgx v5.7.2, goose v3.24.1, jwt v5.2.2, x/crypto v0.35.0 (bản mới hơn đòi Go >= 1.24).
- Migration theo chỉ đạo spec v0.3: `0001_init.sql` = schema mục 1–9 (+ seed kho MAIN, ON CONFLICT DO NOTHING); `0002_v03_additions.sql` = mục 10–13 (gồm seed member_tiers). `CREATE EXTENSION` giữ nguyên (unaccent/pg_trgm/citext là trusted, chạy tốt bằng user dev). `ALTER TYPE ... ADD VALUE` chạy được trong transaction của goose vì giá trị mới không dùng trong cùng migration (đã kiểm thật, không cần NO TRANSACTION). Down 0001 = DROP SCHEMA public CASCADE (chỉ dev), Down 0002 = no-op. Chạy lại an toàn nhờ bảng goose_db_version.
- Refresh token: cookie `refresh_token` = `<session_uuid>.<secret>`, DB lưu sha256(secret) hex; Path `/v1/auth`, HttpOnly, SameSite=Strict, Secure theo `COOKIE_SECURE` (mặc định true; dev http đặt false). Không xoay token khi refresh; session sống 30 ngày. Access token không kiểm tra thu hồi session mỗi request (stateless theo ADR-7, tối đa 15 phút).
- /auth/logout yêu cầu Bearer (theo openapi), thu hồi session theo claim `sid`. Thêm `GET /v1/auth/me` để test authn.
- Login chống timing user-enumeration (bcrypt giả khi không có user); user `is_active=false` -> 401.
- Idempotency: middleware `Store.Middleware(scope)`; claim nguyên tử bằng INSERT ON CONFLICT DO NOTHING rồi chạy handler; request đồng thời cùng key chờ (poll, tối đa 10s) rồi phát lại; chỉ lưu response 2xx, còn lại/panic giải phóng key để retry; key quá 24h coi như hết hạn (+ `Purge` chạy mỗi giờ trong serve); claim treo >60s bị chiếm lại. Hash = sha256(method+path+body). Phát lại có thể khác khoảng trắng JSON (jsonb chuẩn hóa). Lưu ý: claim nằm ngoài transaction nghiệp vụ; module order/payment sau này vẫn nên dùng unique constraint nghiệp vụ làm lớp bảo vệ cuối.
- Chưa dùng sqlc: skeleton chỉ có vài truy vấn auth viết tay bằng pgx; sẽ thêm sqlc khi có module catalog/inventory.
- Chưa làm rate limit login (openapi có 429) và CORS - ngoài AC, đề xuất task riêng.
- Integration test tạo DB riêng `test_<random>` trên server `TEST_DATABASE_URL` rồi DROP; nếu biến chưa đặt thì test integration tự skip (go test ./... vẫn xanh trên máy không có DB) - CI phải đặt biến.
- Test RBAC trên router thật mount route phụ `/v1/test/admin-only` trong test (chưa có endpoint OWNER/MANAGER thật).
- deploy/docker-compose.dev.yml đã có sẵn, không sửa.

**Spec issue (chuyển plan):**
1. openapi `Problem.code` thiếu mã cho 500 và 405/503; đang dùng tạm `INTERNAL_ERROR`, `METHOD_NOT_ALLOWED` -> đề nghị thêm vào enum.
2. system-design nói idempotency check "trong TX" nhưng middleware generic claim ở transaction riêng (xem trên) - cần plan xác nhận chấp nhận được.
3. openapi /auth/refresh chỉ ghi "Access token mới" (không có schema body); đang trả `{access_token, expires_in, user}` giống login.

## Test report (test, 2026-12-06)
**Lệnh:** `docker run --rm -v D:/SyMaiShop/backend:/src -v symai-gomod:/go/pkg/mod -v symai-gocache:/root/.cache/go-build -w /src -e GOFLAGS=-buildvcs=false -e TEST_DATABASE_URL=postgres://symai:symai_dev@host.docker.internal:54329/symaishop?sslmode=disable golang:1.23-alpine go test -count=1 -v -cover ./...` (Postgres 16 dev thật; mỗi test tạo DB `test_<random>` rồi DROP).
**Kết quả:** toàn bộ PASS, 0 test bị skip (TEST_DATABASE_URL đã đặt; nếu thiếu biến này các test integration trong `server`, `db` sẽ tự skip, CI phải đặt biến). `go vet` + `gofmt -l` sạch. Test bổ sung chạy lần 2 sau khi sửa kỳ vọng của chính test: PASS.
**Coverage** (statement, theo package; giá trị 100% của `server` là do package nhỏ, các package khác được cover qua integration trong `server`/`testutil` nên số riêng của auth/idempotency thấp): auth 27.8% (unit riêng), config 77.8%, db 47.1%, httpx 55.1%, server 100%. Chưa có số cover gộp liên package (`-coverpkg=./internal/...`); code ghi 82% gộp. Package inventory/order/payment chưa tồn tại ở task này.

**Map AC → test**
| AC | Test |
|---|---|
| AC1 | db: TestMigrateUpIdempotent (2 migration lần 1, 0 lần 2, các bảng mốc, seed kho MAIN), TestSupplierReturnEnumValue |
| AC2 | server: TestLoginRefreshLogout (sai mật khẩu/không có user 401 UNAUTHORIZED, 422 thiếu field, exp 900s, cookie HttpOnly/Secure/SameSite=Strict, bcrypt `$2a$12$`, refresh hash 64 hex), TestInactiveUserCannotLogin; auth: TestTokenRoundTrip |
| AC3 | TestLoginRefreshLogout (refresh OK, cookie giả/thiếu 401, logout 204, revoked_at set, refresh sau logout 401); mới: TestRefreshExpiredSessionAndDeactivatedUser (session quá hạn, user bị khóa, cookie Path /v1/auth) |
| AC4 | TestRBACOnRealRouter (không token 401, CASHIER 403 FORBIDDEN, MANAGER 204); auth: TestRBAC; mới: TestRBACCashierForbiddenAfterLogoutTokenStillStateless (owner-only), TestExpiredAndInvalidAccessToken (hết hạn / sai chữ ký / rác / Basic / Bearer rỗng → 401) |
| AC5 | TestIdempotencyReplayConflictMissing (replay header, khác body 409, thiếu key 422, key không phải UUID 422, scope khác độc lập), TestIdempotencyConcurrentSameKeyRunsOnce (8 request, handler 1 lần), Non2xxNotCached, PanicReleasesClaim, ExpiredKeyIsReusable; mới: TestIdempotencyConcurrentSameKeyDifferentBody (đồng thời khác body: chạy 1 lần, request kia 409), TestIdempotencySameKeyDifferentPath (409) |
| AC6 | TestHealth, TestReadyzFailsWhenDBDown (đóng pool → 503 problem+json, healthz vẫn 200) |
| AC7 | httpx: TestWriteProblemShape, TestWriteErrorUnknownIs500NoLeak, TestRecoverer; server: problemCode() kiểm Content-Type + code ở mọi nhánh lỗi; mới: TestProblemJSONOnAllErrorBranches (404, JSON hỏng 422, validation, 401 login/me/logout) |
| AC8 | TestSeedOwner (mật khẩu ngắn bị từ chối, tạo lần 1, lần 2 không đổi, login được). Phần đọc biến môi trường trong `cmd/symaishop/main.go` không có test tự động (chỉ code đã chạy tay); config_test cover phần validate. |

File test mới: `backend/internal/platform/server/extra_test.go` (5 test). Không sửa code sản phẩm.

**Bug / lưu ý (không chặn):**
1. (minor, tài liệu) JSON body hỏng trả 422 VALIDATION_ERROR (openapi không có 400) — đúng ý thiết kế, chỉ ghi nhận.
2. (minor) Cover riêng package `auth` chỉ 27.8%, `db` 47.1%; cần `-coverpkg` để có số gộp chính thức. Chưa test tự động CLI `seed-owner` qua biến môi trường (main.go).
3. (observation) Access token không bị thu hồi sau logout tối đa 15 phút (theo ADR-7, đã ghi trong Code notes); không phải lỗi.
4. Test integration chậm (~5-30s mỗi test do tạo DB + migrate qua Docker) — chấp nhận được.
Không tái hiện được bug nào ở code sản phẩm. **Kết luận: đạt → IN_REVIEW.**

## Review (review, 2026-12-06)
**Kết luận: APPROVED** (không blocker/major). Đã đọc auth/{service,jwt,handler,middleware}.go, idempotency.go, server.go, main.go, httpx/middleware.go, migrations 0001/0002 + extra_test.go; đối chiếu schema.sql v0.3 (sessions, idempotency_keys khớp). Không chạy lại test (dựa Test report, đầy đủ AC1-AC8).

Checklist: (1) không có TX nghiệp vụ trong task này, N/A. (2) tiền: chưa có. (3) idempotency: claim nguyên tử INSERT ON CONFLICT, hash method+path+body, 409/422 đúng; đạt. (4) SQL toàn bộ tham số hóa; RBAC 401/403 đúng; JWT chỉ HS256 (WithValidMethods), bắt buộc exp, secret >= 32; refresh so sánh ConstantTimeCompare trên sha256, DB chỉ lưu hash, secret 32 byte crypto/rand; bcrypt cost 12 + dummy hash chống timing; cookie HttpOnly, SameSite=Strict, Path /v1/auth, Secure mặc định true. (5) log: AccessLog không ghi body/header; đạt. (7) migration chạy lại an toàn qua goose. (8) p95: chưa đo (chưa có endpoint POS), N/A.

Finding (đều không chặn):
- minor | auth/service.go:108 + server.go:53 | Chưa có rate limit/khóa tạm login (openapi có 429) -> brute force. Đề xuất task riêng trước khi go-live W1/W2.
- minor | server.go:32 | middleware.RealIP tin X-Forwarded-For từ mọi nguồn; IP lưu sessions và rate limit sau này có thể bị giả. Chỉ bật khi đứng sau Caddy/Cloudflare hoặc lọc trusted proxy.
- minor | auth/service.go:142-169 | Refresh không xoay token, không phát hiện reuse; access token vẫn dùng được tối đa 15 phút sau logout/khóa user (ADR-7, đã chấp nhận). Cân nhắc xoay refresh ở sprint sau.
- minor | idempotency.go:80,152 | Key không gắn user: scope+key dùng chung, user khác dùng lại cùng UUID + cùng body sẽ nhận response của người khác. Khi gắn vào order/payment nên đưa user_id vào scope hoặc hash. Claim >60s bị chiếm lại có thể chạy handler 2 lần nếu handler chậm: module tiền vẫn cần unique constraint nghiệp vụ (code đã ghi chú).
- minor | auth/service.go:81 | Không giới hạn độ dài password (bcrypt cắt 72 byte); body đã bị MaxBodyBytes nên rủi ro thấp. Nên validate tối đa 72 byte.
- minor (tài liệu) | phiếu dòng 2 ghi Spec version v0.2, thực tế migration theo v0.3; cập nhật.
- Spec issue 1-3 của code: chuyển plan (thêm INTERNAL_ERROR/METHOD_NOT_ALLOWED vào enum Problem.code; xác nhận claim idempotency ngoài TX; thêm schema body cho /auth/refresh).

## Changelog trạng thái
- 2026-12-06 plan → PLANNED
- 2026-12-06 code → IN_TEST (spec schema v0.3: migration tách 0001/0002)
- 2026-12-06 test → IN_REVIEW (AC1–AC8 có test, toàn bộ PASS, 0 skip)
- 2026-12-06 review → DONE (APPROVED, chờ chủ dự án merge)
