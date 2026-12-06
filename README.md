# Sỹ Mai Shop — POS, Kho FEFO & Website Đặt hàng

Thay thế hoàn toàn KiotViet. Go 1.23 (chi) + PostgreSQL 16 trên 1 VPS; React/Vite/Tailwind trên Cloudflare Pages; ảnh + backup trên R2; thông báo Zalo OA/ZNS + Messenger.
Go-live: 3 tuần (15 ngày làm việc). Chi phí vận hành mục tiêu: ~150.000đ/tháng.

## Cấu trúc thư mục

```
symaishop/
├── README.md                  # File này
├── AGENTS.md                  # Phân công & quy trình 4 agent: plan → code → test → review
├── .claude/agents/            # Định nghĩa subagent (plan.md, code.md, test.md, review.md)
├── docs/
│   ├── 01-requirements/       # Business requirements, giả định, câu hỏi mở
│   ├── 02-architecture/       # System design, data flow, NFR, deploy
│   ├── 03-database/           # schema.sql (DDL) + giải thích nghiệp vụ
│   ├── 04-api/                # openapi.yaml + quy ước API
│   ├── 05-ui/                 # Wireframe POS / Admin / Storefront
│   ├── 06-integrations/       # Zalo OA/ZNS, Messenger, VietQR, đối soát CK
│   ├── 07-migration/          # Migrate dữ liệu từ KiotViet
│   └── 08-plan/               # Kế hoạch 3 tuần theo task (ID, owner agent, DoD)
├── handoff/                   # Phiếu chuyển giao giữa các agent (TASK-xxx.md)
├── backend/                   # Go service (agent code – chưa bắt đầu)
├── frontend/{pos,admin,storefront}
├── scripts/migration/         # Tool import KiotViet
└── deploy/                    # systemd, Caddy, backup cron
```

## Trạng thái

| Giai đoạn | Trạng thái |
|---|---|
| Plan & Spec (agent plan) | ✅ v0.1 — chờ chủ dự án duyệt câu hỏi mở `docs/01-requirements/open-questions.md` |
| Code | ⏳ chưa bắt đầu |
| Test | ⏳ |
| Review | ⏳ |

Đọc theo thứ tự: `docs/01-requirements/business-requirements.md` → `docs/02-architecture/system-design.md` → `docs/03-database/schema.sql` → `docs/04-api/openapi.yaml` → `docs/08-plan/plan-3-weeks.md`.
