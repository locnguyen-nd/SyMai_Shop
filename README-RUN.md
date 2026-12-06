# Chạy dự án trên máy Windows (dev)

Không cần cài Go hay Postgres: chạy bằng Docker. Frontend dùng Node 24 + pnpm (qua `npx pnpm`).
Mở **Git Bash** tại `/d/SyMaiShop` (script dùng Bash; có sẵn `MSYS_NO_PATHCONV=1` để tránh lỗi đổi đường dẫn).

## Backend: một script `scripts/dev.sh`

```bash
./scripts/dev.sh db        # Postgres 16 (cổng 54329)
./scripts/dev.sh migrate   # áp migration (lệnh "migrate up" nằm TRONG script, không gõ riêng)
SEED_OWNER_PASSWORD='mat-khau-cua-ban' ./scripts/dev.sh seed   # tạo user owner (>= 10 ký tự)
./scripts/dev.sh serve     # chạy API tại http://localhost:8080 (giữ cửa sổ này mở)
```

Hoặc gộp bốn bước: `SEED_OWNER_PASSWORD='...' ./scripts/dev.sh all`.

Cửa sổ Git Bash thứ hai:

```bash
./scripts/dev.sh health    # /healthz và /readyz, kỳ vọng HTTP 200
curl -s -X POST localhost:8080/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"username":"owner","password":"mat-khau-cua-ban"}'
./scripts/dev.sh test      # chạy test backend
./scripts/dev.sh down      # dừng Postgres (dữ liệu giữ lại)
```

Lần đầu mỗi lệnh Go tải image/module nên chậm vài phút. Backend hiện có nền tảng (auth, idempotency, health); catalog, kho, POS đang làm.

## Frontend (thread giao diện phụ trách)

```bash
cd frontend && npx pnpm install
cd pos
npx pnpm dev        # gọi backend thật, proxy /v1 -> http://localhost:8080
npx pnpm dev:mock   # dữ liệu giả, không cần backend
```

Mở URL Vite in ra (thường http://localhost:5173). Storefront và admin chưa chạy được.
