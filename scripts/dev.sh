#!/usr/bin/env bash
# Chạy backend dev bằng Docker (không cần cài Go). Dùng trong Git Bash tại thư mục gốc dự án.
# Cách dùng: ./scripts/dev.sh {db|migrate|seed|serve|health|test|down|all}
export MSYS_NO_PATHCONV=1          # Git Bash không được đổi /src thành đường dẫn Windows
ROOT="$(cd "$(dirname "$0")/.." && pwd -W 2>/dev/null || pwd)"
DB_URL="postgres://symai:symai_dev@host.docker.internal:54329/symaishop?sslmode=disable"
JWT="${JWT_SECRET:-dev-only-secret-dev-only-secret-0123456789}"
go_run() { # go_run [docker-opts...] -- lệnh...
  local opts=()
  while [ "$1" != "--" ]; do opts+=("$1"); shift; done; shift
  docker run --rm "${opts[@]}" -v "$ROOT/backend:/src" -v gomod:/go/pkg/mod -w /src \
    -e DATABASE_URL="$DB_URL" -e JWT_SECRET="$JWT" -e COOKIE_SECURE=false \
    golang:1.23-alpine "$@"
}
case "$1" in
  db)      docker compose -f deploy/docker-compose.dev.yml up -d ;;
  migrate) go_run -- go run ./cmd/symaishop migrate up ;;
  seed)    # đặt mật khẩu: SEED_OWNER_PASSWORD='...' ./scripts/dev.sh seed  (>= 10 ký tự)
    [ -n "$SEED_OWNER_PASSWORD" ] || { echo "Thiếu SEED_OWNER_PASSWORD (>= 10 ký tự)"; exit 1; }
    go_run -e SEED_OWNER_USERNAME="${SEED_OWNER_USERNAME:-owner}" -e SEED_OWNER_FULLNAME="${SEED_OWNER_FULLNAME:-Chu shop}" \
      -e SEED_OWNER_PASSWORD="$SEED_OWNER_PASSWORD" -- go run ./cmd/symaishop seed-owner ;;
  serve)   go_run -p 8080:8080 -- go run ./cmd/symaishop serve ;;
  health)  curl -s -w '  [HTTP %{http_code}]\n' localhost:8080/healthz; curl -s -w '  [HTTP %{http_code}]\n' localhost:8080/readyz ;;
  test)    go_run -e TEST_DATABASE_URL="$DB_URL" -- go test -count=1 ./... ;;
  down)    docker compose -f deploy/docker-compose.dev.yml down ;;
  all)     "$0" db && "$0" migrate && "$0" seed && "$0" serve ;;
  *) echo "Dùng: $0 {db|migrate|seed|serve|health|test|down|all}"; exit 1 ;;
esac
