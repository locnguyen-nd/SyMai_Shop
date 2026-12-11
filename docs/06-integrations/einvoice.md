# Hóa đơn điện tử (HĐĐT) — plan tích hợp (v0.8, 11/12/2026)

Trạng thái: **ĐÃ CHỐT 11/12/2026** (xem mục 0). Code bắt đầu theo phiếu B-31/B-34. Phạm vi go-live 10/01/2027 (ngoại lệ sau khi đã chốt tính năng 11/12). Thay thế giả định A8 ("không cần HĐĐT").

## 0. Quyết định của chủ shop (11/12/2026)
- Shop là **hộ kinh doanh**; **mã số thuế cung cấp sau** → mọi thông tin người bán (MST, series, token) nằm trong Cài đặt, hệ thống chạy được ở sandbox/mock khi chưa có MST.
- Khoảng **50 đơn/ngày** (~18.000 hóa đơn/năm) → gói SePay **20K ≈ 3 triệu/năm** (hoặc 10K + 5K + 3K ≈ 3,2 triệu), chưa gồm VAT và HSM.
- **Xuất hóa đơn do shop chủ động**, là tùy chọn trong Cài đặt: `einvoice_mode` = `OFF` (không xuất) | `ALL` (mọi đơn) | `ON_REQUEST` (chỉ khi khách yêu cầu / shop chọn xuất cho đơn đó). Mặc định `OFF`; cờ `einvoice` cũng mặc định tắt.
- Nhà cung cấp: **SePay eInvoice**.

## 1. Kết luận ngắn
- **Khuyến nghị nhà cung cấp: SePay eInvoice** (REST, Bearer token, sandbox công khai, idempotency bằng `reference_code`, có điều chỉnh/thay thế, 100–600đ/hóa đơn, cùng nhà cung cấp SePay đã dùng để đối soát CK). Phía sau là hóa đơn do đối tác (ví dụ Mắt Bão) phát hành.
- **Kiến trúc: `Provider` interface** trong `internal/einvoice`, driver `sepay` + `mock`; đổi sang Viettel S-Invoice / MISA / Tingee chỉ viết thêm 1 driver (~2 ngày công).
- **Phát hành bất đồng bộ qua hàng đợi (bảng `einvoices` + worker)**, không bao giờ chặn thanh toán/in bill POS. Có đối soát cuối ngày: đơn COMPLETED chưa có hóa đơn → tự tạo.
- **Chi phí dự kiến** ~3–7,5 triệu đồng/năm nếu xuất cho MỌI đơn (xem 4), ~0,2–0,5 triệu nếu chỉ xuất khi khách yêu cầu. Cộng chữ ký số HSM 1,272 triệu/năm nếu loại hóa đơn cần ký.
- **Khối lượng: ≈ 12 ngày công** (BE 7,5 + FE 3,5 + test 1), chen vào W3–W5, xong trước freeze 06/01. Việc của chủ shop (đăng ký thuế, mua gói, token) phải xong **trước 18/12**.

## 2. Quy định hiện hành (đối chiếu từ nguồn thứ cấp, CẦN kế toán/chi cục thuế xác nhận)
- Từ **01/07/2026** NĐ **254/2026/NĐ-CP** và TT **91/2026/TT-BTC** thay thế NĐ 123/2020, NĐ 70/2025, TT 78/2021 về hóa đơn, chứng từ. Thuế hộ kinh doanh theo NĐ 68/2026 (bỏ thuế khoán). Thông tin plan ban đầu (NĐ 123, TT 78, NĐ 70) đã cũ.
- **Hóa đơn khởi tạo từ máy tính tiền** (khoản 3 Điều 3, điểm c khoản 1 Điều 6 NĐ 254): bắt buộc với tổ chức/hộ kinh doanh **bán lẻ trực tiếp cho người tiêu dùng** (siêu thị, bán lẻ…), dữ liệu gửi cơ quan thuế theo chuẩn; **không bắt buộc chữ ký số của người bán**; lập vào cuối mỗi lần bán. Đã đăng ký HĐĐT có mã/không mã thì không phải đăng ký thêm loại này.
- Hộ kinh doanh doanh thu **≥ 1 tỷ/năm** bắt buộc dùng HĐĐT (có mã hoặc từ máy tính tiền); 500 triệu–1 tỷ: không bắt buộc, có thể đăng ký. **Nguồn mâu thuẫn**: một số bài viết hiểu bán lẻ trực tiếp đều phải dùng máy tính tiền bất kể doanh thu → hỏi thuế cơ sở (Yên Thành) trước khi mua gói.
- Khách không cung cấp thông tin: ghi **"Bán cho người tiêu dùng"**. Hóa đơn có mã (không phải máy tính tiền) cần chữ ký số người bán.
- **Sai sót** với hóa đơn từ máy tính tiền: người bán lập **hóa đơn thay thế** (nhiều hóa đơn cùng lỗi trong tháng có thể gộp bằng điều chỉnh/thay thế kèm bảng kê). Trả hàng sau khi đã lập: xử lý theo mục 7, kế toán xác nhận.
- Đăng ký: Mẫu **01/ĐKTĐ-HĐĐT** nộp qua tổ chức cung cấp dịch vụ HĐĐT hoặc cổng thuế; cơ quan thuế phản hồi thường trong 1 ngày làm việc (Mẫu 01/TB-ĐKĐT). Có xác thực CCCD/sinh trắc học người đại diện, nhà cung cấp thường hỗ trợ làm hộ.
- Nhiều địa điểm kinh doanh dưới 1 MST: hóa đơn ghi mã/tên/địa chỉ địa điểm (shop có 1 cửa hàng, chỉ điền `seller_store_xid` nếu nhà cung cấp yêu cầu).
- Nếu shop là **doanh nghiệp** (không phải hộ): dùng HĐ bán hàng/GTGT có mã hoặc không mã, **bắt buộc chữ ký số**, có dòng thuế suất (`tax_rate` 0/5/8/10), mua từ 1 gói hóa đơn như hộ nhưng luồng phát hành có thêm bước ký (SePay HSM). Adapter hỗ trợ cả hai nhờ `template_code`/`tax_rate`; khác biệt nằm ở cấu hình (settings `einvoice_model`).

## 3. So sánh nhà cung cấp
| Nhà cung cấp | Giá (chưa VAT, theo trang công khai) | Chữ ký số | API | Sandbox | Ghi chú |
|---|---|---|---|---|---|
| **SePay eInvoice** | Gói 300 HĐ 180.000đ (600đ/HĐ); 1K 450K; 5K 900K (180đ); 20K 3tr (150đ); 50K 6,5tr (130đ). HSM 1.272.000đ/năm | Ký online HSM (không USB); setup "24h" | REST `https://einvoice-api.sepay.vn`, Bearer; create → issue → check; adjust/replace; PDF/XML; usage | Có `einvoice-api-sandbox.sepay.vn` (token riêng) | Đã dùng SePay cho CK; `reference_code` idempotent; tracking bất đồng bộ; không thấy webhook → poll |
| Viettel S-Invoice | 300 HĐ ~421K, 1K ~896K (gồm VAT, + phí khởi tạo ~500K) | USB/HSM | REST `api-vinvoice.viettel.vn`, có draft/replace/adjust JSON | Chưa xác minh | Mạnh, nhiều tài liệu, phí khởi tạo; điều chỉnh yêu cầu HĐ gốc đã có mã |
| MISA meInvoice | 300 HĐ 450K, 1K 1,05tr (+ phí khởi tạo ~1tr nếu mua lẻ); gói bán hàng tặng 300 HĐ có điều kiện | Có | Có tài liệu API (testapp.meinvoice.vn / app.meinvoice.vn), tích hợp "sâu/nhanh" | testapp | Phí/điều kiện API phải hỏi MISA; tích hợp chủ yếu hệ MISA |
| Tingee (cổng gộp) | Chưa có giá công khai | Tùy NCC | 1 API chung cho SInvoice/HiLo/XCyber/MISA/BKAV/Mắt Bão; HMAC SHA512 | UAT + sandbox công khai | Lựa chọn dự phòng nếu muốn "1 API, đổi NCC bằng cấu hình" |
| Sapo Invoice / MB mSeller / VNPT / EasyInvoice / BKAV | Gói ưu đãi hộ KD (vd Sapo 599K cho 500 HĐ; MB tặng app) | Có | Chưa xác minh tài liệu công khai | Chưa xác minh | Không chọn: thiếu tài liệu API công khai hoặc phải qua app của họ |
Ghi chú độ tin cậy: giá/tính năng lấy từ trang công khai ngày 20/10–11/12/2026, không phải báo giá. **Việc xác minh bắt buộc trước khi mua (E-01):** (a) gói SePay có phát hành được **hóa đơn từ máy tính tiền** (không ký số) hay chỉ hóa đơn có mã/ký HSM; (b) 1 HĐ cho 1 lần bán có bị tính phí khi hủy/thay thế; (c) bảng giá chính thức. Nếu (a) là "chỉ có mã + HSM" thì tổng chi phí + 1,27tr/năm và vẫn chấp nhận được.

## 4. Chi phí (ước tính của plan, chưa đo; chưa gồm VAT 8%)
Giả định đơn/ngày là con số CHƯA BIẾT (câu hỏi Q18); giá lấy theo bảng SePay ở trên.
| Đơn/ngày | HĐ/năm | Mua gói | Chi phí/năm | Ghi chú |
|---|---|---|---|---|
| 30 | ~11.000 | 10K + 1K | ~2,1 tr | |
| 60 | ~22.000 | 20K + 3K | ~3,7 tr | |
| 100 | ~36.500 | 20K + 10K + 5K + 1K | ~6,0 tr | |
| 150 | ~55.000 | 50K + 5K | ~7,4 tr | |
Cộng HSM 1,272 tr/năm nếu cần. Phương án rẻ hơn khi luật cho phép: chỉ xuất khi khách yêu cầu, đơn còn lại không lập (hộ < 1 tỷ không bắt buộc) → gói 300–1K HĐ/năm ≈ 0,2–0,5 tr. Hệ thống hỗ trợ cả hai nhờ setting `einvoice_mode` = `OFF` | `ALL` | `ON_REQUEST`.

## 5. Kiến trúc
```
POS checkout / Web COMPLETED / Return ─► enqueue einvoices (cùng TX với đơn)
                                           │ status PENDING
                         worker (poll 5s, SKIP LOCKED) ──► Provider.Create → SUBMITTED
                                                       └─► Provider.Check → ISSUED | FAILED
reconcile job 23:30: đơn COMPLETED chưa có hóa đơn → enqueue
```
- Package `backend/internal/einvoice`: `type Provider interface { Create(ctx, DraftReq) (Tracking, error); Issue(ctx, ref) (Tracking, error); Check(ctx, tracking) (Status, error); Replace(ctx, origRef, DraftReq) (Tracking, error); Adjust(...); Cancel(...) ; Download(ctx, ref, kind) ([]byte, error); Usage(ctx) (Quota, error) }`. Drivers: `sepay` (base URL theo `einvoice_env` sandbox/prod), `mock` (test + dev, trạng thái cấu hình được).
- **Idempotency**: `reference_code` = mã đơn (`SM2612110001`); thay thế `…-R1`, điều chỉnh `…-A1`. Gửi lại gặp `409 EINVOICE_DOCUMENT_EXISTED` → coi như đã tạo, chuyển sang Check. Mất kết nối sau khi gửi → LUÔN Check theo `reference_code` trước khi gửi lại (tránh trùng).
- **Retry**: lỗi mạng/5xx → backoff 10s, 1m, 5m, 30m, 2h, tối đa 12 lần rồi `FAILED`. **Không tự retry** `QUOTA_HAS_BEEN_USERD_UP`, `REGISTRATION_NOT_COMPLETE`, `REGISTRATION_NOT_TAX_APPROVED`, 400/422 → `NEEDS_ACTION` + báo OWNER (Zalo Bot/Web Push qua outbox hiện có, event `einvoice.failed`).
- **Ngày lập** chỉ chấp nhận ngày hiện tại (SePay): đơn lập sau nửa đêm bị từ chối ngày → worker phải lập trong ngày; đơn đêm xử lý theo quy định "chậm nhất ngày làm việc tiếp theo" bằng cách lập ngay khi worker chạy (ngày lập = ngày chạy). Ghi `issued_at` thật.
- **Hạn mức**: job 07:00 gọi `Usage`; còn < 10% hoặc < 100 hóa đơn → cảnh báo OWNER.
- **Bảo mật/riêng tư**: token trong `settings.einvoice_token` (secret, che `***`), không log payload đầy đủ, buyer snapshot chỉ gồm trường cần. Sandbox không gửi cơ quan thuế.
- **Cờ**: `feature_flags.einvoice` (mặc định tắt) → bật sau UAT. Tắt cờ: đơn vẫn bán bình thường, reconcile sẽ bù khi bật lại (có `einvoice_start_date`, không bù đơn trước ngày đó).

## 6. Schema (migration `0300_einvoices.sql`, idempotent; số kế tiếp sau 0291)
```sql
CREATE TYPE einvoice_status AS ENUM ('PENDING','SUBMITTED','ISSUED','FAILED','NEEDS_ACTION','CANCELLED','SKIPPED');
CREATE TYPE einvoice_kind   AS ENUM ('ISSUE','REPLACE','ADJUST','CANCEL');

CREATE TABLE einvoices (
  id              BIGSERIAL PRIMARY KEY,
  order_id        BIGINT NOT NULL REFERENCES orders(id),
  return_id       BIGINT REFERENCES order_returns(id),          -- NULL với ISSUE
  parent_id       BIGINT REFERENCES einvoices(id),               -- hóa đơn gốc khi REPLACE/ADJUST/CANCEL
  kind            einvoice_kind NOT NULL DEFAULT 'ISSUE',
  status          einvoice_status NOT NULL DEFAULT 'PENDING',
  provider        TEXT NOT NULL,                                 -- sepay | mock
  reference_code  TEXT NOT NULL UNIQUE,                          -- idempotency key gửi nhà cung cấp
  tracking_code   TEXT,
  template_code   TEXT, series TEXT, invoice_no TEXT,            -- ký hiệu, số hóa đơn khi ISSUED
  lookup_code     TEXT, lookup_url TEXT,                         -- mã/URL tra cứu in trên bill
  tax_authority_code TEXT,                                       -- mã CQT nếu có
  total_amount    BIGINT NOT NULL CHECK (total_amount >= 0),
  buyer           JSONB NOT NULL DEFAULT '{}',                   -- {name, tax_code, address, email, phone} ; rỗng = Bán cho người tiêu dùng
  payload_hash    TEXT,                                          -- chống gửi payload khác cho cùng reference
  attempts        SMALLINT NOT NULL DEFAULT 0,
  next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_error      TEXT, last_error_code TEXT,
  issued_at       TIMESTAMPTZ,
  created_by      BIGINT REFERENCES users(id),
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ux_einvoice_one_issue ON einvoices(order_id) WHERE kind='ISSUE' AND status <> 'CANCELLED';
CREATE INDEX ix_einvoice_due ON einvoices(next_attempt_at) WHERE status IN ('PENDING','SUBMITTED');
CREATE INDEX ix_einvoice_order ON einvoices(order_id);

ALTER TABLE orders ADD COLUMN einvoice_wanted BOOLEAN NOT NULL DEFAULT false,   -- khách yêu cầu (mode ON_REQUEST)
                   ADD COLUMN einvoice_buyer  JSONB;                              -- thông tin xuất HĐ nhập lúc đặt/lúc thanh toán
ALTER TABLE customers ADD COLUMN invoice_info JSONB;                              -- MST/tên đơn vị lưu để lần sau tự điền
```
Settings mới: `einvoice_mode` (OFF|ALL|ON_REQUEST, mặc định OFF), `einvoice_provider`, `einvoice_env` (sandbox|prod), `einvoice_token` (secret), `einvoice_provider_account_id`, `einvoice_template_code`, `einvoice_series` (`C26` → tính từ năm), `einvoice_start_date`, `einvoice_model` (CASH_REGISTER|CODED|ENTERPRISE); flag `einvoice`. `settings/public` KHÔNG lộ các khóa này.

## 7. Quy tắc nghiệp vụ
- **BR-26 Khi nào lập**: POS: ngay khi đơn COMPLETED và đã thu tiền (đơn ghi nợ lập luôn khi bán, theo thời điểm chuyển giao). Web: khi đơn chuyển COMPLETED (đã giao/đã lấy; COD thu tiền). Đơn CANCELLED trước COMPLETED: không lập.
- **BR-27 Người mua**: mặc định "Bán cho người tiêu dùng". Có MST/tên đơn vị khi khách yêu cầu (nhập ở POS hoặc form đặt hàng web, lưu `customers.invoice_info`). SĐT/tên khách thường không đưa vào hóa đơn trừ khi khách muốn.
- **BR-28 Dòng hàng**: tên SP + đơn vị bán (Lon/Thùng), số lượng, đơn giá thực thu sau khuyến mãi/voucher/điểm (chiết khấu tách `line_type=3` hoặc phân bổ vào đơn giá, chốt theo yêu cầu thuế); quà tặng `line_type=2` giá 0 chỉ khi nhà cung cấp cho phép; tổng hóa đơn **luôn bằng `orders.total`** (kiểm trước khi gửi, lệch → NEEDS_ACTION, không gửi). Thanh toán `payment_method`: TM/CK/TM+CK (ghi nợ → `KHAC`).
- **BR-29 Trả hàng** (kết nối B-07): trả **toàn bộ** → hóa đơn thay thế bằng 0 đồng hoặc điều chỉnh giảm toàn bộ (kiểu nào nhà cung cấp chấp nhận cho hóa đơn máy tính tiền, chốt ở E-01 cùng kế toán); trả **một phần** → hóa đơn **thay thế** với dòng hàng còn lại; mỗi `order_returns` sinh 1 bản ghi `einvoices` kind REPLACE/ADJUST, `parent_id` = hóa đơn gốc, ngày lập = ngày xử lý. Chưa ISSUED thì chỉ cần hủy bản ghi PENDING (không gọi nhà cung cấp) và tạo lại.
- **BR-30 Sửa thông tin người mua sau khi đã lập**: lập hóa đơn thay thế (OWNER, có audit); giới hạn 1 lần thay thế/hóa đơn theo nhà cung cấp, sau đó điều chỉnh.
- **BR-31 Quyền**: OWNER xem tất cả/thử lại/thay thế; STAFF chỉ xem trạng thái hóa đơn của đơn và in lại bill.

## 8. API (thêm vào openapi 0.8.0 bởi TASK-B-31; tag `einvoice`)
| Method + path | Quyền | Mô tả |
|---|---|---|
| `GET /orders/{id}/einvoice` | OWNER/STAFF | `{status, invoice_no, series, lookup_code, lookup_url, pdf_available, last_error?}`; 404 nếu chưa có |
| `POST /orders/{id}/einvoice` | OWNER/STAFF | Body `{buyer?}` yêu cầu xuất (mode ON_REQUEST) hoặc cập nhật người mua khi còn PENDING; Idempotency-Key; 409 nếu đã ISSUED (dùng replace) |
| `POST /einvoices/{id}/retry` | OWNER | Thử lại FAILED/NEEDS_ACTION |
| `POST /einvoices/{id}/replace` | OWNER | Body `{buyer?, reason}`, tạo REPLACE |
| `GET /einvoices` | OWNER | Lọc `status,from,to,q`, cursor; đếm theo trạng thái |
| `GET /einvoices/{id}/pdf` | OWNER/STAFF | Proxy PDF (ẩn token nhà cung cấp), cache 1 giờ |
| `GET /reports/einvoice` | OWNER | Số HĐ phát hành/ngày, tổng tiền, chưa phát hành, hạn mức còn lại |
| `GET /store/orders/{code}/einvoice` | công khai theo mã đơn + 4 số cuối SĐT (giống tra cứu đơn hiện có) | Trả `lookup_url` để khách tải hóa đơn |
Mã lỗi: `EINVOICE_NOT_ENABLED` 409, `EINVOICE_ALREADY_ISSUED` 409, `EINVOICE_NEEDS_ACTION` 409, `EINVOICE_AMOUNT_MISMATCH` 422. Event outbox: `einvoice.issued`, `einvoice.failed`, `einvoice.quota_low`.
Mở rộng contract hiện có: `Order.einvoice` (status + lookup_url) trong `GET /orders/{id}`; `POST /pos/orders` nhận `einvoice: {wanted, buyer}`; `POST /store/orders` nhận `einvoice_buyer` (tuỳ chọn).

## 9. UI
- **POS thanh toán**: hàng "Xuất hóa đơn" (bật sẵn ở mode ALL; công tắc ở ON_REQUEST); nút "Nhập MST/Tên công ty" (tra khách có `invoice_info`); sau khi trả tiền chip trạng thái: `Đang phát hành…` → `Đã có HĐ 000123` / `Lỗi, sẽ thử lại` (không chặn bán đơn kế tiếp).
- **Bill K80/K58** (mở rộng B-17): thêm dòng "HĐĐT: Ký hiệu C26TMS, số 000123" + "Mã tra cứu: …" + QR `lookup_url` thay cho vị trí phụ nếu có; in ngay (chờ tối đa 3s cho ISSUED), nếu chưa kịp in "HĐĐT sẽ gửi qua Zalo/tra cứu theo mã đơn" và có nút "In lại" cập nhật khi đã có. Cấu hình bật/tắt trong `receipt` settings.
- **Chi tiết đơn (POS/Admin)**: khối Hóa đơn (trạng thái, số, tải PDF, "Thay thế"/"Thử lại" cho OWNER).
- **Admin → Hóa đơn điện tử**: bảng + bộ lọc trạng thái, thẻ số "Cần xử lý", hạn mức còn lại, nút thử lại hàng loạt. Cài đặt: chọn mode/nhà cung cấp/môi trường, nhập token, nút "Kiểm tra kết nối" (gọi `provider-accounts`/`usage`).
- **Storefront thành công/tra cứu đơn**: ô "Cần hóa đơn công ty?" (MST, tên, địa chỉ, email); sau khi COMPLETED hiện link tải hóa đơn; tin Zalo Bot/Messenger kèm link (không dùng ZNS có phí).
- Mọi màn responsive 390/768/1366 (M-01..M-06).

## 10. Phiếu và ước lượng
| ID | Task | Est | Phụ thuộc |
|---|---|---|---|
| E-01 | Chủ shop + Claude: xác nhận loại hình/mô hình, đăng ký thuế, mua gói, lấy token sandbox+prod; PoC gọi sandbox (create→issue→check→replace→PDF), chốt (a)(b)(c) mục 3 | 1 (0,5 của dev) | — |
| B-31 | Lõi `internal/einvoice`: migration 0300, Provider + driver `mock`, worker/retry/reconcile, settings, API + openapi 0.8.0, báo OWNER | 3 | B-05, outbox I-02 |
| B-34 | Driver `sepay` + test sandbox thật (contract test cờ `-tags=sandbox`), map lỗi, Usage, Download | 1,5 | B-31, E-01 |
| B-32 | Nối checkout POS + đơn web COMPLETED + `Order.einvoice` + khách `invoice_info` + public lookup | 1,5 | B-31, B-09/B-10 |
| B-33 | Trả hàng → REPLACE/ADJUST (BR-29), thay thế thủ công, báo cáo `/reports/einvoice` | 1,5 | B-31, B-07 |
| F-31 | POS: công tắc/nhập MST, chip trạng thái, bill K80/K58 (template B-17), chi tiết đơn | 1,5 | B-32 |
| F-32 | Admin: trang HĐĐT, Cài đặt, storefront form + link tải | 2 | B-31, B-32 |
| T-31 | Test E2E sandbox (đơn POS/web/trả hàng), UAT với dữ liệu thật ở sandbox, chuyển prod | 1 | tất cả |
Tổng ≈ **12 ngày công**, ≤ 2 agent song song theo quy tắc token (BE: B-31 → B-34/B-32 → B-33; FE: F-31, F-32 sau BE 2 ngày).

**Chèn lịch (go-live 10/01, freeze 06/01):**
- 11–18/12: E-01 (người dùng đăng ký + mua gói; dev PoC sandbox 0,5d). **Đường găng của chủ shop: phải có token prod trước 02/01.**
- 21–26/12 (W3): B-31 + B-34 (sau backend lô 6/7 hiện tại).
- 28/12–02/01 (W4): B-32, B-33, F-31 song song; F-32.
- 04–05/01: T-31 trên sandbox; 06/01 freeze; 07–08/01 UAT trên sandbox (không gửi thuế), **chuyển token prod tối 09/01 cùng cut-over**; bật cờ `einvoice` + `einvoice_start_date` = 10/01.
- Ngày cut-over, hóa đơn đầu tiên: kiểm lỗi `INVOICE_DATE_BEFORE_TAX_APPROVAL`/`REGISTRATION_NOT_TAX_APPROVED` (chỉ báo ở prod) nên đăng ký thuế phải được **chấp nhận** từ trước; thử 1 hóa đơn thật 1.000đ ngày 09/01.
- Nếu trễ: tắt cờ `einvoice` và vẫn go-live (đơn bù bằng reconcile khi bật; kiểm tra với thuế về thời hạn được lập chậm). Không chặn go-live.

## 11. Việc của chủ shop (theo thứ tự)
1. Cho biết: shop là **hộ kinh doanh** hay công ty; MST; doanh thu năm gần nhất; **số đơn/ngày** (Q18).
2. Hỏi **thuế cơ sở/kế toán**: bán lẻ cho người tiêu dùng có bắt buộc xuất cho mọi lần bán không (hóa đơn từ máy tính tiền), và xử lý trả hàng (thay thế hay điều chỉnh).
3. Chuẩn bị CCCD người đại diện (xác thực sinh trắc học/VNeID theo yêu cầu thuế) và thông tin địa điểm kinh doanh.
4. Mua gói tại SePay eInvoice (đề xuất bắt đầu gói 3K–5K nếu xuất mọi đơn), đăng ký sử dụng HĐĐT Mẫu 01/ĐKTĐ-HĐĐT qua SePay, mua chữ ký số HSM nếu loại hóa đơn yêu cầu; chờ thuế chấp nhận (~1 ngày làm việc).
5. Lấy **token sandbox ngay** (cho dev) và **token production** sau khi thuế chấp nhận; đặt vào Cài đặt/`/etc/symaishop/env` (không gửi qua chat).
6. Cho phép tắt/bật cờ và duyệt mẫu bill K80 mới.

## 12. Rủi ro
| Rủi ro | Giảm thiểu |
|---|---|
| Hiểu sai loại hóa đơn (máy tính tiền vs có mã) | E-01 chốt trước khi viết driver; `einvoice_model` cấu hình được |
| Nhà cung cấp chậm/sập lúc bán | Hàng đợi bất đồng bộ, POS không chờ; reconcile |
| Hết gói hóa đơn giữa ngày | Cảnh báo < 10%/100 HĐ, `NEEDS_ACTION` không retry mù |
| Lệch tổng tiền do khuyến mãi/quà/điểm | Kiểm `Σ dòng = orders.total` trước khi gửi; test dữ liệu khuyến mãi phức tạp |
| Phụ thuộc 1 nhà cung cấp | Provider interface + Tingee/Viettel làm phương án B |
| Giá/tính năng trang công khai khác báo giá | E-01 xác nhận bằng văn bản; mục 4 chỉ là ước tính |
