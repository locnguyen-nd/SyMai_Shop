# Print Agent (TASK-B-17)

Chương trình nhỏ chạy trong mạng LAN của cửa hàng: kéo job in từ server (HTTPS ra ngoài, long-poll) rồi gửi RAW TCP (cổng 9100) tới máy in nhiệt K80/K58 có cổng mạng. Không cần mở cổng vào mạng cửa hàng.

## 1. Tạo agent và máy in (làm 1 lần, vai trò OWNER)

1. Cài đặt -> Máy in -> Thêm Print Agent (hoặc `POST /v1/print/agents` với `{"name":"PC quầy"}`). Server trả `token` đúng một lần (dạng `pa_...`), chép lại ngay; mất thì tạo agent mới.
2. Thêm máy in loại `NETWORK_AGENT`: IP máy in trong LAN (đặt IP tĩnh/DHCP reservation), cổng 9100, chọn agent vừa tạo, khổ giấy 58/80.
3. Bấm "In thử" (`POST /v1/print/printers/{id}/test`).

## 2. Build

```
cd backend
GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -o print-agent.exe ./cmd/print-agent
GOOS=linux   GOARCH=arm64 go build -ldflags "-s -w" -o print-agent     ./cmd/print-agent   # Raspberry Pi
```

## 3. Windows (service)

1. Tạo thư mục `C:\SymaiPrintAgent\`, chép `print-agent.exe` vào.
2. Tạo `C:\SymaiPrintAgent\config.json`:
   ```json
   { "url": "https://shop.example.com/v1", "token": "pa_xxxxxxxx" }
   ```
   (hạn chế quyền đọc file này chỉ cho tài khoản quản trị vì chứa token).
3. Thử chạy ở console: `print-agent.exe` (đọc config.json cạnh file .exe; hoặc `-url ... -token ...`). Thấy log `print-agent started`, bấm In thử ở web, máy in ra giấy.
4. Cài service (PowerShell chạy bằng Administrator):
   ```
   cd C:\SymaiPrintAgent
   .\print-agent.exe install
   .\print-agent.exe start
   ```
   Service tên `SymaiPrintAgent`, tự khởi động cùng Windows, log ghi vào `agent.log` cạnh file .exe. Gỡ: `.\print-agent.exe stop` rồi `.\print-agent.exe uninstall`.
5. Cấu hình nguồn: tắt chế độ ngủ (Sleep) của máy chạy agent; nên dùng mini-PC/Raspberry bật liên tục.

## 4. Linux / Raspberry (systemd)

`/etc/systemd/system/symai-print-agent.service`:

```
[Unit]
Description=Sy Mai Print Agent
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/opt/symai/print-agent -config /opt/symai/config.json
Restart=always
RestartSec=5
User=symai

[Install]
WantedBy=multi-user.target
```

`sudo systemctl enable --now symai-print-agent`

## 5. Hành vi

- Long-poll `POST /agent/print/claim` (tối đa 25s mỗi lần, đồng thời là heartbeat). Mất mạng: chờ 2s, 4s, ... tối đa 30s rồi thử lại; không cần khởi động lại.
- Job CLAIMED quá 60s không có kết quả: server đưa về hàng đợi, thử lại sau 5s, 15s, 60s rồi FAILED (bấm "In lại" để đưa về QUEUED). Hiếm khi agent in xong nhưng mất mạng đúng lúc báo kết quả thì job có thể in lần 2.
- Agent không nhận "offline" nếu liên lạc được với server trong 2 phút gần nhất (hiển thị `agent_online` ở danh sách máy in).
- Máy in tắt/sai IP: agent báo lỗi, job tự thử lại theo lịch trên.
- Token chỉ gọi được `/agent/print/*`; thu hồi bằng cách đặt `is_active=false` ở bảng `print_agents`.
