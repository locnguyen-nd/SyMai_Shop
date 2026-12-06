# Chạy dự án trên máy Windows (dev)

Máy không cần cài Go hay Postgres: chạy bằng Docker. Frontend dùng Node 24 + pnpm (qua `npx pnpm`).
Mở PowerShell tại `D:\SyMaiShop`.

## 1. Database (Postgres 16, cổng 54329)

```powershell
docker compose -f deploy/docker-compose.dev.yml up -d
```

## 2. Backend (Go 1.23 trong Docker, cổng 8080)

Đặt biến dùng chung (mỗi lần mở PowerShell mới):

```powershell
$env:DB = "postgres://symai:symai_dev@host.docker.internal:54329/symaishop?sslmode=disable"
$env:JWT = "dev-only-secret-dev-only-secret-0123456789"
$run = @("run","--rm","-v","D:/SyMaiShop/backend:/src","-v","gomod:/go/pkg/mod","-w","/src","-e","DATABASE_URL=$env:DB","-e","JWT_SECRET=$env:JWT","-e","COOKIE_SECURE=false","golang:1.23-alpine")
```

Áp migration (lần đầu, chạy lại an toàn):

```powershell
docker @run go run ./cmd/symaishop migrate up
```

Tạo tài khoản OWNER (chọn mật khẩu của bạn, tối thiểu 10 ký tự):

```powershell
docker @run sh -c "SEED_OWNER_USERNAME=owner SEED_OWNER_FULLNAME='Chu shop' SEED_OWNER_PASSWORD='<mat-khau-cua-ban>' go run ./cmd/symaishop seed-owner"
```

Chạy server (giữ cửa sổ này mở; thêm `-p 8080:8080`):

```powershell
docker @run -p 8080:8080 go run ./cmd/symaishop serve
```

Kiểm tra: http://localhost:8080/healthz và http://localhost:8080/readyz (trả 200).
Đăng nhập thử:

```powershell
Invoke-RestMethod -Method Post http://localhost:8080/v1/auth/login -ContentType 'application/json' -Body '{"username":"owner","password":"<mat-khau-cua-ban>"}'
```

Chạy test backend:

```powershell
docker @run -e TEST_DATABASE_URL=$env:DB go test -count=1 ./...
```

Hiện backend mới có nền tảng (auth, idempotency, health). Catalog, kho, POS (B-02 trở đi) đang làm, chưa có API nghiệp vụ.

## 3. Frontend (thread giao diện phụ trách, thư mục `frontend\`)

```powershell
cd frontend
npx pnpm install
cd pos
npx pnpm dev          # gọi backend thật; proxy /v1 -> http://localhost:8080
npx pnpm dev:mock     # chạy với dữ liệu giả, không cần backend
```

Mở URL Vite in ra (thường http://localhost:5173). Đăng nhập thật dùng tài khoản `owner` ở bước 2.
Storefront (`frontend\storefront`) và admin còn đang xây dựng, chưa chạy được.

## Dừng

```powershell
docker compose -f deploy/docker-compose.dev.yml down      # giữ dữ liệu
docker compose -f deploy/docker-compose.dev.yml down -v   # xóa cả dữ liệu
```
