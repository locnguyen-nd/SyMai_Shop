# Business Requirements — Sỹ Mai Shop (v0.5)

> Agent: plan · Ngày: 2026-12-06 · Trạng thái: DRAFT chờ duyệt

## 1. Bối cảnh & mục tiêu
- Cửa hàng bán lẻ sữa, bỉm, mẹ & bé; 1 điểm bán (giả định A1), đang dùng KiotViet.
- Mục tiêu: thay KiotViet hoàn toàn trong 3 tuần; tự chủ dữ liệu; chi phí ~150k/tháng; thêm kênh online + thông báo Zalo/Messenger.

| KPI | Mục tiêu |
|---|---|
| Thời gian lên 1 đơn POS (5 SP, quét mã) | ≤ 20 giây |
| Độ trễ API POS (quét mã, thanh toán) p95 | < 150 ms |
| Sai lệch tồn kho sau kiểm kê | 0 do lỗi hệ thống |
| Thông báo đơn online tới chủ shop | < 10 giây (p95) |
| Storefront LCP trên 4G | < 2,5 s |
| RPO / RTO | ≤ 24h (backup đêm) + WAL tùy chọn / ≤ 2h |

## 2. Actor & vai trò
| Role | Quyền chính |
|---|---|
| `OWNER` (chủ shop) | Toàn quyền: giá nhập/lãi, báo cáo, sổ quỹ, cài đặt, người dùng, thiết bị, điều chỉnh tồn, hủy/xóa chứng từ, duyệt giảm giá/bán dưới vốn (nhập PIN). |
| `STAFF` (nhân viên) | Bán hàng, thu tiền, ghi nợ trong hạn mức, đổi trả theo hóa đơn, xử lý đơn web, nhập hàng (tạo phiếu; giá nhập chỉ thấy lúc nhập), kiểm kho, xem tồn/cận date/khách. **Không** thấy giá vốn, lãi, sổ quỹ, cài đặt; không điều chỉnh tồn, không hủy chứng từ đã hoàn tất; giảm giá ≤ hạn mức của mình, vượt → cần PIN OWNER. |
| `CUSTOMER` (khách web) | Xem SP, đặt đơn không cần tài khoản, tra đơn bằng mã đơn + SĐT. |

## 3. Yêu cầu chức năng

### A. Sản phẩm, đơn vị, kho, hạn dùng
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| A-01 | Danh mục SP: thương hiệu, nhóm hàng, độ tuổi (0-6M, 6-12M, 1-3Y, 3Y+), size/quy cách, thuộc tính tự do (JSONB). | Must |
| A-02 | Nhãn nổi bật (Date xa, Tặng quà, Giá thùng tiết kiệm) — gán tay hoặc tự tính "Date xa" từ lô có hạn xa nhất còn tồn. | Should |
| A-03 | Tồn kho theo **đơn vị gốc** (Lon/Bịch/Hộp). Mỗi SP khai báo nhiều đơn vị bán (Thùng=6, Lốc=4, Combo 2) với **mã vạch riêng + giá riêng**. | Must |
| A-04 | Nhập hàng (phiếu nhập): nhà cung cấp, số lô, HSD, giá nhập, số lượng theo bất kỳ đơn vị → quy đổi về gốc. | Must |
| A-05 | Dashboard: SP dưới tồn tối thiểu; lô cận date < 90 ngày (đỏ) và < 180 ngày (vàng); lô đã hết hạn (khóa bán). | Must |
| A-06 | Kiểm kê, điều chỉnh tồn theo lô (lý do bắt buộc, OWNER duyệt). | Must |
| A-07 | Ảnh SP lưu R2, resize WebP. | Must |
| A-08 | Nhà cung cấp & công nợ nhà cung cấp. | Could (W3 nếu kịp) |

### B. POS tại quầy
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| B-01 | Quét mã vạch (máy quét USB = bàn phím) → thêm dòng đúng đơn vị + giá. Quét lại cùng mã → +1. | Must |
| B-02 | Tìm không dấu, viết tắt: "mej 0" → "Sữa Meiji số 0 800g" (pg_trgm + unaccent, < 50 ms). | Must |
| B-03 | Thanh toán **FEFO** trong 1 transaction, khóa lô `FOR UPDATE`, không bán lô hết hạn, không âm kho. | Must |
| B-04 | Thanh toán: tiền mặt (tiền thừa), VietQR động (số tiền + mã đơn), ghi nợ khách quen, **thanh toán kết hợp** (một phần TM + CK). | Must |
| B-05 | Giảm giá dòng / giảm giá đơn (STAFF có hạn mức %, vượt → cần PIN OWNER; xem O-04). | Should |
| B-06 | In hóa đơn K80/K58 có QR Zalo/Messenger. Máy quầy desktop: in qua trình duyệt (window.print, CSS @page) HOẶC qua hàng đợi in (mục N). Từ điện thoại: xem mục N. | Must |
| B-07 | Trả hàng / hủy đơn: hoàn kho **đúng lô đã xuất**, hoàn tiền / giảm nợ. | Must |
| B-08 | Chuông + popup đơn online mới trên POS (SSE). | Must |
| B-09 | Ca làm việc: mở ca (tiền đầu ca), đóng ca (đối soát TM) — xem O-01. | Must (v0.5) |
| B-10 | Treo đơn (giữ nhiều giỏ song song). | Should |

### C. Storefront
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| C-01 | Mobile-first, lọc theo hãng, độ tuổi, size, khoảng giá; tìm không dấu. | Must |
| C-02 | Nút nổi Zalo + Messenger (deep link kèm tên SP đang xem). | Must |
| C-03 | Checkout 1 bước: Tên, SĐT, Giao tận nơi (địa chỉ, miễn phí giao hàng) / Lấy tại shop, COD / VietQR. Không tài khoản. | Must |
| C-04 | Trang thành công: mã đơn, VietQR (nếu CK), nút "Gửi mã đơn qua Zalo/Messenger". | Must |
| C-05 | Tra cứu đơn bằng mã đơn + 4 số cuối SĐT. | Should |
| C-06 | Hiển thị "Còn hàng/Hết hàng" (không hiển thị số tồn chính xác). | Must |
| C-07 | Chống spam đơn: Cloudflare Turnstile + rate limit theo IP/SĐT. | Must |

### D. Đơn hàng & thông báo
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| D-01 | Vòng đời đơn online: `NEW → CONFIRMED → PACKING → SHIPPING/READY_PICKUP → COMPLETED`; `CANCELLED` từ NEW/CONFIRMED. | Must |
| D-02 | Đơn online **giữ chỗ tồn (reservation)** khi tạo, **trừ kho FEFO** khi CONFIRMED→PACKING; hết hạn giữ chỗ 24h nếu chưa xác nhận. | Must |
| D-03 | Thông báo đơn mới → Messenger + Zalo của chủ shop, có retry, không chặn API. | Must |
| D-04 | ZNS xác nhận đơn/giao hàng cho khách (bật/tắt theo cấu hình, vì có phí). | Should |
| D-05 | Đối soát chuyển khoản tự động qua webhook ngân hàng (Casso/SePay) — xem O-02. | Must (v0.5) |

### E. Khách hàng & công nợ
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| E-01 | Khách định danh bằng SĐT (chuẩn hóa E.164 → `84…`). Đơn web tự gộp vào khách cùng SĐT. | Must |
| E-02 | Sổ công nợ dạng ledger (phát sinh nợ, thu nợ), số dư = SUM; hạn mức nợ theo khách. | Must |
| E-03 | Thu nợ tại POS (TM/CK), in phiếu thu. | Must |
| E-04 | Lịch sử mua, tổng chi tiêu, điểm tích lũy — xem O-10. | Must (v0.5) |

### F. Báo cáo
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| F-01 | Doanh thu theo ngày/kênh/phương thức thanh toán. | Must |
| F-02 | Lãi gộp theo **giá vốn thực tế của lô** đã xuất. | Must |
| F-03 | Top SP, tồn kho giá trị, hàng chậm bán. | Should |
| F-04 | Xuất Excel. | Could |

### H. Marketing & nội dung (kênh kéo khách) — thêm v0.2
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| H-01 | Trang chủ mobile: banner hero (nhiều slide, có lịch chạy), cam kết (chính hãng, date xa, giao 2h, đổi trả), danh mục nhanh, chọn theo tuổi bé, combo tiết kiệm, bán chạy, bài viết mới, thông tin shop + bản đồ. | Must |
| H-02 | Thanh điều hướng dưới: Trang chủ · Danh mục · Khuyến mãi · Kiến thức · Giỏ. | Must |
| H-03 | Chương trình khuyến mãi có thời gian chạy: giá KM theo đơn vị bán, quà tặng kèm, combo. Áp dụng tự động cho web (và POS nếu chọn kênh). | Must |
| H-04 | Flash sale **mức đơn giản**: chọn SP/đơn vị, giá sale, số suất, giờ bắt đầu–kết thúc; đồng hồ đếm ngược; hết suất hoặc hết giờ tự về giá thường. | Must (v0.3, go-live 10/01/2027, có feature flag) |
| H-05 | Voucher **mức đơn giản**: 2 loại (% có trần / số tiền; không có freeship vì shop không thu phí ship), đơn tối thiểu, tổng lượt, lượt/SĐT, hạn dùng; nhập ở checkout web và POS. Admin tạo bằng 1 form, xem số lượt đã dùng. | Must (v0.3, go-live 10/01/2027, có feature flag) |
| H-06 | Blog kiến thức: danh mục (chọn sữa, chọn bỉm, ăn dặm, mẹ bầu, sức khỏe bé), mục lục, gắn sản phẩm có nút Mua, chia sẻ Zalo/Facebook, cảnh báo y tế. Soạn Markdown trong Admin, lên lịch đăng. | Must |
| H-07 | Trang giới thiệu & chính sách (đổi trả, giao hàng, bảo mật) quản lý trong Admin. | Must |
| H-08 | SEO: trang SP/bài viết/khuyến mãi render sẵn HTML (SSG), title/description, Open Graph (ảnh khi chia sẻ Zalo/Facebook), schema.org Product/Article/LocalBusiness, sitemap.xml, URL tiếng Việt không dấu. | Must |
| H-09 | Đo nguồn đơn: lưu UTM + bài viết dẫn tới đơn (`orders.utm`); báo cáo đơn theo nguồn. | Should |
| H-10 | Khối kêu gọi tham gia nhóm Zalo / follow OA (link cấu hình trong Cài đặt). | Should |

### I. Thành viên & tích điểm theo SĐT — v0.3
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| I-01 | Khách tự động là thành viên khi có SĐT (POS hoặc đơn web), không cần đăng ký. | Must |
| I-02 | Tích điểm khi đơn **COMPLETED**: `floor(tiền thực trả ÷ earn_unit) × hệ số hạng` (mặc định earn_unit = 10.000đ → 1 điểm). Không tính phí ship, phần trả bằng điểm, dòng quà tặng. | Must |
| I-03 | Đổi điểm tại POS và web: 1 điểm = `redeem_value` đ (mặc định 100đ), tối đa `redeem_max_pct` (mặc định 50%) giá trị đơn. Web không có OTP ở v1: khách xác minh bằng 4 số cuối SĐT + mã một đơn cũ (giả định A11). | Must |
| I-04 | Hạng theo **chi tiêu 12 tháng gần nhất**: Thành viên / Bạc / Vàng / Kim cương (ngưỡng & hệ số cấu hình). Tính lại hằng đêm; lên hạng ngay khi đạt. | Must |
| I-05 | Trả hàng/hủy đơn → trừ lại điểm đã cộng; hoàn điểm đã dùng. Điểm âm cho phép (chặn đổi tiếp). | Must |
| I-06 | Điểm hết hạn sau 12 tháng kể từ khi cộng (job hằng đêm). | Should |
| I-07 | Web: trang "Điểm của tôi" tra bằng SĐT + mã đơn gần nhất (không tài khoản). POS: hiện hạng + điểm khi chọn khách; in điểm trên hóa đơn. | Must |
| I-08 | Migrate điểm hiện có từ KiotViet (nếu có) thành dòng OPENING. | Must |

### J. Kiểm kho bằng điện thoại — v0.3
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| J-01 | Tạo phiên kiểm kê theo phạm vi (tất cả / nhóm / hãng / vị trí kệ); hệ thống chụp **snapshot tồn theo lô** lúc bắt đầu. Vẫn bán hàng bình thường trong lúc kiểm. | Must |
| J-02 | Nhiều nhân viên cùng đếm trên điện thoại: quét mã bằng **camera** (hoặc máy quét Bluetooth), chọn lô/HSD có sẵn hoặc thêm lô mới, nhập SL theo đơn vị bất kỳ (tự quy đổi về gốc). Quét lại cùng lô → cộng dồn, có hoàn tác. | Must |
| J-03 | Bảng lệch theo lô: `hệ thống dự kiến = snapshot + biến động từ lúc snapshot`, `lệch = đã đếm − dự kiến`, giá trị lệch theo giá vốn lô; lọc thừa/thiếu/chưa đếm. | Must |
| J-04 | Duyệt (OWNER) → sinh `stock_adjustments(kind=STOCKTAKE)` theo từng lô, ghi sổ cái. Lô chưa đếm trong phạm vi: chọn "giữ nguyên" hoặc "đặt về 0". | Must |
| J-05 | Dùng cho cut-over go-live (gán HSD thật cho lô `KV-OPENING`). | Must |

### K. Nhà cung cấp & công nợ NCC — v0.3
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| K-01 | Sổ công nợ NCC dạng ledger: phiếu nhập hoàn tất → tăng nợ phải trả (tổng − đã trả); phiếu chi trả NCC → giảm; trả hàng NCC → giảm; số dư đầu kỳ từ KiotViet. | Must |
| K-02 | Phiếu chi trả NCC (TM/CK, gắn 1 hoặc nhiều phiếu nhập hoặc trả chung); danh sách NCC đang nợ, tuổi nợ (0–30/31–60/>60 ngày). | Must |
| K-03 | Trả hàng NCC theo lô (hàng lỗi/cận date được đổi) → trừ kho đúng lô + giảm nợ. | Should |

### L. Báo cáo lãi gộp theo lô — v0.3
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| L-01 | Lãi gộp theo **lô**: SL bán, doanh thu phân bổ (`line_total × base_qty_lô ÷ base_qty_dòng`), giá vốn lô, lãi, % biên; lọc thời gian/SP/hãng/NCC. | Must |
| L-02 | Tổng hợp theo SP, nhóm, hãng, kênh (POS/Web), chương trình KM; trừ hàng trả lại. | Must |
| L-03 | Cảnh báo lô có biên âm (bán dưới giá vốn, thường do xả cận date). Xuất Excel. | Should |

### M. Responsive — áp dụng TOÀN BỘ giao diện (v0.3)
| ID | Yêu cầu |
|---|---|
| M-01 | Mọi màn hình (POS, Admin, Storefront, kiểm kho) dùng được trên **điện thoại 360px → desktop 1920px**. Breakpoint Tailwind: `sm 640`, `md 768`, `lg 1024`, `xl 1280`. Mobile-first. |
| M-02 | POS: desktop 2 cột (giỏ + thanh toán); tablet dọc/điện thoại 1 cột, tổng tiền + nút Thanh toán dính đáy, giỏ cuộn; quét bằng camera hoặc máy quét Bluetooth; phím tắt chỉ trên desktop. |
| M-03 | Admin: sidebar → menu đáy/drawer dưới `lg`; bảng dữ liệu → danh sách thẻ dưới `md` (cột chính + nút hành động), bảng rộng cuộn ngang trong khung. Form 1 cột trên điện thoại. |
| M-04 | Vùng chạm ≥ 44px, chữ ≥ 14px (POS ≥ 16px), không hover-only; input dùng `inputmode` phù hợp (số, tel). |
| M-05 | Kiểm thử bắt buộc ở 3 viewport: 390×844 (iPhone), 768×1024 (tablet), 1366×768 (máy quầy) trên Chrome + Safari iOS; Playwright chạy E2E ở cả 3. |
| M-06 | PWA cài được lên màn hình chính (POS/Admin/kiểm kho); in hóa đơn từ điện thoại theo mục N. |

### N. In ấn từ điện thoại — v0.4
Chủ shop và nhân viên thao tác chủ yếu bằng điện thoại, nên in phải làm được từ điện thoại (Android và iOS), không phụ thuộc máy tính quầy.

| ID | Yêu cầu | Mức |
|---|---|---|
| N-01 | **Máy in mạng (LAN/Wi-Fi) qua Print Agent:** bấm In trên điện thoại → backend tạo `print_job` → Print Agent (chương trình nhỏ chạy trên PC quầy hoặc mini-PC trong LAN) kéo job qua HTTPS và gửi RAW TCP :9100 tới máy in. Chạy được trên cả Android lẫn iOS vì điện thoại chỉ gọi API. | Must |
| N-02 | **Máy in Bluetooth BLE trên Android:** in trực tiếp từ PWA bằng Web Bluetooth (Chrome Android). Ghép cặp một lần mỗi máy điện thoại. | Must (flag `print_ble`) |
| N-02b | **Máy in Bluetooth Classic (SPP) trên Android:** Web Bluetooth không hỗ trợ, nên PWA chuyển byte ESC/POS sang app **RawBT** (miễn phí) bằng liên kết `rawbt:` (hoặc chia sẻ file nếu payload quá lớn); RawBT giữ ghép cặp và in. Cần PoC kích thước payload (ảnh raster) trong W1. | Must (flag `print_rawbt`) |
| N-03 | **iOS + máy in Bluetooth:** iOS không có cách in Bluetooth trực tiếp từ PWA cho cả BLE lẫn Classic. Safari không hỗ trợ Web Bluetooth, nên dùng một trong: (a) in qua máy in mạng N-01; (b) mở trong trình duyệt Bluefy; (c) nút "Chia sẻ PDF/ảnh" tới app của hãng máy in; (d) AirPrint nếu máy in hỗ trợ. Phương án khuyến nghị là (a). | Must (a), tùy chọn còn lại |
| N-04 | **Dự phòng luôn có:** nút "Chia sẻ/Tải hóa đơn" (ảnh PNG 58/80mm + PDF) và gửi hóa đơn cho khách qua Zalo/Messenger; in bằng trình duyệt (`window.print`) vẫn dùng được trên desktop. | Must |
| N-05 | Backend render hóa đơn **một lần** thành ESC/POS dạng ảnh raster (576 chấm cho K80, 384 chấm cho K58) để in đúng tiếng Việt trên mọi máy in; điện thoại và agent chỉ truyền byte. In lại cho kết quả giống hệt. | Must |
| N-06 | Quản lý máy in ở Cài đặt: thêm/sửa máy in (loại, khổ giấy, IP:port hoặc tên BLE), in thử, chọn máy mặc định, xem trạng thái agent (online/offline, lần cuối thấy). | Must |
| N-07 | Hàng đợi bền: job lỗi tự thử lại tối đa 3 lần (cách 5s, 15s, 60s), sau đó báo FAILED trên điện thoại kèm nút "In lại"/"Chia sẻ thay thế". Idempotency: bấm đúp không in 2 bản. | Must |
| N-08 | Tự động in: tùy chọn theo máy in, vd tự in phiếu soạn hàng khi đơn web được xác nhận. Có thêm in tem giá/mã vạch cho SP không có mã (Code128 nội bộ) và báo cáo chốt ngày. | Should (tem, báo cáo), Must (hóa đơn) |

### O. Bổ sung v0.5 — chủ shop chốt 06/12/2026
Cột "Hợp nhất" cho biết mục đã có một phần trong spec (không làm lại, chỉ nâng cấp). Cột "Giai đoạn": **T1** = phải xong trước cut-over dù chọn lịch nào; **T2** = làm trước go-live nếu lịch dời sang 10/01/2027, nếu không thì ngay sau go-live; **T3** = sau cùng, có feature flag.

| ID | Yêu cầu | Hợp nhất | GĐ |
|---|---|---|---|
| O-01 | **Chốt ca & đối soát tiền két:** mở ca nhập tiền đầu ca; đóng ca nhập tiền đếm được (có thể nhập theo mệnh giá). Hệ thống tính `expected_cash` = đầu ca + tiền mặt thu − hoàn tiền mặt − chi tiền mặt trong ca; hiển thị chênh lệch, bắt buộc ghi lý do nếu lệch ≠ 0; OWNER thấy ca lệch. In/gửi Zalo báo cáo ca. | B-09, `shifts` | T1 |
| O-02 | **Đối soát chuyển khoản tự động:** webhook SePay/Casso tự khớp theo mã đơn trong nội dung CK → ghi thanh toán, đơn web tự sang trạng thái đã trả; sai nội dung/thừa/thiếu → vào hàng đợi "CK chưa gán" cho nhân viên gán tay vào đơn hoặc ghi nợ khách. Mọi giao dịch idempotent theo id nhà cung cấp. | D-05, B-08, `bank_transactions` | T1 |
| O-03 | **Đổi trả theo hóa đơn:** tìm hóa đơn bằng mã đơn, quét mã/QR trên hóa đơn, SĐT hoặc ngày; chọn dòng + số lượng trả; hệ thống hoàn kho **đúng lô đã xuất**, hoàn tiền (TM/CK) hoặc giảm nợ, hoàn/trừ điểm tương ứng; đổi hàng = trả + bán mới trong cùng thao tác. Hóa đơn quá hạn đổi trả (cấu hình, mặc định 30 ngày) cần PIN OWNER. | B-07 | T1 |
| O-04 | **Chặn bán dưới giá vốn & duyệt giảm giá lớn:** (a) POS cảnh báo và **chặn** dòng có đơn giá < giá vốn lô FEFO sẽ xuất, trừ khi OWNER nhập PIN (ghi `order_items.sold_below_cost`, `orders.approved_by`, lý do); (b) giảm giá tay vượt `users.max_discount_pct` của người bán cần PIN OWNER; (c) mọi lần duyệt ghi audit. Khuyến mãi/flash sale do OWNER tạo không bị chặn nhưng cảnh báo biên âm khi tạo. | B-05, `/auth/verify-pin` | T1 |
| O-05 | **Màn hình chính trên điện thoại:** 1 màn, nút lớn **Bán hàng · Nhập hàng · Kiểm kho · Đơn web** (kèm số đếm: đơn web chờ, lô cận date), OWNER thêm **Báo cáo · Sổ quỹ · Cài đặt**. Mỗi người dùng chọn **màn hình mặc định khi mở app** (`users.default_screen`: Màn chính, POS, Nhập hàng, Kiểm kho, Đơn web, Tổng quan); OWNER đặt mặc định cho nhân viên, nhân viên tự đổi được. | M-01..M-06 | T1 |
| O-06 | **Quét mã lạ → tạo sản phẩm nhanh:** quét/nhập mã chưa có → hộp thoại 1 bước: tên, đơn vị gốc, giá bán, (tuỳ chọn) giá vốn, **chụp ảnh bằng camera** (resize ở client, upload R2). Sản phẩm vào bán được ngay, gắn `needs_review` (thiếu hãng/nhóm/độ tuổi/giá vốn) và hiện trong danh sách "Cần bổ sung" của OWNER. STAFF được tạo nhanh nhưng không sửa sau đó. | A-01 | T2 |
| O-07 | **Gợi ý khi nhập hàng theo lần nhập trước:** chọn SP + NCC → tự điền đơn vị, giá nhập, số lô dạng quy ước và HSD = hôm nay + số ngày hạn dùng lần trước (`v_last_receipt_item`); luôn sửa được, cảnh báo nếu giá nhập lệch > 10% so với lần trước. | A-04 | T2 |
| O-08 | **Chụp ảnh phiếu/hóa đơn NCC → phiếu nhập NHÁP:** chụp 1–5 ảnh → dịch vụ vision/OCR chi phí thấp đọc NCC, từng dòng (tên, SL, ĐVT, giá, lô, HSD) → khớp sản phẩm theo mã vạch/tên (pg_trgm) → tạo **phiếu nhập DRAFT** + màn hình rà soát: dòng khớp (xanh), dòng cần chọn SP (vàng, có nút "Tạo SP nhanh"), dòng thiếu lô/HSD (đỏ). **Không bao giờ tự hoàn tất**; người dùng sửa và bấm Xác nhận. Hạn mức ảnh/ngày cấu hình; lỗi/timeout → báo và cho nhập tay. | A-04 | T3 (flag `ocr_receipt`) |
| O-09 | **Đăng nhập nhanh bằng PIN cho nhân viên:** OWNER đăng ký thiết bị tin cậy 1 lần (đăng nhập mật khẩu → "Tin cậy thiết bị này"); sau đó nhân viên chọn tên + nhập PIN 4–6 số. PIN chỉ hợp lệ trên thiết bị đã đăng ký; sai 5 lần khóa 15 phút; OWNER thu hồi thiết bị/đặt lại PIN. OWNER luôn có thể đăng nhập bằng mật khẩu. | ADR-7 | T1 |
| O-10 | **Lịch sử mua của khách khi quét/nhập SĐT:** POS hiện tên, hạng/điểm, nợ, 5 đơn gần nhất, SP hay mua (top 5, có nút thêm nhanh vào giỏ), lần mua cuối. Dùng cho cả web admin khi xử lý đơn. | E-04 | T1 |
| O-11 | **Tìm kiếm POS ưu tiên hàng bán chạy:** điểm xếp hạng = độ khớp (B-02) kết hợp `product_stats.qty_30d` (log-scale) và còn tồn; hàng hết tồn xuống cuối. Giữ p95 < 50 ms. | B-02 | T1 |
| O-12 | **Điểm chỉ cộng khi đơn COMPLETED**, không cộng lúc đặt web; đơn hủy/hoàn trả đảo điểm (REVERSE). | I-01, BR-14 | đã có |
| O-13 | **Sổ quỹ thu chi ngoài bán hàng & lãi thực:** ghi **chi biến động** (ship, quảng cáo, sửa chữa…) và **chi định kỳ** (thuê mặt bằng, điện, nước, internet, lương…) theo danh mục; định kỳ **tự sinh** theo lịch (ngày/tháng hoặc tuần): loại `auto_post` ghi luôn, loại khác tạo bản **chờ xác nhận số tiền thật** (điện/nước) và nhắc ở "Việc cần làm". Sổ quỹ gộp thu bán hàng, thu nợ, chi NCC và chi khác theo tài khoản Tiền mặt/Ngân hàng. Báo cáo **lãi thực tháng = lãi gộp theo lô + thu khác − chi phí** (trả NCC không tính vì đã nằm trong giá vốn). Chi tiền mặt trong ca trừ vào đối soát két (O-01). Chỉ OWNER. | `payments`, `v_batch_profit` | T2 |
| O-14 | **Hàng cùng loại theo thuộc tính (mã cha nhiều size):** `product_groups` (vd "Bỉm Bobby Fresh") chứa nhiều biến thể (size NB/S/M/L, vị, màu…) — mỗi biến thể vẫn là 1 `products` có SKU, mã vạch, giá, lô riêng. POS tìm ra từng biến thể; storefront hiện 1 trang sản phẩm có chọn size, URL/SEO theo nhóm; importer KiotViet gom theo mã cha/thuộc tính. | A-01 | T2 |
| O-15 | **Đặt hàng NCC từ danh sách sắp hết:** từ "Sắp hết hàng" chọn nhiều SP → hệ thống nhóm theo NCC gần nhất, gợi ý số lượng = tốc độ bán 30 ngày × số ngày muốn cover − tồn − đang đặt; tạo **đơn đặt hàng NCC** (`DRAFT → SENT → PARTIAL/RECEIVED`), gửi bằng văn bản/Zalo/PDF chia sẻ; khi hàng về chọn "Nhận hàng" → tạo **phiếu nhập nháp** điền sẵn từ đơn, nhập lô/HSD/số thực nhận (giao thiếu → đơn PARTIAL). | K-01, A-04 | T2 |
| O-17 | **Cài đặt chỉnh được (không hard-code):** hạn mức giảm giá mặc định của STAFF (mặc định 5%, chỉnh riêng từng người), số ngày cho phép đổi trả (30), hạn mức ảnh OCR/ngày (30), ngưỡng cảnh báo giá nhập lệch (10%), số lần sai PIN và thời gian khóa (5 lần/15'). Chỉ OWNER sửa, ghi audit. | `settings` | T1 |
| O-16 | **Phân quyền tối giản:** chỉ 2 vai trò `OWNER` và `STAFF` (bảng quyền ở mục 2); thay thế MANAGER/CASHIER/WAREHOUSE. Quyền vượt mức giải quyết bằng PIN OWNER chứ không thêm vai trò. | mục 2 | T1 |

### G. Migration KiotViet — xem `docs/07-migration/kiotviet-migration.md`
Must: sản phẩm + đơn vị + mã vạch, tồn kho theo lô, khách hàng, công nợ khách. Should: nhà cung cấp. Won't: lịch sử hóa đơn chi tiết (chỉ lưu file archive).

## 4. Quy tắc nghiệp vụ (Business Rules)
| ID | Quy tắc |
|---|---|
| BR-01 | Tồn gốc = Σ `qty_on_hand` các lô; số lượng bán theo đơn vị U trừ `qty × U.factor` đơn vị gốc. |
| BR-02 | FEFO: chọn lô `expiry_date ASC, received_at ASC`, bỏ lô `expiry_date < today`. 1 dòng đơn có thể tách nhiều lô (`order_item_batches`). |
| BR-03 | Tồn khả dụng web = tồn − tổng reservation còn hiệu lực − **tồn an toàn** (cấu hình, mặc định 0). |
| BR-04 | Giá vốn dòng = Σ (qty lấy từ lô × giá nhập lô / factor). |
| BR-05 | Tiền: số nguyên VND, làm tròn 0 đ; giảm giá % làm tròn xuống đến 100đ (cấu hình). |
| BR-06 | Ghi nợ chỉ cho khách có SĐT; vượt hạn mức → cần PIN OWNER. |
| BR-07 | Hủy đơn đã xuất kho: hoàn đúng lô từ `order_item_batches`; nếu lô đã hết hạn → hoàn vào lô nhưng đánh dấu không bán. |
| BR-08 | Mã đơn: `SM` + `yyMMdd` + 4 số tuần tự trong ngày (vd `SM2612060012`); nội dung CK VietQR = mã đơn. |
| BR-09 | Không xóa cứng chứng từ; chỉ hủy (status) + audit log. |
| BR-10 | Giá áp dụng cho 1 dòng (web): Flash sale còn quota > KM `ITEM_PRICE`/`BUNDLE` priority cao nhất > `web_price` > `price`. Không cộng dồn 2 KM trên 1 dòng. |
| BR-11 | Voucher tính trên tổng sau KM dòng, tối đa 1 voucher/đơn; trừ lượt (`used_count`, `voucher_redemptions`) trong cùng TX tạo đơn; hủy đơn → trả lượt. |
| BR-12 | Flash sale: `sold_qty` tăng trong TX tạo đơn (`CHECK sold_qty <= qty_limit`), hủy đơn → giảm lại. |
| BR-14 | Điểm: sổ cái `loyalty_ledger` (EARN/REDEEM/REVERSE/EXPIRE/OPENING/ADJUST), số dư = SUM; đổi điểm trừ trong cùng TX tạo đơn; tối đa 1 lần đổi/đơn. |
| BR-15 | Thứ tự tính tiền đơn: giá dòng (BR-10) → giảm giá dòng/đơn thủ công → voucher → đổi điểm. Shop KHÔNG thu phí ship (BR-25), nên tổng đơn = tiền hàng sau giảm trừ; điểm tích trên số tiền đó. |
| BR-16 | Kiểm kê: lệch áp dụng theo công thức J-03 để không tính sai do bán trong lúc đếm; 1 SP chỉ thuộc 1 phiên kiểm OPEN tại một thời điểm. |
| BR-17 | Công nợ NCC = Σ `supplier_debt_ledger.amount` (dương = shop nợ NCC). |
| BR-13 | Giá KM lưu snapshot ở `order_items.unit_price` + `promotion_id`; quà tặng là dòng `is_gift=true`, giá 0, vẫn trừ kho FEFO. |
| BR-18 | Bán dưới giá vốn: so sánh đơn giá thực (sau giảm) với giá vốn của lô FEFO sẽ xuất, trong cùng TX; thấp hơn → 403 `APPROVAL_REQUIRED` trừ khi có `approval_token` của OWNER; ghi `sold_below_cost`. |
| BR-19 | Đóng ca: `expected_cash` tính từ `payments` (CASH) + hoàn tiền + `cash_entries` CASH có `shift_id` của ca; `variance = closing_cash − expected_cash` (cột generated); lệch ≠ 0 bắt buộc `variance_reason`. Không sửa ca đã đóng, chỉ OWNER thêm điều chỉnh. |
| BR-20 | PIN: lưu hash (argon2id), chỉ dùng cùng `device_token` hợp lệ; 5 lần sai → khóa 15 phút; thu hồi thiết bị vô hiệu mọi phiên của thiết bị đó. |
| BR-21 | Lãi thực tháng = Σ(revenue − cogs) từ `v_batch_profit` + thu khác − chi phí (`is_opex`); chi định kỳ sinh bằng job hằng ngày, idempotent theo (recurring_id, entry_date). |
| BR-22 | Đơn đặt hàng NCC: PARTIAL khi Σ received_base_qty < Σ base_qty; RECEIVED khi đủ; một phiếu nhập chỉ gắn một `po_id`; tồn "đang đặt" = Σ(base_qty − received_base_qty) của PO SENT/PARTIAL. |
| BR-23 | OCR phiếu nhập: kết quả chỉ tạo `goods_receipts.status=DRAFT`; người dùng xác nhận mới ghi tồn. Ảnh và dữ liệu gửi dịch vụ ngoài chỉ gồm ảnh phiếu, không kèm dữ liệu khách. |
| BR-24 | Biến thể: `(group_id, variant_values)` duy nhất; giá, tồn, lô, mã vạch ở cấp biến thể; trang web nhóm chỉ hiển thị biến thể `is_active`. |
| BR-25 | Shop không thu phí ship ở mọi kênh: `orders.shipping_fee` luôn 0 (cột giữ để tương thích, API không nhận giá trị khác 0), storefront hiển thị "Miễn phí giao hàng", không có voucher freeship. Phí trả shipper là chi phí của shop, ghi ở sổ quỹ (danh mục "Phí ship/vận chuyển"). |
| BR-26 | **Hoàn tiền khi trả hàng có giảm giá cấp đơn** (voucher, điểm đổi, giảm tay trên cả đơn): giảm giá cấp đơn D được phân bổ cho từng dòng theo tỉ lệ giá trị dòng `share_i = floor(D × line_total_i / Σ line_total)`, dòng cuối nhận phần dư. Giá trị hoàn của dòng = `line_total_i − share_i` (phần còn lại sau giảm), tính theo tỉ lệ số lượng trả, làm tròn xuống, lần trả cuối của dòng nhận phần dư. Hệ quả: Σ hoàn của mọi dòng = đúng số khách đã trả; không bao giờ hoàn vượt số đã trả. Điểm thu hồi theo cùng tỉ lệ. Hoàn bằng DEBT mà đơn không có khách → 422. Hoàn TM cần ca đang mở (409 NO_OPEN_SHIFT). |

## 5. Ngoài phạm vi go-live (v1)
Đa chi nhánh, app mobile native, tích hợp đơn vị vận chuyển (GHN/GHTK), hóa đơn điện tử, loyalty phức tạp, sàn TMĐT.

## 6. Giả định — xem `assumptions.md`; câu hỏi mở — `open-questions.md`.
