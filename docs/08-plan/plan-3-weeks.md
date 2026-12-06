# Kế hoạch 3 tuần (v0.2)

Lịch: **W1 07–12/12**, **W2 14–19/12**, **W3 21–26/12/2026**, cut-over tối T7 26/12, **go-live CN 27/12/2026**.
Mỗi task đi qua chuỗi agent `plan → code → test → review` (AGENTS.md). Ước lượng = ngày công của agent code (d); test/review chạy song song task kế tiếp.

## Milestones
| Mốc | Ngày | Tiêu chí |
|---|---|---|
| M0 Spec chốt | 08/12 | Open questions Q1–Q10 trả lời; spec v0.2 |
| M1 Nền tảng + Kho | 12/12 | Tạo SP/đơn vị/mã vạch, nhập hàng có lô, dashboard cận date chạy trên staging |
| M2 POS bán được | 17/12 | Quét → thanh toán FEFO → in K80; công nợ; test đồng thời PASS |
| M3 Online + Thông báo | 19/12 | Đặt đơn web → chủ shop nhận thông báo < 10s → xác nhận → trừ kho |
| M4 Migrate + UAT | 24/12 | Import thử lần 2 đối soát đạt; UAT chủ shop ký |
| M5 Go-live | 27/12 | Bán thật trên hệ mới |

## Backlog theo tuần

### W1 — Nền tảng, Catalog, Kho
| ID | Task | Est | Phụ thuộc | AC chính |
|---|---|---|---|---|
| P-01 | Chốt open questions, spec v0.2 (push_subscriptions, messenger_threads, kết quả Q1–Q10) | 0.5 | — | Không còn câu hỏi chặn |
| I-01 | **PoC Zalo Bot** + Web Push gửi tin thật | 0.5 | — | Gửi được sau > 48h không tương tác (đo đến 09/12) |
| D-01 | VPS (Ubuntu 24.04), Postgres 16, Caddy, systemd, firewall chỉ IP Cloudflare, backup cron → R2 + thử restore | 1 | — | `pg_restore` thành công từ R2 |
| D-02 | Repo + CI (GitHub Actions: lint, test với Postgres service, build, deploy staging); Cloudflare Pages 2 project | 0.5 | D-01 | Push → staging tự cập nhật |
| B-01 | Skeleton Go: config, pgx pool, goose migration (schema v0.2), sqlc, slog, problem+json, idempotency middleware, auth JWT + RBAC, `/healthz` | 1.5 | D-02 | AC auth + idempotency có test |
| B-02 | Catalog API: products/units/barcodes CRUD, brands, categories, presign R2 | 1 | B-01 | Unique barcode, đúng 1 base unit |
| B-03 | Tìm kiếm không dấu (`/pos/lookup`) | 0.5 | B-02 | "mej 0" → Meiji 0; p95 < 50ms với 5k SKU seed |
| B-04 | Inventory: phiếu nhập (lô/HSD, quy đổi), stock_movements, product_stock, `/inventory/alerts` | 1.5 | B-02 | Nhập 2 Thùng(6) → +12 Lon đúng lô |
| F-01 | Frontend shell POS/Admin (Vite, Tailwind, router, auth, layout, PWA) | 1 | B-01 | Login theo role |
| F-02 | Admin: SP (form đơn vị + mã vạch + ảnh), phiếu nhập, dashboard cận date | 1.5 | B-02, B-04 | Theo wireframe |
| M-01 | Lấy file xuất KiotViet thật, chốt `mapping.yaml` | 0.5 | — | Mapping đủ cột mục 1 tài liệu migrate |

### W2 — POS, Công nợ, Online, Thông báo
| ID | Task | Est | Phụ thuộc | AC chính |
|---|---|---|---|---|
| B-05 | **POS checkout FEFO** (TX, FOR UPDATE theo thứ tự, order_item_batches, payments kết hợp, PIN duyệt) | 2 | B-04 | Test 20 goroutine cùng bán 1 SKU: không âm kho, Σ trừ = Σ bán; lô hết hạn không bị xuất |
| B-06 | Khách hàng + công nợ ledger + thu nợ + hạn mức | 1 | B-01 | Số dư = Σ ledger; vượt hạn mức → 403 APPROVAL_REQUIRED |
| B-07 | Trả hàng/hủy đơn hoàn đúng lô | 1 | B-05 | Hoàn về đúng batch_id đã xuất |
| B-08 | VietQR EMVCo + SePay webhook + "CK chưa gán" | 1 | B-05 | CRC đúng; quét được ở 3 app NH; webhook trùng id không ghi 2 lần |
| F-03 | POS UI: quét, giỏ nhiều tab, phím tắt, modal thanh toán, in K80/K58 | 2 | B-03, B-05 | ≤ 20s cho đơn 5 SP; in đúng khổ |
| B-09 | Store API: catalog (facets, cache headers), checkout (Turnstile, rate limit, reservation 24h), lookup | 1.5 | B-04 | 409 OUT_OF_STOCK đúng; giá tính ở server |
| B-10 | Order state machine web + trừ FEFO khi PACKING + cron hết hạn reservation | 1 | B-05, B-09 | Transition sai → 409 |
| I-02 | Outbox dispatcher + notifiers (Zalo Bot/Web Push/Messenger theo quyết định) + SSE hub | 1.5 | B-01, I-01 | Thông báo < 10s p95; kill process giữa chừng không mất event |
| F-04 | Storefront: trang chủ, danh mục + lọc, chi tiết, giỏ, checkout, trang thành công, nút Zalo/Messenger | 2.5 | B-09 | LCP < 2,5s (Lighthouse mobile 4G) |
| F-05 | Admin: kanban đơn web, chi tiết đơn, khách hàng + công nợ, chuông SSE | 1.5 | B-10, I-02 | Đơn web hiện trên POS < 5s |
| M-02 | Importer KiotViet: load → validate → dry-run | 1.5 | M-01, B-04, B-06 | Báo cáo lỗi CSV; dry-run đối soát |
| B-12 | Marketing API: banners, promotions (giá KM, quà, combo), posts, pages, `/store/home`; deploy hook rebuild | 1.5 | B-09 | BR-10, BR-13 có test; đăng bài → site rebuild < 5' |
| F-07 | Storefront Astro: trang chủ, khuyến mãi, blog + bài viết, giới thiệu/chính sách, bottom nav, SEO (OG, schema.org, sitemap) | 2.5 | B-12, F-04 | Lighthouse SEO ≥ 95, chia sẻ Zalo hiện ảnh + tiêu đề |
| F-08 | Admin CMS: soạn bài Markdown (ảnh, gắn SP, lên lịch), banner, chương trình KM, trang tĩnh | 2 | B-12, F-02 | Chủ shop tự đăng bài không cần dev |

### W3 — Báo cáo, Migrate, UAT, Go-live
| ID | Task | Est | Phụ thuộc | AC chính |
|---|---|---|---|---|
| B-11 | Báo cáo doanh thu/lãi gộp theo lô, top SP, giá trị tồn; ca làm việc | 1 | B-05 | Lãi gộp = doanh thu − Σ giá vốn lô |
| F-06 | Admin: báo cáo, kiểm kê, cài đặt, màn hình migrate | 1.5 | B-11, M-02 | — |
| M-03 | Import thử lần 2 trên staging + đối soát đầy đủ | 1 | M-02 | Đạt bảng đối soát mục 4 |
| T-01 | Test E2E Playwright: POS bán 3 phương thức, web đặt → xác nhận → hoàn tất, trả hàng | 1 | F-03..F-05 | Xanh trên CI |
| T-02 | Load test k6: 20 VU POS checkout + 50 VU storefront trên VPS thật | 0.5 | B-05, B-09 | p95 POS < 150ms, 0 lỗi |
| B-13 | Voucher + flash sale quota + UTM nguồn đơn (Should) | 1.5 | B-12 | 20 request đồng thời không vượt quota/lượt |
| C-01 | Nội dung khởi đầu (chủ shop + plan hỗ trợ khung bài): 8–10 bài kiến thức, 2 chương trình KM, trang giới thiệu, chính sách | — | F-08 | Có sẵn trước go-live |
| R-01 | Security review: authz, rate limit, webhook signature, secret, CORS | 0.5 | tất cả | Không còn blocker |
| U-01 | UAT tại quầy với chủ shop + nhân viên, đào tạo 2 buổi, tài liệu thao tác 1 trang | 1 | M-03 | Chủ shop ký UAT |
| G-01 | Cut-over (theo kế hoạch migrate), giám sát 48h sau go-live | 1 | U-01 | Đối soát production đạt |

Tổng code ≈ 45 ngày công (v0.2 thêm ~8 ngày cho marketing) → cần **2 dev song song** (BE + FE) hoặc agent code chạy song song 2 luồng. 1 dev đơn lẻ: cắt Should (ca, SePay, báo cáo nâng cao, voucher, flash sale) xuống sau go-live. Trang chủ, khuyến mãi cơ bản, blog, giới thiệu giữ ở Must vì là kênh kéo khách.

## Đường găng
`D-01 → B-01 → B-02 → B-04 → B-05 → F-03 → U-01 → G-01` và `M-01 → M-02 → M-03 → G-01`.

## Rủi ro
| # | Rủi ro | Xác suất | Ảnh hưởng | Giảm thiểu |
|---|---|---|---|---|
| R1 | File KiotViet không có lô/HSD | Cao | TB | Lô `KV-OPENING` + kiểm kê gán HSD nhóm sữa trước |
| R2 | Zalo Bot không gửi được ngoài cửa sổ / không ổn định | TB | TB | Web Push + chuông POS là kênh bảo đảm |
| R3 | Mất mạng tại quầy → POS dừng | TB | Cao | 4G dự phòng (router USB 4G); v1.1: offline queue |
| R4 | Scope 3 tuần quá chặt | Cao | Cao | MoSCoW: chỉ Must vào go-live; Should sau |
| R5 | In K80 qua trình duyệt lệch khổ | TB | Thấp | Test sớm với máy in thật ở F-03 ngày 1 |
| R6 | VPS 1 vCPU quá tải khi pg_dump | Thấp | Thấp | Backup 02:00, `nice`/`ionice` |

## Definition of Done (go-live)
- 100% task Must ở trạng thái DONE (đã qua test + review).
- Backup + restore đã thử trên production.
- Đối soát migrate đạt; KiotViet chuyển chỉ đọc.
- Runbook: khởi động lại dịch vụ, khôi phục backup, xử lý CK chưa gán, thông báo DEAD.
