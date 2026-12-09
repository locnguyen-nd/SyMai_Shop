# Spec đề xuất v2: vòng quay, quay lấy số, quà tặng khi mua (08/12/2026)

Trạng thái: ĐỀ XUẤT (đã cập nhật theo yêu cầu 08/12), chưa vào `docs/`. Gồm 3 chương trình:
- **A. Vòng quay may mắn** theo SĐT, dành cho khách có đơn mới trong 24 giờ.
- **B. Quay lấy số** để nhận giải khi shop công bố tại cửa hàng, không cần mua hàng.
- **C. Tặng quà khi mua sản phẩm/combo** (mở rộng `promotions` loại GIFT đã có).

A và B dùng chung một khung "Chương trình" ở trang vận hành. C là mở rộng của khuyến mãi hiện có, ảnh hưởng POS, store, kho.

## 1. Quyết định tôi chọn (đổi được)
| Quyết định | Chọn | Lý do |
|---|---|---|
| Danh tính ở A, B | Chỉ SĐT (+ tên với B), **không OTP**; Turnstile + rate limit; bù bằng cách ràng buộc quà vào SĐT và xác minh khi nhận | OTP/ZNS tốn ~200–300đ/lần; rủi ro còn lại thấp vì quà là voucher/quà nhỏ (mục 5) |
| Đơn đủ điều kiện (A) | Đơn của SĐT đó, **đã thanh toán** (POS: ngay; web COD: khi giao xong), trong **24 giờ tính từ lúc thanh toán/giao xong**, đủ ngưỡng tiền, chưa dùng cho chương trình này | "Đơn mới trong 24h" như yêu cầu; không tính từ lúc đặt để COD giao chậm không mất lượt |
| Số lượt (A) | Mặc định **1 lượt/SĐT/chương trình**; admin đổi được (tối đa N lượt/SĐT, N lượt/ngày, bậc theo giá trị đơn) | Theo yêu cầu "mặc định 1 lượt" |
| Lượt tính khi nào (A) | Tính **lúc khách bấm quay** (không cấp trước); mỗi đơn chỉ dùng 1 lần cho 1 chương trình (`UNIQUE(campaign_id, order_id)`) | Ít bảng, không cần job cấp lượt |
| Giá trị quà (C) | Quà trừ tồn kho như hàng thường (FEFO), giá bán 0, **giá vốn vẫn vào COGS** (thành chi phí khuyến mãi) | Lãi gộp theo lô phản ánh đúng |
| Quà bị cấm theo ND100 | Cờ `products.promo_excluded` chặn mọi khuyến mại/quà/lượt quay cho sữa thay thế sữa mẹ dưới 24 tháng | Mục 8 |

## 2. Chương trình A: Vòng quay may mắn

### 2.1 Luồng
1. Khách vào `/vong-quay` (hoặc bấm banner ở trang thành công), nhập **SĐT** (không nhập mã đơn).
2. `POST check`: hệ thống tìm đơn đủ điều kiện của SĐT. Phản hồi chung: "Bạn có N lượt quay" hoặc "Chưa có lượt phù hợp" (không nêu lý do chi tiết, không lộ nội dung đơn).
3. Khách bấm **Quay**. Server, trong 1 transaction: khóa theo (chương trình, SĐT) bằng advisory lock, chọn đơn đủ điều kiện cũ nhất, kiểm giới hạn lượt, chọn giải bằng `crypto/rand` theo trọng số trong các giải còn tồn và còn ngân sách, trừ tồn, ghi `campaign_spins`, cấp voucher (gắn SĐT) hoặc cộng điểm (`loyalty_ledger`) hoặc tạo mã nhận hiện vật.
4. Client chạy hoạt ảnh vòng quay dừng đúng ô kết quả rồi mở **popup**:
   - **Trúng:** hiệu ứng pháo giấy, tên quà, mã voucher (nút Sao chép / Dùng ngay vào giỏ), hạn dùng, hoặc mã nhận hiện vật + địa chỉ shop, nút "Chụp màn hình". Có "Tra lại quà của tôi" (nhập SĐT).
   - **Không trúng:** popup nhẹ nhàng "Chúc bạn may mắn lần sau", kèm quà an ủi tùy chọn (điểm hoặc voucher nhỏ) và link xem khuyến mãi. Admin chỉnh được lời nhắn.
   - Tôn trọng `prefers-reduced-motion` (bỏ xoay, hiện kết quả ngay). Vòng quay chia ô đều theo tên giải, **không** vẽ theo tỉ lệ thật để không lộ xác suất.
5. Quà hiện vật: khách ra shop đọc mã nhận + SĐT, nhân viên nhập ở admin để xác nhận (ghi audit). Quà có hạn (mặc định 30 ngày).

### 2.2 Admin cấu hình (OWNER)
| Nhóm | Trường |
|---|---|
| Thông tin | Tên, thời gian bắt đầu/kết thúc, ảnh banner, mô tả ngắn, **thể lệ** (soạn thảo, hiện công khai), số văn bản thông báo Sở Công Thương |
| Điều kiện | Ngưỡng đơn tối thiểu hoặc bậc (ví dụ ≥200.000đ: 1 lượt, ≥500.000đ: 2 lượt), cửa sổ thời gian (mặc định 24 giờ), kênh (POS/web), **số lượt tối đa/SĐT** (mặc định 1), tối đa/SĐT/ngày |
| Giải thưởng | Bảng: tên, loại (Không trúng / Voucher / Điểm / Hiện vật), giá trị, **tỉ lệ trúng (%)**, **tồn**, ảnh, thông số voucher (loại, giá trị, đơn tối thiểu, hạn dùng) |
| Ngân sách | Tổng ngân sách, trần chi/ngày; hiển thị **chi phí kỳ vọng/lượt** = Σ tỉ lệ × giá trị và cảnh báo khi vượt ngân sách |
| Popup | Lời nhắn khi trúng/không trúng |
Kích hoạt chỉ khi tổng tỉ lệ = 100%, có giải "Không trúng", ngân sách > 0, thể lệ không rỗng.

## 3. Chương trình B: Quay lấy số, công bố tại cửa hàng
### 3.1 Luồng
1. Khách vào `/lay-so`, nhập **Họ tên + SĐT**, tick đồng ý thể lệ và xử lý dữ liệu cá nhân, qua Turnstile.
2. Mỗi SĐT **1 lần/chương trình** (`UNIQUE(campaign_id, phone)`). Server cấp một **số ngẫu nhiên chưa dùng** trong khoảng admin đặt (ví dụ 0001–9999) bằng `crypto/rand`, ghi `campaign_numbers`.
3. Client chạy hoạt ảnh "quay số" rồi hiện popup: **"Số của bạn: 0237"** kèm dòng **"Hãy chụp màn hình lại số này"**, nút Tải ảnh số (canvas) và ngày công bố tại shop. Nếu SĐT đã lấy số, hiện lại đúng số cũ (không cấp số mới) kèm nhắc chụp lại.
4. Ngày công bố tại shop: admin bấm **Công bố** theo từng giải: nhập số trúng đọc tại shop **hoặc** bấm "Quay ngẫu nhiên" (hệ thống chọn bằng CSPRNG trong số đã cấp). Hệ thống hiện tên và SĐT che của người trúng; công bố công khai ở `/lay-so/ket-qua`.
5. Người trúng đến shop xuất trình số và SĐT, nhân viên xác nhận trao giải (audit). Giải hết hạn nhận sau X ngày (admin đặt).

### 3.2 Admin cấu hình
Tên, thời gian lấy số, ngày giờ công bố dự kiến, khoảng số, giải thưởng (hạng, tên, số giải, ảnh), thể lệ, lời nhắn popup. Xem danh sách số đã cấp (xuất CSV nếu muốn quay thủ công), tìm theo số hoặc SĐT, công bố giải, trao giải.

## 4. Chương trình C: Tặng quà khi mua sản phẩm/combo
### 4.1 Đã có và còn thiếu
| Đã có (`schema.sql`) | Còn thiếu |
|---|---|
| `promotions.type = 'GIFT'`, `promotion_items.gift_unit_id/gift_qty` (mua 1 đơn vị, tặng quà cố định), `order_items.is_gift`, nhãn "Tặng quà" trên card | Điều kiện **mua ≥ N** hoặc **mua combo A+B**; **tặng theo ngưỡng giá trị đơn**; **nhân bội** (mua 2 thùng tặng 2); quota quà; hành vi khi hết quà; trừ **tồn kho FEFO** cho quà; quà trong giỏ store/POS/hóa đơn; chính sách trả hàng; chi phí khuyến mại trong lãi gộp |

### 4.2 Quy tắc nghiệp vụ
1. Điều kiện (mọi dòng phải thỏa, AND): mua đủ số lượng từng đơn vị trong nhóm điều kiện và/hoặc tổng đơn ≥ ngưỡng.
2. Quà: danh sách (đơn vị quà, số lượng). Tùy chọn **nhân bội** (`repeatable`): mua gấp k lần điều kiện, tặng gấp k lần, tối đa `max_repeat`.
3. **Server là nguồn đúng:** client chỉ hiển thị. Khi tạo đơn, server tự tính và chèn dòng quà (`is_gift=true`, giá 0), client không sửa được. Store và POS gọi cùng hàm tính để hiển thị trước.
4. Kho: dòng quà đi qua luồng **đặt giữ (web) và xuất FEFO (POS/hoàn tất)** như hàng thường; sản phẩm quà có thể là hàng không bán lẻ (`is_gift_only`) nhưng vẫn nhập kho và có lô/HSD.
5. Hết quà (`gift_quota` hoặc tồn kho = 0): theo `on_gift_out`: `SKIP` (đơn vẫn đặt được, KM không áp, giỏ báo "Quà đã hết") hoặc `BLOCK`. Mặc định SKIP.
6. Nhiều khuyến mãi trên cùng SP: giữ quy tắc `priority` hiện tại; quà **không cộng dồn** với voucher giảm giá trừ khi admin bật `stackable`.
7. Trả hàng: trả hàng chính làm mất điều kiện → **trả cả quà**; không trả được quà thì trừ giá bán lẻ của quà vào tiền hoàn (mở rộng `order_returns`).
8. Chặn "bán dưới giá vốn" và PIN giảm giá của POS **bỏ qua dòng quà**.
9. Báo cáo: chi phí quà (giá vốn quà đã xuất) theo chương trình; lãi gộp theo lô trừ đúng giá vốn quà.
10. Cảnh báo ở admin: giá trị quà > 50% giá hàng được khuyến mại (mục 8, cần xác nhận quy định).

### 4.3 Ảnh hưởng theo thành phần
| Thành phần | Thay đổi |
|---|---|
| Store | Card/trang SP hiện "Mua X tặng Y" + ảnh quà; giỏ tự hiện dòng quà (không xóa/chỉnh số lượng riêng); gợi ý "Mua thêm để nhận quà" khi còn thiếu; checkout và trang thành công liệt kê quà |
| POS | Thêm hàng đủ điều kiện → tự chèn dòng quà màu khác; thu ngân bỏ quà (cần PIN) hoặc đổi quà thay thế cùng giá trị; hóa đơn K80 có mục "Quà tặng"; cảnh báo hết quà |
| Kho | Quà có lô/HSD, xuất FEFO; tồn quà hiển thị riêng; cảnh báo sắp hết quà ở dashboard |
| Admin | Màn hình khuyến mãi loại Tặng quà: chọn SP/combo điều kiện, quà, quota, `repeatable`, kênh, thời gian; xem số quà đã tặng và chi phí |
| BE | Hàm `ApplyPromotions(cart)` dùng chung; `POST /store/cart/quote` (nếu chưa có) trả giá, giảm, dòng quà, cảnh báo |

## 5. Chống lạm dụng khi chỉ dùng SĐT
| Rủi ro | Biện pháp |
|---|---|
| Người lạ nhập SĐT người khác để quay thay | Quà gắn SĐT: voucher chỉ dùng khi đơn có đúng SĐT đó; hiện vật phải nói đúng SĐT và nhân viên **gọi/nhắn Zalo xác minh** với giải giá trị lớn; có cờ `require_otp` (OTP Zalo, tốn ZNS) khi cần |
| Dò SĐT để biết ai có đơn | Phản hồi chung, rate limit 5 lần/IP/10 phút và 10 lần/SĐT/ngày, Turnstile |
| Tạo đơn ảo để lấy lượt | Chỉ đơn đã thanh toán/giao xong, đủ ngưỡng, không phải đơn nhân viên; SĐT chủ shop và nhân viên bị loại; 1 đơn dùng 1 lần |
| Một người nhiều SĐT | Giới hạn theo IP hash/ngày cho B, cảnh báo ở admin; chấp nhận rủi ro nhỏ vì quà nhỏ |
| Bấm nhiều lần, quay song song | Advisory lock theo (chương trình, SĐT), `Idempotency-Key`, ràng buộc UNIQUE |
| Sửa kết quả ở client | Kết quả quyết định ở server bằng `crypto/rand`; hoạt ảnh chỉ trình diễn |
| Vượt ngân sách | Trần tổng và trần ngày; hết ngân sách chỉ còn "Không trúng" |
| Nhân viên gian lận trao quà | Chỉ OWNER tạo/sửa; trao giải ghi audit và báo cáo theo nhân viên |
| Số B bị trùng | `UNIQUE(campaign_id, number)` và `UNIQUE(campaign_id, phone)`; cấp trong transaction, thử lại khi trùng |

## 6. Dữ liệu (đề xuất cho `schema.sql`, migration kế tiếp)
```sql
CREATE TYPE campaign_kind   AS ENUM ('WHEEL','NUMBER');
CREATE TYPE campaign_status AS ENUM ('DRAFT','ACTIVE','PAUSED','ENDED');
CREATE TYPE prize_kind      AS ENUM ('NONE','VOUCHER','POINTS','PHYSICAL');
CREATE TYPE prize_state     AS ENUM ('WON','PENDING_PICKUP','FULFILLED','EXPIRED','VOID');

CREATE TABLE campaigns (
  id BIGSERIAL PRIMARY KEY, kind campaign_kind NOT NULL, status campaign_status NOT NULL DEFAULT 'DRAFT',
  name TEXT NOT NULL, slug CITEXT UNIQUE NOT NULL, banner_key TEXT, intro TEXT, rules_text TEXT NOT NULL,
  legal_ref TEXT, starts_at TIMESTAMPTZ NOT NULL, ends_at TIMESTAMPTZ NOT NULL CHECK (ends_at > starts_at),
  -- WHEEL
  order_window_hours INT NOT NULL DEFAULT 24, channels order_channel[] NOT NULL DEFAULT '{WEB,POS}',
  earn_tiers JSONB NOT NULL DEFAULT '[{"min_order":0,"spins":1}]',           -- bậc ngưỡng đơn → số lượt
  max_spins_per_phone INT NOT NULL DEFAULT 1, max_spins_per_phone_day INT,
  total_budget BIGINT NOT NULL DEFAULT 0, daily_budget BIGINT, spent_budget BIGINT NOT NULL DEFAULT 0,
  -- NUMBER
  number_min INT, number_max INT, announce_at TIMESTAMPTZ, announced_at TIMESTAMPTZ,
  pickup_days INT NOT NULL DEFAULT 30, win_message TEXT, lose_message TEXT, require_otp BOOLEAN NOT NULL DEFAULT FALSE,
  created_by BIGINT REFERENCES users(id), created_at TIMESTAMPTZ NOT NULL DEFAULT now());

CREATE TABLE campaign_prizes (
  id BIGSERIAL PRIMARY KEY, campaign_id BIGINT NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
  kind prize_kind NOT NULL, name TEXT NOT NULL, image_key TEXT, rank INT,            -- rank cho NUMBER (giải nhất...)
  weight INT NOT NULL DEFAULT 0 CHECK (weight >= 0),                                 -- WHEEL: tỉ lệ (tổng = 100)
  winners INT NOT NULL DEFAULT 1,                                                    -- NUMBER: số giải
  stock INT, used INT NOT NULL DEFAULT 0, value_vnd BIGINT NOT NULL DEFAULT 0,
  voucher_kind discount_kind, voucher_value BIGINT, voucher_min_order BIGINT, voucher_valid_days INT,
  points INT, sort_order INT NOT NULL DEFAULT 0, CHECK (stock IS NULL OR used <= stock));

CREATE TABLE campaign_spins (                                  -- A: mỗi lần quay dùng 1 đơn
  id BIGSERIAL PRIMARY KEY, campaign_id BIGINT NOT NULL REFERENCES campaigns(id),
  phone TEXT NOT NULL, customer_id BIGINT REFERENCES customers(id), order_id BIGINT NOT NULL REFERENCES orders(id),
  prize_id BIGINT NOT NULL REFERENCES campaign_prizes(id), state prize_state NOT NULL,
  voucher_id BIGINT REFERENCES vouchers(id), pickup_code TEXT, pickup_expires_at TIMESTAMPTZ,
  fulfilled_by BIGINT REFERENCES users(id), fulfilled_at TIMESTAMPTZ, ip_hash TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (campaign_id, order_id));
CREATE INDEX ix_spins_phone ON campaign_spins(campaign_id, phone);

CREATE TABLE campaign_numbers (                                -- B: số đã cấp
  id BIGSERIAL PRIMARY KEY, campaign_id BIGINT NOT NULL REFERENCES campaigns(id),
  number INT NOT NULL, full_name TEXT NOT NULL, phone TEXT NOT NULL, consent_at TIMESTAMPTZ NOT NULL, ip_hash TEXT,
  prize_id BIGINT REFERENCES campaign_prizes(id), state prize_state, announced_at TIMESTAMPTZ,
  fulfilled_by BIGINT REFERENCES users(id), fulfilled_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (campaign_id, number), UNIQUE (campaign_id, phone));

-- C: mở rộng promotions (GIFT)
ALTER TABLE promotions
  ADD COLUMN min_order_amount BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN repeatable BOOLEAN NOT NULL DEFAULT FALSE, ADD COLUMN max_repeat INT NOT NULL DEFAULT 1,
  ADD COLUMN gift_quota INT, ADD COLUMN gift_given INT NOT NULL DEFAULT 0,
  ADD COLUMN on_gift_out TEXT NOT NULL DEFAULT 'SKIP' CHECK (on_gift_out IN ('SKIP','BLOCK')),
  ADD COLUMN stackable BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE promotion_buy_conditions (id BIGSERIAL PRIMARY KEY, promotion_id BIGINT NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
  unit_id BIGINT NOT NULL REFERENCES product_units(id), min_qty INT NOT NULL CHECK (min_qty > 0), UNIQUE (promotion_id, unit_id));
CREATE TABLE promotion_gifts (id BIGSERIAL PRIMARY KEY, promotion_id BIGINT NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
  unit_id BIGINT NOT NULL REFERENCES product_units(id), qty INT NOT NULL CHECK (qty > 0), UNIQUE (promotion_id, unit_id));
-- migrate promotion_items.gift_* → 2 bảng trên (mua 1 đơn vị, qty=1), sau đó đánh dấu cột cũ deprecated
ALTER TABLE products ADD COLUMN promo_excluded BOOLEAN NOT NULL DEFAULT FALSE,   -- ND100: sữa thay thế sữa mẹ < 24 tháng
                     ADD COLUMN is_gift_only BOOLEAN NOT NULL DEFAULT FALSE;     -- hàng quà tặng, không bán lẻ
ALTER TABLE order_items ADD COLUMN promotion_id BIGINT REFERENCES promotions(id); -- dòng quà thuộc KM nào (nếu chưa có)
```
Lưu ý: số lượt A dùng `campaign_spins.order_id` làm chốt chặn; `spent_budget` cộng trong cùng transaction với trừ tồn giải.

## 7. API
**Store (công khai, Turnstile + rate limit):**
| Method | Path | Mô tả |
|---|---|---|
| GET | `/store/campaigns/active` | Chương trình đang chạy: thể lệ, giải (không lộ tỉ lệ), hạn |
| POST | `/store/campaigns/{id}/check` | WHEEL `{phone}` → `{spins_available, window_ends_at}` (thông báo chung khi không có) |
| POST | `/store/campaigns/{id}/spin` | WHEEL `{phone}` + `Idempotency-Key` → `{result: WIN/LOSE, prize, voucher_code?, pickup_code?}` |
| POST | `/store/campaigns/{id}/take-number` | NUMBER `{full_name, phone, consent}` → `{number, announce_at, already}` |
| GET | `/store/campaigns/{id}/my-prize?phone=` | Tra lại quà/số của SĐT |
| GET | `/store/campaigns/{id}/winners` | Người trúng (SĐT che) sau khi công bố |
| POST | `/store/cart/quote` | C: giá, giảm, **dòng quà**, cảnh báo thiếu/hết quà |

**Admin (OWNER tạo/sửa; STAFF xem + trao giải):** `GET/POST /admin/campaigns`, `GET/PATCH /admin/campaigns/{id}`, `POST …/activate|pause|end`, `PUT …/prizes`, `GET …/stats`, `GET …/spins`, `GET …/numbers?search=` và `…/numbers.csv`, `POST …/announce {prize_id, numbers[] | random:n}`, `POST /admin/prizes/lookup {code | phone, number}`, `POST /admin/prizes/{id}/fulfill|void`. Khuyến mãi: mở rộng `/admin/promotions` với `buy_conditions[]`, `gifts[]` và các cờ mới.

## 8. Lưu ý pháp lý (cần xác nhận với Sở Công Thương Nghệ An hoặc luật sư)
Tôi không phải luật sư và chưa đọc toàn văn; các điểm sau cần kiểm tra trước khi chạy thật.
1. **Vòng quay (A) và quay lấy số (B) là khuyến mại có yếu tố may rủi**: theo Luật Thương mại 2005 và Nghị định 81/2018/NĐ-CP phải **thông báo hoặc đăng ký với Sở Công Thương** trước khi thực hiện (có nguồn nêu mốc giá trị giải 100 triệu). Có nghị định mới về khuyến mại (KPMG ghi "Decree 239") có thể sửa Nghị định 81, cần kiểm bản hiện hành. **B không cần mua hàng**: cần hỏi Sở xem xếp vào loại nào để biết thủ tục. Ghi số văn bản vào `campaigns.legal_ref`.
2. **Thể lệ công khai**, công bố kết quả đúng hạn, lưu hồ sơ.
3. **Quà tặng kèm (C)**: quy định thường giới hạn giá trị hàng dùng để khuyến mại tối đa 50% giá hàng được khuyến mại (cần xác nhận mức hiện hành); admin hiện cảnh báo khi vượt.
4. **ND100/2014 (sữa thay thế sữa mẹ cho trẻ dưới 24 tháng)** hạn chế quảng cáo và khuyến mại ([bài báo](https://thoibaotaichinhvietnam.vn/khong-duoc-khuyen-mai-san-pham-sua-thay-the-sua-me-24749.html)). Cờ `promo_excluded`: không cho chọn SP này làm điều kiện hay quà ở C, không cấp lượt A từ phần tiền của SP này, không áp voucher/giảm giá/flash. **Cần kiểm cả khuyến mãi hiện có.**
5. **Thuế TNCN** với giải lớn (thường vượt 10 triệu/lần chịu khấu trừ 10%); quà nhỏ thường không phát sinh, nhờ kế toán xác nhận.
6. **Dữ liệu cá nhân** (Nghị định 13/2023): B thu tên + SĐT, hiện SĐT che khi công bố; cần ô đồng ý và nêu trong thể lệ.

Nguồn tra cứu: [Luật Minh Khuê](https://luatminhkhue.vn/thong-bao-ve-chuong-trinh-khuyen-mai-va-dang-ky-chuong-trinh-khuyen-mai---.aspx), [Luật Việt Nam](https://luatvietnam.vn/doanh-nghiep/cach-to-chuc-chuong-trinh-khuyen-mai-boc-tham-trung-thuong-561-28873-article.html), [KPMG Decree 239](https://assets.kpmg.com/content/dam/kpmgsites/vn/pdf/2026/07/decree-239-on-trade-promotion-vi.pdf.coredownload.inline.pdf).

## 9. Công và thứ tự làm
| Chương trình | BE | FE admin | FE store | POS/khác | Test | Tổng (ngày công) |
|---|---|---|---|---|---|---|
| **C. Tặng quà khi mua** | 2,5 | 1,5 | 1,0 | 1,25 (POS + hóa đơn) | 1,0 | **≈ 7,25** |
| **B. Quay lấy số** | 1,5 | 1,5 | 1,0 | – | 0,5 | **≈ 4,5** |
| **A. Vòng quay** | 3,5 | 2,5 | 2,5 | 0,25 (QR hóa đơn) | 1,0 | **≈ 9,75** |
| Khung chương trình dùng chung (A+B) | −1,0 | | | | | −1,0 |
| **Tổng** | | | | | | **≈ 20,5** |

**Thứ tự đề xuất:**
1. **C trước go-live 10/01/2027** (hoặc bản rút gọn: mua N tặng M, 1 quà cố định, không nhân bội, ≈ 4 ngày), vì nhãn "Tặng quà" đã có trên card và shop sữa/bỉm hay tặng kèm. Cần cờ `promo_excluded` ngay từ đầu.
2. **B ngay sau go-live**: rẻ nhất, kéo khách đến cửa hàng, chỉ cần chốt thủ tục pháp lý.
3. **A tiếp theo**: cần dữ liệu đơn thật để đặt ngưỡng và thủ tục Sở.

Mốc tham khảo: B và A vào khoảng 25/01 đến 20/02/2027 nếu có 1 dev FE + 1 dev BE.

## 10. Câu hỏi cho chủ shop
1. Có muốn bản rút gọn của C trước go-live không? Quà tặng là hàng riêng cần nhập kho (túi, khăn) hay sản phẩm có sẵn?
2. Ngân sách và loại giải cho vòng quay A; ngưỡng đơn để được quay.
3. Chương trình B: khoảng số (ví dụ 0001–9999), số giải, ngày công bố tại shop.
4. Chấp nhận làm thủ tục thông báo với Sở Công Thương cho mỗi chương trình A và B không?
5. Xác minh người nhận quà: chỉ cần SĐT hay thêm OTP Zalo (tốn phí) cho giải giá trị lớn?

---
## 11. Giả định đã chốt khi triển khai (08/12/2026, chủ dự án chưa trả lời 5 câu hỏi mở)
1. Không OTP: danh tính A/B chỉ SĐT (+ tên với B). Bảo vệ bằng Turnstile + rate limit (5 lần/IP/10 phút, 10 lần/SĐT/ngày). Cờ `require_otp` có trong schema nhưng chưa nối ZNS.
2. Ngân sách, ngưỡng đơn, dải số, số giải, ngày công bố, hạn nhận quà: toàn bộ do admin (OWNER) cấu hình, không hard-code. Chỉ kích hoạt khi đủ điều kiện ở mục 2.2.
3. Cờ `products.promo_excluded` (mặc định FALSE): chủ shop tự đánh dấu sữa thay thế sữa mẹ < 24 tháng; mọi khuyến mại quà/lượt quay bỏ qua SP này. Chưa có ràng buộc pháp lý được xác nhận: cần hỏi Sở Công Thương/luật sư (mục 8) trước khi chạy thật A/B.
4. Quà tặng C là sản phẩm có sẵn trong catalog (có thể đánh `is_gift_only`), nhập kho bình thường, có lô/HSD; tiêu thụ tồn FEFO như hàng thường.
5. C đi trước go-live 10/01/2027 (bản đầy đủ: điều kiện AND, ngưỡng giá trị đơn, nhân bội, quota, on_gift_out, trả hàng); B rồi A sau.
6. `stackable` được lưu nhưng voucher giảm giá chưa áp ở checkout nên chưa có tác dụng cho tới khi có voucher (B-13).
7. Lượt quay A lấy từ đơn đã thanh toán (POS: `payment_status=PAID`; web: `status=COMPLETED`), cửa sổ tính từ `paid_at`/`completed_at`.

---
## 12. Hợp đồng API chương trình C (tặng quà khi mua) — nguồn chung cho BE và FE
Migration: `0270_gift_promotions.sql` (số kế sau lô 6). Package Go mới `backend/internal/promo` (engine + admin). Tiền BIGINT VND.

**Engine** `promo.Apply(ctx, q, channel, cart []CartLine{UnitID, Qty, UnitPrice}) -> Result{Gifts []GiftLine, Hints []Hint, Warnings []Warning}`; dùng chung cho store quote, store order, POS quote, POS checkout. Quy tắc theo mục 4.2. KM GIFT đang chạy (is_active, trong thời gian, đúng kênh); điều kiện = mọi `promotion_buy_conditions` đủ `min_qty` (so theo số lượng quy ra đơn vị bán đúng `unit_id`) VÀ tổng tiền hàng (không tính quà) ≥ `min_order_amount`; số lần `k = min(floor(qty_i/min_qty_i), floor(tổng/min_order nếu >0), max_repeat nếu repeatable else 1)`; quà = k × `promotion_gifts.qty`. Nhiều KM GIFT cùng áp được (cộng dồn) trừ khi cùng `unit_id` điều kiện: lấy `priority` cao nhất. SP có `promo_excluded=true` không được tính vào điều kiện và không bao giờ là quà. Hết quà (`gift_quota - gift_given` < cần hoặc tồn khả dụng quà < cần): `on_gift_out=SKIP` → không tặng, thêm warning `GIFT_OUT`; `BLOCK` → lỗi 409 `GIFT_OUT_OF_STOCK`. Đơn nhân viên/hoàn tất ghi `gift_given` trong cùng transaction với tạo đơn (khóa promotions FOR UPDATE theo id tăng dần, SAU product_stock).

**Store**
- `POST /store/cart/quote` body `{"items":[{"unit_id":1,"qty":2}]}` → 200
  `{"lines":[{"unit_id","qty","unit_price","line_total","promotion_id"|null}],"gifts":[{"promotion_id","promotion_name","product_id","product_name","unit_id","unit_name","qty","image_url"|null}],"hints":[{"promotion_id","promotion_name","message","missing_qty"|null,"missing_amount"|null,"unit_id"|null}],"warnings":[{"code":"GIFT_OUT","promotion_id","message"}],"subtotal","discount_amount":0,"total"}`.
  Không cần đăng nhập, CDN no-store, rate limit như `/store/orders`.
- `POST /store/orders`: body không đổi; server tự chèn dòng quà (`is_gift=true`, `unit_price=0`, `line_total=0`, `promotion_id`) vào `order_items`, đặt giữ chỗ kho cho quà. Response/lookup `items[]` thêm `is_gift:boolean`. Lỗi 409 `GIFT_OUT_OF_STOCK` khi BLOCK.
- `StoreProduct` thêm `gift_promos:[{"promotion_id","name","summary":"Mua 2 thùng tặng 1 khăn","gifts":[{"name","qty","image_url"}],"ends_at"}]` (rỗng nếu không có) để hiện trên card/trang SP.

**POS** (đã đăng nhập)
- `POST /pos/quote` cùng body/response như store quote nhưng `channel=POS`.
- `POST /pos/orders` (checkout hiện có): server tự chèn quà cho dòng đủ điều kiện; client có thể gửi `gift_overrides:[{"promotion_id":1,"action":"REMOVE","approval_token":"..."}]` (bỏ quà, cần token duyệt hành động `GIFT_REMOVE` của PIN OWNER) hoặc `{"action":"SWAP","unit_id":9,"approval_token":"..."}` (đổi sang quà khác cùng giá trị bán lẻ ±0, cũng cần token). Dòng quà bỏ qua kiểm tra bán dưới giá vốn và PIN giảm giá. Response `items[]` thêm `is_gift`. Hóa đơn (ESC/POS, in HTML) có mục "QUÀ TẶNG" liệt kê dòng quà, số tiền 0.
- Tồn kho quà trừ FEFO như hàng thường lúc hoàn tất; hoàn lô nào trả về lô đó khi trả hàng.

**Trả hàng**: trả dòng hàng làm đơn mất điều kiện KM → API trả hàng yêu cầu trả cả quà (`409 GIFT_RETURN_REQUIRED` với `meta.gifts[]`) hoặc client gửi `gift_not_returned:[order_item_id]` thì trừ giá bán lẻ của quà vào tiền hoàn.

**Admin (OWNER)** `/admin/gift-promotions` (độc lập `/admin/promotions` của lô 6, tạo/sửa bản ghi `promotions.type='GIFT'`):
- `GET ?status=&q=&limit=&cursor=` → `{"items":[GiftPromotion]}`; `POST` → 201; `GET /{id}`; `PUT /{id}` (thay toàn bộ, kèm điều kiện/quà); `POST /{id}/pause|resume`; `DELETE /{id}` (409 `PROMOTION_IN_USE` nếu đã có dòng quà → chỉ pause); `GET /{id}/stats` → `{"gift_given","cost_vnd","orders_count"}`.
- `GiftPromotion` = `{"id","slug","name","description","channels":["WEB","POS"],"starts_at","ends_at","priority","is_active","min_order_amount","repeatable","max_repeat","gift_quota","gift_given","on_gift_out":"SKIP|BLOCK","stackable","buy_conditions":[{"unit_id","min_qty","product_name","unit_name"}],"gifts":[{"unit_id","qty","product_name","unit_name","available_qty"}],"warnings":["GIFT_VALUE_OVER_50PCT"]}`. Lỗi: 422 nếu SP `promo_excluded`, không có điều kiện (cả `buy_conditions` rỗng lẫn `min_order_amount=0`), không có quà.
- `PATCH /products/{id}` hiện có nhận thêm `promo_excluded`, `is_gift_only` (backend thêm vào model catalog); `is_gift_only` ẩn khỏi POS lookup bán lẻ và storefront.
Mã lỗi mới: `GIFT_OUT_OF_STOCK`(409), `GIFT_RETURN_REQUIRED`(409), `PROMOTION_IN_USE`(409), `PROMO_EXCLUDED_PRODUCT`(422).

---
## 13. Hợp đồng API chương trình B (quay lấy số) — nhánh feat/lucky-draw
Migration `0280_campaigns.sql` (khung dùng chung A+B: enum, `campaigns`, `campaign_prizes`, `campaign_numbers`, `campaign_spins` đúng mục 6; `campaign_spins` tạo sẵn cho A, `UNIQUE(campaign_id, order_id)`). Package `backend/internal/campaign`. Turnstile: dùng cơ chế verify đã có ở store nếu có (kiểm tra `internal/store`), nếu chưa có thì interface `Verifier` + cấu hình `TURNSTILE_SECRET` (rỗng = bỏ qua trong dev). Rate limit store như `/store/orders`. SĐT chuẩn hóa như store (hàm có sẵn).

**Store** (công khai)
- `GET /store/campaigns/active` → `{"items":[{"id","kind":"WHEEL|NUMBER","slug","name","intro","banner_url","rules_text","legal_ref","starts_at","ends_at","announce_at","announced_at","number_min","number_max","prizes":[{"id","kind","name","image_url","rank","winners"}]}]}` (không lộ weight/stock/budget).
- `POST /store/campaigns/{id}/take-number` body `{"full_name","phone","consent":true,"turnstile_token"}` → 200 `{"number":237,"number_text":"0237","announce_at","already":false,"message"}`; cùng SĐT gọi lại trả số cũ `already:true`. Cấp số bằng `crypto/rand` trong khoảng, retry khi trùng UNIQUE, hết số → 409 `NUMBERS_EXHAUSTED`; chương trình chưa mở/đã đóng → 409 `CAMPAIGN_NOT_ACTIVE`; không đồng ý → 422; rate limit 5/IP/10 phút, 10/SĐT/ngày → 429.
- `GET /store/campaigns/{id}/my-prize?phone=` → `{"number"|null,"prize":{...}|null,"state"}` (rate limit, phản hồi chung).
- `GET /store/campaigns/{id}/winners` → `{"announced":bool,"winners":[{"rank","prize_name","number_text","phone_masked":"09****123","full_name_masked"}]}` chỉ sau khi công bố.

**Admin** (OWNER tạo/sửa; STAFF xem + trao giải), tiền tố `/admin/campaigns`:
`GET ?kind=&status=` / `POST` (tạo DRAFT) / `GET /{id}` / `PATCH /{id}` (chỉ DRAFT/PAUSED được sửa điều kiện) / `POST /{id}/activate|pause|end` (activate kiểm: B cần number_min<number_max, có ≥1 giải, thể lệ không rỗng, starts<ends; A theo mục 2.2) / `PUT /{id}/prizes` (thay toàn bộ giải) / `GET /{id}/stats` / `GET /{id}/numbers?search=&limit=&cursor=` / `GET /{id}/numbers.csv` / `POST /{id}/announce` body `{"prize_id":1,"numbers":[237]}` hoặc `{"prize_id":1,"random":2}` (chọn bằng CSPRNG trong số đã cấp chưa trúng, đủ `winners`; ghi audit; không thể công bố lại cùng giải; đặt `announced_at` của chương trình khi mọi giải đã công bố) / `POST /prizes/lookup` body `{"number":237,"phone"}` hoặc `{"code"}` → thông tin người trúng + trạng thái / `POST /prizes/{kind}/{id}/fulfill|void` (kind = number|spin; ghi audit + fulfilled_by).
Hết hạn nhận: job hằng giờ chuyển `PENDING_PICKUP` quá `pickup_days` sang `EXPIRED`.
Mã lỗi: CAMPAIGN_NOT_ACTIVE, NUMBERS_EXHAUSTED, CAMPAIGN_INVALID (422, kèm danh sách lỗi khi activate), ALREADY_ANNOUNCED, NUMBER_NOT_ISSUED.

---
## 14. Hợp đồng API chương trình A (vòng quay) — TASK-P-04
Migration `0281_wheel.sql`. Chi tiết trong `docs/04-api/openapi.yaml` v0.7.1.
- `POST /store/campaigns/{id}/check` `{phone, turnstile_token}` → `{spins_available, window_ends_at|null, message}` (phản hồi chung). `POST /store/campaigns/{id}/spin` + `Idempotency-Key` → `{result, prize, voucher_code?, voucher_valid_until?, points?, pickup_code?, pickup_expires_at?, wheel_index, message}`. Rate limit 5/IP/10 phút, 10/SĐT/ngày (bucket riêng cho check và spin).
- Đơn đủ điều kiện: của SĐT (`orders.customer_phone` hoặc khách có SĐT đó), kênh trong `channels`, POS `payment_status=PAID` (không CANCELLED/RETURNED) hoặc web `status=COMPLETED`, mốc thời gian `COALESCE(completed_at, created_at)` trong `order_window_hours` và không trước `starts_at`; giá trị = `orders.total` trừ tiền dòng SP `promo_excluded` (nếu cột có); số lượt theo bậc cao nhất đạt được; loại SĐT trong `users.phone` và `settings.shop_phone`.
- Một đơn có thể cho nhiều lượt (`campaign_spins.spin_no`); lượt dùng đơn cũ nhất còn lượt; trần `max_spins_per_phone` (tổng) và `max_spins_per_phone_day` (ngày ICT).
- Chọn giải: gieo `crypto/rand` theo `weight` trên TOÀN BỘ giải; trúng giải hết tồn hoặc vượt `total_budget`/`daily_budget` → giải NONE (giữ nguyên tỉ lệ các giải khác, không dồn xác suất).
- `wheel_index` = vị trí ô theo `sort_order, id` trong `prizes` của `/store/campaigns/active` (với WHEEL gồm cả ô NONE).
- Trạng thái lượt: NONE/VOUCHER/POINTS → `FULFILLED` ngay (trao tự động, `fulfilled_by` NULL); PHYSICAL → `PENDING_PICKUP`.
- Voucher quà: `vouchers.allowed_phone`; logic áp voucher ở checkout (B-13) phải kiểm cột này (chưa có ở nhánh này).
