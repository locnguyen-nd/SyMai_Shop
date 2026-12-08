# CI/CD backend lên VM Oracle (cách A: SSH key chỉ để deploy)

## Một lần trên VM (đăng nhập `ubuntu`)
```bash
sudo install -m 755 -o locnd -g locnd deploy.sh /opt/symaishop/deploy.sh   # file deploy/deploy.sh
sudo cp symaishop.service /etc/systemd/system/ && sudo systemctl daemon-reload && sudo systemctl enable symaishop
echo 'locnd ALL=(root) NOPASSWD: /usr/bin/systemctl restart symaishop' | sudo tee /etc/sudoers.d/symaishop && sudo chmod 440 /etc/sudoers.d/symaishop
sudo -u locnd mkdir -p /opt/symaishop/releases /opt/symaishop/backups ~locnd/.ssh
# sinh khóa deploy trên máy bạn (không passphrase): ssh-keygen -t ed25519 -f deploy_key -C github-deploy
# dán PUBLIC key vào authorized_keys với forced command:
echo 'command="/opt/symaishop/deploy.sh",no-port-forwarding,no-X11-forwarding,no-agent-forwarding,no-pty ssh-ed25519 AAAA... github-deploy' | sudo -u locnd tee -a ~locnd/.ssh/authorized_keys
sudo chmod 600 ~locnd/.ssh/authorized_keys
```
## Secret trên GitHub (Settings → Environments → production)
- `DEPLOY_HOST` = IP VM, `DEPLOY_USER` = `locnd`
- `DEPLOY_KEY` = nội dung private key `deploy_key`
- `DEPLOY_KNOWN_HOSTS` = kết quả `ssh-keyscan -t ed25519 <IP>`
- Bật "Required reviewers" cho environment production nếu muốn duyệt tay trước khi deploy.

## Ghi chú
- Migration phải tương thích ngược 1 phiên bản (thêm cột trước, bỏ cột sau) vì rollback chỉ đổi binary.
- Frontend (POS/admin/storefront) tự deploy bằng Cloudflare Pages, không qua workflow này.
- Rollback tay: `ssh -i deploy_key locnd@IP rollback`.
