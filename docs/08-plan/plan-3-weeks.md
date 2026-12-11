# Kế hoạch (v0.5)

Lịch (v0.5, **chủ dự án CHỐT 06/12/2026: dời go-live sang 10/01/2027**): **W1 07–12/12**, **W2 14–19/12**, **W3 21–26/12**, **W4 28/12–02/01**, **W5 04–09/01/2027**; feature freeze **06/01**, UAT 07–08/01, cut-over tối T7 09/01, **go-live CN 10/01/2027**.
**v0.5:** thêm 16 chức năng (mục O, +20 ngày công) và in ấn từ điện thoại; phạm vi = toàn bộ v0.3 + v0.4 + v0.5 (T1+T2+T3), 4 luồng code, tải ≈ 82 ≈ năng lực ≈ 96 (dư ≈ 14 ngày công). Không còn chia đợt 2. Thứ tự ưu tiên trong lịch: T1 → hạ tầng/lõi trước, T2 giữa, T3 (OCR) cuối cùng với feature flag.
Lịch cũ 27/12 (v0.3.1) đã bị thay thế; các mốc ngày 23/12–27/12 bên dưới đọc là: freeze 06/01, UAT 07–08/01, go-live 10/01.
Mọi task FE có AC responsive (M-01..M-06): chạy được ở 390×844, 768×1024, 1366×768.
Mỗi task đi qua chuỗi agent `plan → code → test → review` (AGENTS.md). Ước lượng = ngày công của agent code (d); test/review chạy song song task kế tiếp.

## Milestones
| Mốc | Ngày | Tiêu chí |
|---|---|---|
| M0 Spec chốt | 08/12 | Open questions Q1–Q10 trả lời; spec v0.2 |
| M1 Nền tảng + Kho | 12/12 | Tạo SP/đơn vị/mã vạch, nhập hàng có lô, dashboard cận date chạy trên staging |
| M2 POS bán được | 17/12 | Quét → thanh toán FEFO → in K80; công nợ; test đồng thời PASS |
| M3 Online + Thông báo | 19/12 | Đặt đơn web → chủ shop nhận thông báo < 10s → xác nhận → trừ kho |
| M3b Lõi + T1 xong | 26/12 | Toàn bộ lõi POS/kho/online + nhóm T1 (PIN, chốt ca, chặn dưới vốn…) qua test + review |
| M4 Mở rộng T2 + migrate thử | 02/01 | Sổ quỹ, nhóm size, đặt hàng NCC, tạo SP nhanh, gợi ý nhập; import thử lần 2 đối soát đạt |
| M4b Feature freeze | 06/01 | Mọi task Must (kể cả voucher, flash sale, đổi điểm web, blog CMS, in ấn) qua test + review; T3 (OCR) nằm sau flag; sau mốc này chỉ sửa lỗi |
| M4c UAT | 08/01 | Chủ shop + nhân viên ký UAT; đào tạo 2 buổi |
| M5 Go-live | 10/01/2027 | Bán thật trên hệ mới đủ phạm vi; kiểm kê cut-over bằng điện thoại; điểm & nợ NCC chuyển đủ; KiotViet chuyển chỉ đọc |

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
| M-01 | Lấy file xuất KiotViet thật, chốt `mapping.yaml` (thêm: điểm khách, nợ NCC) | 0.5 | — | Mapping đủ cột mục 1 tài liệu migrate |
| F-13a | **Responsive foundation**: layout shell (sidebar ↔ drawer/menu đáy), component `DataTable` tự chuyển thẻ dưới `md`, form 1 cột, PWA, Playwright 3 viewport | 1.5 | F-01 | Mọi màn W1 đạt M-01..M-05 |

### W2 — POS, Công nợ, Online, Thông báo
| ID | Task | Est | Phụ thuộc | AC chính |
|---|---|---|---|---|
| B-05 | **POS checkout FEFO** (TX, FOR UPDATE theo thứ tự, order_item_batches, payments kết hợp, PIN duyệt) | 2 | B-04 | Test 20 goroutine cùng bán 1 SKU: không âm kho, Σ trừ = Σ bán; lô hết hạn không bị xuất |
| B-06 | Khách hàng + công nợ ledger + thu nợ + hạn mức | 1 | B-01 | Số dư = Σ ledger; vượt hạn mức → 403 APPROVAL_REQUIRED |
| B-07 | Trả hàng/hủy đơn hoàn đúng lô | 1 | B-05 | Hoàn về đúng batch_id đã xuất |
| B-08 | VietQR EMVCo + SePay webhook + "CK chưa gán" | 1 | B-05 | CRC đúng; quét được ở 3 app NH; webhook trùng id không ghi 2 lần |
| F-03 | POS UI: quét, giỏ nhiều tab, phím tắt, modal thanh toán, in K80/K58 (qua trình duyệt; in từ điện thoại ở F-14a) | 2 | B-03, B-05 | ≤ 20s cho đơn 5 SP; in đúng khổ |
| F-13b | POS responsive: 1 cột trên điện thoại/tablet, tổng + Thanh toán dính đáy, **quét bằng camera** (BarcodeDetector / ZXing-js) dùng chung với kiểm kho | 1.5 | F-03 | Bán 1 đơn trọn vẹn trên iPhone + Android |
| B-14 | **Tích điểm/hạng theo SĐT** (L1/L4: ledger, cộng điểm khi COMPLETED, đổi điểm tại POS, hoàn điểm khi trả, migrate điểm OPENING) | 1.5 | B-05, B-06 | BR-14, BR-15; tích điểm idempotent theo đơn |
| F-09 | POS: hạng + điểm khi chọn khách, đổi điểm, in điểm trên hóa đơn; Admin cấu hình hạng/tỉ lệ | 1 | B-14, F-03 | Theo canvas "POS điện thoại" |
| B-15 | **Kiểm kho mobile API**: phiên + snapshot lô, scans idempotent, bảng lệch (BR-16), apply → stock_adjustments | 1.5 | B-04 | Bán trong lúc đếm không làm sai lệch (test case ở schema) |
| F-11 | Kiểm kho trên điện thoại: quét camera, chọn lô/HSD hoặc thêm lô mới, cộng dồn + hoàn tác, bảng lệch, duyệt | 2 | B-15, F-13b | 2 máy đếm song song cùng phiên không mất lượt quét |
| B-16 | **Công nợ NCC**: ledger, phiếu nhập → nợ, phiếu chi, trả hàng NCC theo lô, tuổi nợ | 1.5 | B-04 | BR-17; trả hàng trừ đúng lô |
| F-12 | Admin NCC: danh sách đang nợ, chi tiết ledger, trả nợ, trả hàng | 1 | B-16 | Dùng được trên điện thoại |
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
| B-11 | Báo cáo doanh thu, **lãi gộp theo lô** (`v_batch_profit`, group_by lô/SP/hãng/NCC/kênh/KM, cảnh báo biên âm, xuất Excel), top SP, giá trị tồn; ca làm việc | 1.5 | B-05 | Σ lãi theo lô = Σ lãi theo đơn (lệch ≤ 1đ/dòng do làm tròn) |
| F-06 | Admin: báo cáo, kiểm kê, cài đặt, màn hình migrate | 1.5 | B-11, M-02 | — |
| M-03 | Import thử lần 2 trên staging + đối soát đầy đủ (thêm: tổng điểm, tổng nợ NCC) | 1 | M-02 | Đạt bảng đối soát mục 4 |
| M-04 | Importer: điểm khách + nợ NCC đầu kỳ | 0.5 | M-02, B-14, B-16 | Tổng điểm, tổng nợ NCC khớp KiotViet |
| T-01 | Test E2E Playwright **ở 3 viewport**: POS bán 3 phương thức, web đặt → xác nhận → hoàn tất, trả hàng, kiểm kho | 1.5 | F-03..F-05, F-11 | Xanh trên CI |
| T-02 | Load test k6: 20 VU POS checkout + 50 VU storefront trên VPS thật | 0.5 | B-05, B-09 | p95 POS < 150ms, 0 lỗi |
| C-01 | Nội dung khởi đầu (chủ shop + plan hỗ trợ khung bài): 8–10 bài kiến thức, 2 chương trình KM, trang giới thiệu, chính sách | — | F-08 | Có sẵn trước go-live |
| R-01 | Security review: authz, rate limit, webhook signature, secret, CORS | 0.5 | tất cả | Không còn blocker |
| U-01 | UAT tại quầy với chủ shop + nhân viên, đào tạo 2 buổi, tài liệu thao tác 1 trang | 1 | M-03 | Chủ shop ký UAT |
| G-01 | Cut-over (theo kế hoạch migrate), giám sát 48h sau go-live | 1 | U-01 | Đối soát production đạt |

Xem mục "Năng lực & ảnh hưởng tiến độ" bên dưới.

### Luồng in ấn từ điện thoại (v0.4, mục N) — chen vào W2–W3
| ID | Task | Est | Phụ thuộc | AC chính |
|---|---|---|---|---|
| B-17 | Renderer hóa đơn ESC/POS raster (58/80mm, tiếng Việt, QR) + hàng đợi `print_jobs` (claim SKIP LOCKED, retry, idempotency) + API `/print/*`, `/agent/print/*`, `/orders/{id}/receipt` | 1.5 | B-05 | Job in đúng 1 lần khi bấm đúp; job CLAIMED treo 60s tự về QUEUED; hóa đơn dòng tiếng Việt không vỡ dấu |
| I-02 | **Print Agent** (Go, 1 file .exe chạy như service Windows / systemd): long-poll claim, gửi TCP :9100, báo kết quả, tự khởi động lại, cấu hình bằng token + URL | 1 | B-17 | Rút mạng/tắt máy in rồi bật lại → job còn hàng đợi tự in; agent offline hiện cảnh báo trong ≤ 2 phút |
| F-14a | UI: Cài đặt máy in (thêm, in thử, mặc định, trạng thái agent), nút In/Chia sẻ trên POS + đơn + Admin (điện thoại), toast trạng thái job, "In lại", dự phòng chia sẻ PNG/PDF | 1 | B-17, F-13a | Từ iPhone và Android in được hóa đơn qua máy in LAN; lỗi → hiện nút Chia sẻ |
| F-14b | Bluetooth Android: (1) Web Bluetooth cho máy BLE: ghép cặp, ghi ESC/POS theo chunk; (2) RawBT cho máy Classic (`rawbt:` + dự phòng chia sẻ file); nhớ máy in; ẩn trên iOS. PoC payload RawBT ở W1 | 1 | F-14a | In được trên máy BLE và Classic thật; flag `print_ble`, `print_rawbt` |
| T-05 | Test với máy in thật (K80 LAN, K58 BLE nếu có), 3 viewport, Android + iOS | 0.5 | F-14a | Báo cáo thiết bị đã kiểm thử |

**Tổng ≈ 5 ngày công** (chủ shop chốt hỗ trợ cả máy in mạng và Bluetooth BLE + Classic). Tất cả là Must; F-14b có flag để tắt nếu trễ. Giảm R5/R11 sớm: mua/mượn máy in LAN từ W1 để test.

### Luồng hóa đơn điện tử (v0.8, 11/12/2026) — chen vào W2–W5
Plan đầy đủ: `docs/06-integrations/einvoice.md`. Phiếu: E-01, B-31, B-34, B-32, B-33, F-31, F-32, T-31 (≈ 12 ngày công, tải trên 4 luồng ≤ 2 agent song song).
| ID | Task | Est | Phụ thuộc | Tuần |
|---|---|---|---|---|
| E-01 | Chốt loại hóa đơn, đăng ký thuế, mua gói, PoC sandbox | 1 | — | W2 (token sandbox 14/12, prod trước 02/01) |
| B-31 | Lõi HĐĐT: migration 0300, Provider, worker, API | 3 | B-05, I-02 | W3 |
| B-34 | Driver SePay | 1,5 | B-31, E-01 | W3 |
| B-32 | Nối POS + đơn web + tra cứu | 1,5 | B-31, B-10 | W4 |
| B-33 | Trả hàng → thay thế/điều chỉnh + báo cáo | 1,5 | B-31, B-07 | W4 |
| F-31 | POS: xuất HĐ, trạng thái, in bill | 1,5 | B-32 | W4 |
| F-32 | Admin + storefront HĐĐT | 2 | B-31, B-32 | W4 |
| T-31 | E2E sandbox, UAT, chuyển prod | 1 | tất cả | W5 |
Cờ `einvoice` tắt mặc định, bật tối 09/01; trễ thì go-live không kèm HĐĐT và bù bằng job đối soát.

### Luồng v0.5 — 16 chức năng bổ sung (mục O)
GĐ: **T1** bắt buộc trước cut-over dù chọn lịch nào · **T2** trước go-live nếu dời 10/01, nếu không thì ngay sau go-live · **T3** sau cùng, có flag. Mục đã có sẵn trong plan được hợp nhất, không tính lại (O-12 điểm khi COMPLETED = 0; B-08 webhook, B-07 trả hàng giữ nguyên, chỉ thêm phần UI/nâng cấp bên dưới).

| ID | Task | Est | GĐ | Phụ thuộc | AC chính | Mục |
|---|---|---|---|---|---|---|
| B-18 | **Roles OWNER/STAFF + PIN + thiết bị tin cậy**: migration đổi enum (MANAGER/CASHIER/WAREHOUSE → OWNER/STAFF), middleware quyền theo ma trận mục 2, `/auth/pin`, `/auth/devices`, khóa 5 lần sai, ẩn giá vốn với STAFF, `/me/preferences`, `/me/home` | 1.5 | T1 | B-01 | Sai PIN 5 lần → 423 khóa 15'; PIN không dùng được thiếu device_token; STAFF không đọc được `unit_cost`/báo cáo lãi (test 403) | O-09, O-16, O-05 |
| F-15 | **FE: PIN, vai trò, màn chính**: màn chọn tên + bàn phím PIN, đăng ký thiết bị, menu theo vai trò, màn hình chính 4 nút lớn + số đếm, chọn màn hình mặc định | 1.5 | T1 | B-18, F-13a | Mở app vào đúng màn mặc định của từng người; 3 viewport | O-05, O-09, O-16 |
| B-19 | **Chốt ca & đối soát két** (BE+FE): mở/đóng ca, `expected_cash`, chênh lệch + lý do, nhập theo mệnh giá, báo cáo ca gửi Zalo/in; hợp nhất B-09 | 1.0 | T1 | B-05 | Công thức BR-19 có test; chi tiền mặt trong ca trừ đúng | O-01 |
| B-20 | **Chặn bán dưới giá vốn + duyệt giảm giá lớn** (BE trong checkout, FE hộp thoại PIN) | 1.0 | T1 | B-05, B-18 | BR-18: đơn giá < vốn lô FEFO → 403 trừ khi có token OWNER; ghi `sold_below_cost`, audit | O-04 |
| F-05b | **FE "CK chưa gán"**: hàng đợi, gán tay vào đơn/khách, huy hiệu trên màn chính (BE webhook đã ở B-08) | 0.5 | T1 | B-08 | Gán một giao dịch 2 lần → lần 2 trả 409, không ghi trùng | O-02 |
| F-03b | **FE đổi trả theo hóa đơn**: tìm theo mã/QR/SĐT/ngày, chọn dòng, đổi hàng = trả + bán mới (BE ở B-07) | 0.5 | T1 | B-07, F-03 | Hoàn đúng `batch_id` đã xuất; quá hạn đổi trả cần PIN | O-03 |
| B-24 | **Lịch sử khách khi quét SĐT + tìm kiếm ưu tiên bán chạy**: `/customers/lookup`, `/customers/{id}/history`, `product_stats` + xếp hạng trong `/pos/lookup` | 1.0 | T1 | B-03, B-06 | Lookup < 50ms; "mej 0" ưu tiên SP bán chạy; hết tồn xuống cuối | O-10, O-11 |
| B-21 | **Quét mã lạ → tạo SP nhanh + chụp ảnh** (BE `/products/quick-create`, `needs_review`; FE hộp thoại + camera + upload R2) | 1.0 | T2 | B-02, F-13b | Tạo trong ≤ 15s; bán được ngay; hiện ở "Cần bổ sung" | O-06 |
| B-22 | **Gợi ý nhập theo lần trước**: `/inventory/receipt-suggestions`, tự điền đơn vị/giá/lô/HSD, cảnh báo giá lệch > 10% | 1.0 | T2 | B-04 | Nhập lần 2 cùng SP+NCC chỉ cần nhập SL | O-07 |
| B-25 | **Sổ quỹ thu chi + chi định kỳ + lãi thực**: danh mục, `cash_entries`, job sinh định kỳ idempotent, `v_cashbook`, `v_net_profit_month`, màn Admin | 3.0 | T2 | B-11, B-19 | Job chạy 2 lần cùng ngày không sinh trùng; lãi thực = lãi gộp − chi (đối chiếu tay) | O-13 |
| B-26 | **Nhóm SP theo size (mã cha)**: `product_groups`, API, Admin gom/ tách, POS tìm biến thể, Storefront chọn size + SEO theo nhóm, importer gom theo mã cha | 2.5 | T2 | B-02, M-02 | Import KiotViet gom đúng; URL nhóm có schema.org Product + offers | O-14 |
| B-27 | **Đặt hàng NCC**: PO, gợi ý từ sắp hết (tốc độ bán 30 ngày, đang đặt), gửi Zalo/PDF, Nhận hàng → phiếu nhập nháp, PARTIAL/RECEIVED | 2.5 | T2 | B-04, B-16, B-24 | BR-22; nhận thiếu → PARTIAL, nhận đủ → RECEIVED | O-15 |
| B-23 | **Chụp phiếu NCC → phiếu nhập nháp (OCR)**: worker + provider (cấu hình), khớp SP, `receipt_scan_lines`, FE camera nhiều ảnh + màn rà soát màu | 3.0 | T3 | B-04, B-21, F-13b | Không bao giờ tự COMPLETED (BR-23); lỗi/timeout → nhập tay; hạn mức ảnh/ngày; PoC đo độ chính xác trên 10 phiếu thật | O-08 |
| | **Tổng v0.5** | **20.0** | T1 7.0 · T2 10.0 · T3 3.0 | | | |

### Luồng L4 — Marketing & loyalty web (W2–W4, xong trước freeze 06/01)
Các task dưới đây trước là đợt 2, nay vào go-live 10/01/2027. Giao cho luồng code thứ 4, bắt đầu khi B-12 (W2) xong.
| ID | Task | Est | Phụ thuộc | AC chính |
|---|---|---|---|---|
| B-13 | **Voucher + flash sale mức đơn giản** (H-04, H-05): áp dụng ở web + POS, quota/lượt trong TX, trả lượt khi hủy, UTM nguồn đơn | 1.5 | B-12 | 20 request đồng thời không vượt quota/lượt |
| F-10 | Admin: 1 form tạo voucher, 1 form tạo flash sale (chọn SP, giá, số suất, giờ); ô nhập voucher ở checkout + POS; đồng hồ đếm ngược | 1 | B-13 | Chủ shop tạo flash sale < 2 phút |
| B-14b | Loyalty web: đổi điểm trên web (`/store/loyalty/lookup` + redeem_token), job hạng 12 tháng, job hết hạn điểm | 1 | B-14 | I-03..I-06 |
| F-09b | Web "Điểm của tôi" + đổi điểm ở checkout | 0.5 | B-14b | Theo canvas |
| F-07b / F-08b | Blog CMS đầy đủ (lên lịch, gắn SP), SEO nâng cao (schema.org Article, sitemap tự động) | 1.5 | F-07, F-08 | Lighthouse SEO ≥ 95 |
| T-04 | Regression E2E 3 viewport + load test lại checkout có voucher/điểm (chạy 23/12, trước UAT) | 0.5 | tất cả | Xanh |

> Nếu đến 03/01 L4 trễ > 1 ngày: tắt bằng feature flag `voucher`, `flash_sale`, `web_redeem` để không chặn go-live (dữ liệu/schema đã có, bật lại sau không cần migrate).

## Năng lực & ảnh hưởng tiến độ (v0.3.1, đủ phạm vi)
| Hạng mục | Ngày công code |
|---|---|
| Phạm vi v0.2 | ≈ 41,5 |
| Thêm v0.3 (responsive 3, loyalty 3,5, kiểm kho 3,5, NCC 2,5, lãi theo lô 0,5, voucher/flash sale 2,5, blog CMS + SEO 1,5, migrate 0,5, E2E 1) | ≈ 18,5 |
| **Tổng đến go-live 10/01** | **≈ 82 (gồm v0.4, v0.5)** |

Năng lực: code đến feature freeze 06/01 ≈ 26 ngày làm việc (T2–T7, 07/12–06/01, trừ 01/01) × 4 luồng ≈ 96 ngày công.
| Luồng | Phạm vi | ≈ ngày công |
|---|---|---|
| L1 BE-core | Catalog, đơn vị, POS checkout FEFO, đơn online, outbox, thông báo, thanh toán | 15 |
| L2 BE-kho/tài chính | Nhập lô, kiểm kho mobile, công nợ KH + NCC, lãi theo lô, báo cáo, importer KiotViet | 15 |
| L3 FE vận hành | POS, Admin (desktop + điện thoại), kiểm kho quét mã, responsive F-13a/b | 15 |
| L4 Marketing & loyalty web | Storefront Astro, loyalty, voucher, flash sale, đổi điểm web, blog CMS | 12 (từ W2) |
| L3/L1 In ấn từ điện thoại (v0.4) | B-17, I-02, F-14a/b, T-05 | 5 |
| **Tổng** | | **≈ 62** |

Sau khi thêm in ấn, tổng vượt năng lực 4 luồng (~57) khoảng 5 ngày → **đề xuất bù bằng cách chuyển sau go-live** (chờ chủ shop chốt): F-07b/F-08b (blog CMS nâng cao + SEO nâng cao, 1,5), job hết hạn điểm + hạng tự động (0,5), tem giá/báo cáo chốt ngày in tự động (0,5). Còn lại ≈ +1 ngày vượt, thêm 1 người/luồng code tạm thời hoặc cắt F-10 đồng hồ đếm ngược. Nếu không cắt gì → rủi ro R10 chuyển thành gần như chắc chắn trễ.

Biên an toàn gần 0 → bắt buộc: test/review chạy nối đuôi theo task (không dồn cuối), feature flag cho L4, mỗi luồng 1 dải số migration (L1 0100–0199, L2 0200–0299, L3/L4 chỉ thêm migration qua L1/L2).

## Tác động v0.5 và lựa chọn lịch (ĐÃ CHỐT 06/12: phương án B, dời go-live 10/01/2027)
Tải hiện tại trước v0.5 ≈ **62 ngày công** (v0.4 có in ấn). Cộng v0.5 → **≈ 82**.

| Phương án | Năng lực (4 luồng, đến feature freeze) | Tải | Kết quả |
|---|---|---|---|
| **A. Giữ 27/12** | ≈ 57 (freeze 23/12) | 62 + T1 7 = 69 | Vượt ≈ 12 ngày; chỉ chạy được nếu chuyển ≈ 12 ngày công khác sau go-live (liệt kê bên dưới) và T2, T3 làm sau |
| **B. Dời go-live 10/01/2027** (freeze 06/01) | ≈ 96 (26 ngày làm việc × 4 luồng, trừ 01/01) | 82 | Đủ phạm vi v0.5 (T1+T2+T3), dư ≈ 14 ngày (~15%) |
| C. Giữ 27/12 với 6 luồng | ≈ 85 | 82 | Về lý thuyết đủ nhưng test/review thành nút cổ chai, xung đột migration; không khuyến nghị |

**Đã chọn: B.** Lý do: phạm vi mới gồm các thay đổi chạm tiền và quyền (PIN, đối soát két, chặn dưới vốn, sổ quỹ) cần thời gian test với dữ liệu thật; dời 2 tuần vẫn xong khoảng 4 tuần trước Tết Nguyên đán 2027 (khoảng 06/02/2027, mùa bán cao điểm), nên có thời gian ổn định trước mùa cao điểm. Cái giá: dùng KiotViet thêm 2 tuần (phí thuê bao còn lại) và hai hệ thống chưa chạy song song.

**Nếu chọn A (27/12)** — danh sách chuyển ≈ 12 ngày công sang sau go-live (còn lại sau go-live 03/01 và 17/01/2027):
| Chuyển sau | Ngày công |
|---|---|
| Voucher + flash sale (B-13, F-10) | 2.5 |
| Đổi điểm trên web + hạng tự động + hết hạn điểm (B-14b, F-09b, phần tier) | 2.0 |
| Blog CMS nâng cao + SEO nâng cao (F-07b/F-08b) | 1.5 |
| In Bluetooth BLE + RawBT (F-14b) | 1.0 |
| Kiểm kho mobile giao diện đầy đủ (F-11: giữ đếm cơ bản, kiểm kê cut-over dùng Admin/nhập tồn) | 2.0 |
| Công nợ NCC: bỏ trả hàng NCC + tuổi nợ (B-16/F-12 giữ sổ nợ + phiếu chi) | 1.5 |
| Trang marketing storefront bản tối giản (F-07 rút gọn) | 1.5 |
| **Cộng** | **12.0** |
Sau đó T2 (10 ngày) làm từ 28/12–10/01, T3 (OCR) khoảng 11–17/01/2027.

Rủi ro mới: R12 PIN/quyền sai làm lộ giá vốn cho STAFF (test 403 tự động ở B-18); R13 OCR sai làm nhập sai tồn (luôn DRAFT, cờ vàng, PoC 10 phiếu thật); R14 chi phí AI phát sinh (hạn mức ảnh/ngày, giám sát); R15 gom nhóm size KiotViet sai (A17, duyệt tay).

## Đường găng
`D-01 → B-01 → B-02 → B-04 → B-05 → F-03 → F-13b → U-01 → G-01`, `B-04 → B-15 → F-11 → kiểm kê cut-over → G-01` và `M-01 → M-02 → M-04 → M-03 → G-01`.

## Rủi ro
| # | Rủi ro | Xác suất | Ảnh hưởng | Giảm thiểu |
|---|---|---|---|---|
| R1 | File KiotViet không có lô/HSD | Cao | TB | Lô `KV-OPENING` + kiểm kê gán HSD nhóm sữa trước |
| R2 | Zalo Bot không gửi được ngoài cửa sổ / không ổn định | TB | TB | Web Push + chuông POS là kênh bảo đảm |
| R3 | Mất mạng tại quầy → POS dừng | TB | Cao | 4G dự phòng (router USB 4G); v1.1: offline queue |
| R4 | Scope 3 tuần quá chặt | Cao | Cao | Chủ dự án chọn giữ đủ phạm vi; giảm thiểu bằng R10 |
| R5 | In K80 qua trình duyệt lệch khổ | TB | Thấp | Test sớm với máy in thật ở F-03 ngày 1 |
| R6 | VPS 1 vCPU quá tải khi pg_dump | Thấp | Thấp | Backup 02:00, `nice`/`ionice` |
| R7 | Camera quét mã trên iOS Safari chậm/kém ở ánh sáng yếu | TB | TB | ZXing-js + đèn flash; máy quét Bluetooth ~300k làm dự phòng |
| R8 | 4 luồng code song song gây xung đột migration/API | TB | TB | Schema v0.3 chốt trước; mỗi luồng 1 dải số migration; review gác cổng theo spec |
| R9 | Tải test/review tăng theo phạm vi | Cao | TB | Test viết song song với code theo AC; review ưu tiên tiền/kho |
| R11 | In từ điện thoại: RawBT có thể không nhận payload raster lớn qua `rawbt:`, iOS không in Bluetooth trực tiếp, không có máy luôn bật cho Print Agent | TB | TB | PoC RawBT + test máy in thật trong W1; khuyến nghị mua máy in LAN K80 cho iOS; dự phòng chia sẻ PDF/ảnh; agent chạy trên PC quầy hoặc mini-PC |
| R12 | PIN/quyền cấu hình sai làm STAFF thấy giá vốn/lãi | Thấp | Cao | Test 403 tự động cho mọi endpoint nhạy cảm (B-18), review gác cổng |
| R13 | OCR đọc sai làm nhập sai tồn | TB | TB | Luôn DRAFT, cờ vàng khi bất thường, PoC 10 phiếu thật, chỉ T3 |
| R14 | Chi phí gọi dịch vụ AI vượt ngân sách | Thấp | Thấp | Hạn mức ảnh/ngày, cảnh báo Zalo khi dùng > 80% |
| R15 | Gom nhóm size từ KiotViet sai | TB | Thấp | Importer dry-run báo nhóm nghi ngờ, duyệt tay trong Admin (A17) |
| R10 | Đủ phạm vi với biên ~0 ngày: trễ 1 luồng là trễ go-live | Cao | Cao | Feature freeze 23/12; feature flag cho voucher/flash sale/đổi điểm web; chốt tiến độ mỗi tối T7, quyết định tắt flag trước 21/12 |

## Definition of Done (go-live)
- 100% task Must ở trạng thái DONE (đã qua test + review).
- Backup + restore đã thử trên production.
- Đối soát migrate đạt; KiotViet chuyển chỉ đọc.
- Runbook: khởi động lại dịch vụ, khôi phục backup, xử lý CK chưa gán, thông báo DEAD.
