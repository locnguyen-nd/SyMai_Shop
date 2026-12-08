#!/usr/bin/env bash
# Chạy trên VM, được gọi qua SSH forced command. Đọc gói .tar.gz từ stdin.
# Cách dùng: ssh deploy@host deploy < release.tar.gz   |   ssh deploy@host rollback
set -euo pipefail
APP=/opt/symaishop
REL=$APP/releases
SERVICE=symaishop
KEEP=5
set -a; . /etc/symaishop/env; set +a

health() {
  for i in $(seq 1 20); do
    curl -fsS --max-time 3 http://127.0.0.1:8080/healthz >/dev/null 2>&1 && return 0
    sleep 2
  done
  return 1
}

rollback() {
  prev=$(ls -1dt $REL/*/ | sed -n 2p || true)
  [ -n "$prev" ] || { echo "Không có bản cũ để rollback"; exit 1; }
  ln -sfn "${prev%/}" $APP/current
  sudo systemctl restart $SERVICE
  health && echo "Đã rollback về ${prev}" || { echo "Rollback xong nhưng healthz lỗi"; exit 1; }
}

cmd="${SSH_ORIGINAL_COMMAND:-${1:-deploy}}"
case "$cmd" in
  rollback) rollback; exit 0 ;;
  deploy) ;;
  *) echo "Lệnh không hợp lệ"; exit 2 ;;
esac

ts=$(date +%Y%m%d%H%M%S)
new=$REL/$ts
mkdir -p "$new"
cat | tar -xz -C "$new"
chmod +x "$new/symaishop"
old=$(readlink -f $APP/current 2>/dev/null || true)

echo "== Sao lưu DB trước khi migrate"
mkdir -p $APP/backups
pg_dump -Fc "$DATABASE_URL" -f "$APP/backups/pre-$ts.dump"
ls -1t $APP/backups/pre-*.dump | tail -n +11 | xargs -r rm -f

echo "== Migrate"
"$new/symaishop" migrate up

echo "== Chuyển bản mới và khởi động lại"
ln -sfn "$new" $APP/current
sudo systemctl restart $SERVICE
if health; then
  echo "OK: $(cat "$new/VERSION")"
  ls -1dt $REL/*/ | tail -n +$((KEEP+1)) | xargs -r rm -rf
else
  echo "healthz lỗi, tự động rollback"
  [ -n "$old" ] && ln -sfn "$old" $APP/current && sudo systemctl restart $SERVICE
  echo "LƯU Ý: migration đã chạy. Nếu cần khôi phục DB: pg_restore -c -d \$DATABASE_URL $APP/backups/pre-$ts.dump"
  exit 1
fi
