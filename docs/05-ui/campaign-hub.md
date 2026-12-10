# Trang quản trị "Chiến dịch" (hub) — Thiết kế v0.1 (nháp)

> Mockup: `design/project/CampaignHub.dc.html` (desktop + mobile, tab bằng JS). Trạng thái: chờ chủ dự án duyệt, chưa có task code.

## 1. Mục tiêu
Gộp 5 mục đang rời rạc thành một nơi: **Vòng quay may mắn** (hiện `/campaigns`, gồm cả Quay lấy số), **Khuyến mãi tặng quà** (`/gift-promotions`), **Khuyến mãi**, **Flash sale**, **Voucher** (3 mục sau đang là tab trong `/marketing`). Chủ shop nhìn một màn hình thấy chiến dịch nào đang chạy, sắp chạy, hiệu quả ra sao; tạo mới bằng một nút duy nhất.

## 2. Sitemap / menu
Menu admin (nav.ts) thay 3 mục bằng 1:

| Cũ | Mới |
|---|---|
| `Marketing & Blog` (`/marketing`) | giữ, chỉ còn Banner, Bài viết, Trang tĩnh |
| `Vòng quay & Quay số` (`/campaigns`) | gộp vào **Chiến dịch** (`/campaign-hub`) |
| `Khuyến mãi tặng quà` (`/gift-promotions`) | gộp vào **Chiến dịch** |

Route mới (quyền `marketing`; thao tác ghi vẫn theo quyền cũ: OWNER, riêng Trao giải STAFF được):
- `/campaign-hub` — Tổng quan
- `/campaign-hub/new` — chọn loại
- `/campaign-hub/{wheel|gift|promo|flash|voucher}` — danh sách theo loại; `/new`, `/:id`, `/:id/edit`
- `/campaign-hub/wheel/award` — Trao giải ở quầy (giữ nguyên màn hiện có)

Redirect (React Router `Navigate replace`): `/campaigns` -> `/campaign-hub/wheel`; `/campaigns/:id[/edit]` -> `/campaign-hub/wheel/:id[/edit]`; `/campaigns/award` -> `/campaign-hub/wheel/award`; `/gift-promotions` -> `/campaign-hub/gift`; `/marketing?tab=promos|flash|vouchers` -> `/campaign-hub/promo|flash|voucher` (tab trong `/marketing` bỏ 3 mục đó). Mục menu đáy mobile: thay "Thêm" không đổi, "Chiến dịch" nằm trong drawer.

## 3. Mô tả màn
1. **Tổng quan**: tiêu đề + nút "Tạo chiến dịch"; hàng tab loại (Tổng quan | Vòng quay | Tặng quà | Khuyến mãi | Flash sale | Voucher, kèm số lượng); 4 thẻ chỉ số (lượt tham gia, doanh thu từ chiến dịch 30 ngày, ngân sách còn lại, số chiến dịch sắp hết hạn); chip trạng thái (Tất cả / Đang chạy / Sắp chạy / Đã kết thúc, có đếm) và chip loại; danh sách hợp nhất có nhãn loại màu, trạng thái, thời gian + "còn X", **chỉ số chính theo loại** + thanh tiến độ. Desktop: bảng; mobile: thẻ. Bấm dòng mở chi tiết/sửa của đúng loại.
2. **Chỉ số chính theo loại**: Vòng quay = lượt quay và ngân sách đã dùng/tổng; Tặng quà = quà đã tặng, giá vốn, quà còn; Khuyến mãi = số đơn dùng, doanh thu; Flash sale = suất đã bán/tổng, doanh thu, đếm ngược; Voucher = lượt dùng/tổng, tổng tiền đã giảm.
3. **Màn từng loại**: danh sách lọc sẵn + form tạo/sửa dùng lại component hiện có (CampaignForm + PrizeEditor, GiftPromotionForm, PromotionsTab, VouchersTab). Không viết lại nghiệp vụ, chỉ đổi vỏ điều hướng.
4. **Tạo mới**: bước 1 chọn loại (5 thẻ), bước 2 form của loại đó. Nhân bản, tạm dừng/tiếp tục/kết thúc ở trang chi tiết.
5. **Trạng thái rỗng**: chưa có chiến dịch -> minh họa + nút tạo; lọc không ra -> gợi ý đổi bộ lọc; mỗi tab loại có trạng thái rỗng riêng. Flash sale tắt cờ `flash_sale` -> hiện lời nhắc bật thay vì lỗi 404.

## 4. Luồng
Menu "Chiến dịch" -> Tổng quan -> (chip lọc) -> bấm dòng -> chi tiết/sửa -> Lưu -> quay lại danh sách (giữ bộ lọc qua query string). "Tạo chiến dịch" -> chọn loại -> form -> Lưu (nháp hoặc kích hoạt).

## 5. API cần thêm (spec `openapi.yaml` bump version khi code)
Các CRUD hiện có giữ nguyên (`/admin/campaigns`, `/admin/gift-promotions`, `/admin/promotions`, `/admin/flash-sales`, `/admin/vouchers`). Thêm hai endpoint đọc, không đổi dữ liệu:
- `GET /admin/campaigns/overview` -> `{ counts: {running, upcoming, ended, paused, draft}, by_kind: {wheel:{running,...}, ...}, kpis: {participations, revenue_30d, budget_remaining, expiring_soon}, ending_soon: [...] }`. Tính bằng một vài truy vấn tổng hợp, cache ngắn (15s).
- `GET /admin/campaigns/unified?status=&kind=&q=&limit=&cursor=` -> danh sách hợp nhất phân trang server-side (cursor theo `(starts_at, id)`), mỗi dòng: `{kind, id, name, status, starts_at, ends_at, headline_metric:{label,value,total?}, secondary_metric, progress_pct}`; UNION ALL 5 nguồn, trạng thái chuẩn hóa về `running|upcoming|ended|paused|draft`. Tên `unified` tránh đụng `GET /admin/campaigns/{id}` hiện có.
- Số liệu thống kê theo loại tận dụng `/stats` hiện có; overview tổng hợp sẵn để không gọi N+1 như trang Tặng quà hiện nay (`useQueries` từng KM).
- Phân quyền: đọc cho OWNER + STAFF (khớp `/admin/campaigns` hiện tại); ẩn nút ghi theo `campaignsEdit`.
- Không cần migration nếu chỉ UNION; nếu cần `campaign_kind`/`status` chuẩn hóa thì dùng view.

## 6. Quy tắc nghiệp vụ
- **Mỗi đơn chỉ áp 1 mã giảm giá (voucher).** Báo lỗi rõ khi nhập thêm mã thứ 2 (POS và storefront); voucher không cộng dồn với nhau, nhưng vẫn cộng với giá KM/flash/quà theo quy tắc ưu tiên hiện tại (flash thắng KM thường).
- **Giới hạn mã/khách/ngày**: mỗi khách (theo SĐT) dùng tối đa **N voucher mỗi ngày**, N cấu hình trong Cài đặt, **mặc định 1**. Đếm theo ngày giờ VN (UTC+7), chỉ tính đơn không bị hủy/hoàn. Khác với `per_phone_limit` (tổng lượt của một mã).
- Lưu cài đặt ở `settings` (ví dụ khóa `voucher.max_per_customer_per_day`), kiểm tra trong cùng transaction tạo đơn, theo idempotency key.
- Tiền là BIGINT VND; giờ hiển thị theo VN.

## 7. Câu hỏi mở (cần chủ dự án chọn)
1. Tên menu: "Chiến dịch" hay "Khuyến mãi & Chiến dịch"?
2. "Quay lấy số" nằm chung tab Vòng quay (đề xuất) hay tách tab riêng?
3. Doanh thu từ chiến dịch: tính theo đơn có dùng chiến dịch (đề xuất) hay có phân bổ khi một đơn dính nhiều chiến dịch?
4. Vị trí cài đặt "số mã/khách/ngày": Cài đặt chung hay ngay trên màn Voucher?
5. Khi khách nhập mã thứ 2: thay mã cũ hay chặn kèm thông báo (đề xuất: hỏi "thay mã?")?
6. STAFF có thấy tab Tổng quan (số doanh thu) không, hay chỉ OWNER?
7. Có cần nhân bản chiến dịch và lịch hẹn tự bật/tắt ngay đợt đầu, hay để sau?
8. Giữ redirect route cũ bao lâu (đề xuất 2 tháng rồi bỏ)?
