# Business Requirements — Sỹ Mai Shop (v0.2)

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
| `OWNER` (chủ shop) | Toàn quyền, xem giá nhập/lãi, cấu hình, duyệt điều chỉnh kho, xóa/hủy đơn đã thanh toán. |
| `MANAGER` | Như OWNER trừ cấu hình hệ thống & quản lý user. |
| `CASHIER` | POS bán hàng, thu tiền, ghi nợ (trong hạn mức), xem tồn; không thấy giá nhập. |
| `WAREHOUSE` | Nhập hàng, kiểm kê, xem cận date; không thu tiền. |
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
| A-06 | Kiểm kê, điều chỉnh tồn theo lô (lý do bắt buộc, OWNER/MANAGER duyệt). | Must |
| A-07 | Ảnh SP lưu R2, resize WebP. | Must |
| A-08 | Nhà cung cấp & công nợ nhà cung cấp. | Could (W3 nếu kịp) |

### B. POS tại quầy
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| B-01 | Quét mã vạch (máy quét USB = bàn phím) → thêm dòng đúng đơn vị + giá. Quét lại cùng mã → +1. | Must |
| B-02 | Tìm không dấu, viết tắt: "mej 0" → "Sữa Meiji số 0 800g" (pg_trgm + unaccent, < 50 ms). | Must |
| B-03 | Thanh toán **FEFO** trong 1 transaction, khóa lô `FOR UPDATE`, không bán lô hết hạn, không âm kho. | Must |
| B-04 | Thanh toán: tiền mặt (tiền thừa), VietQR động (số tiền + mã đơn), ghi nợ khách quen, **thanh toán kết hợp** (một phần TM + CK). | Must |
| B-05 | Giảm giá dòng / giảm giá đơn (CASHIER có hạn mức %, vượt → cần PIN quản lý). | Should |
| B-06 | In hóa đơn K80/K58 qua trình duyệt (window.print, CSS @page), có QR Zalo/Messenger. | Must |
| B-07 | Trả hàng / hủy đơn: hoàn kho **đúng lô đã xuất**, hoàn tiền / giảm nợ. | Must |
| B-08 | Chuông + popup đơn online mới trên POS (SSE). | Must |
| B-09 | Ca làm việc: mở ca (tiền đầu ca), đóng ca (đối soát TM). | Should |
| B-10 | Treo đơn (giữ nhiều giỏ song song). | Should |

### C. Storefront
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| C-01 | Mobile-first, lọc theo hãng, độ tuổi, size, khoảng giá; tìm không dấu. | Must |
| C-02 | Nút nổi Zalo + Messenger (deep link kèm tên SP đang xem). | Must |
| C-03 | Checkout 1 bước: Tên, SĐT, Giao tận nơi (địa chỉ) / Lấy tại shop, COD / VietQR. Không tài khoản. | Must |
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
| D-05 | Đối soát chuyển khoản tự động qua webhook ngân hàng (Casso/SePay). | Should (giả định A6) |

### E. Khách hàng & công nợ
| ID | Yêu cầu | Ưu tiên |
|---|---|---|
| E-01 | Khách định danh bằng SĐT (chuẩn hóa E.164 → `84…`). Đơn web tự gộp vào khách cùng SĐT. | Must |
| E-02 | Sổ công nợ dạng ledger (phát sinh nợ, thu nợ), số dư = SUM; hạn mức nợ theo khách. | Must |
| E-03 | Thu nợ tại POS (TM/CK), in phiếu thu. | Must |
| E-04 | Lịch sử mua, tổng chi tiêu, điểm tích lũy. | Could |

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
| H-04 | Flash sale: giá + quota số lượng + đồng hồ đếm ngược; hết quota tự về giá thường. | Should |
| H-05 | Voucher: % / số tiền / freeship, đơn tối thiểu, tổng lượt, lượt/SĐT, chỉ khách mới; nhập ở checkout. | Should |
| H-06 | Blog kiến thức: danh mục (chọn sữa, chọn bỉm, ăn dặm, mẹ bầu, sức khỏe bé), mục lục, gắn sản phẩm có nút Mua, chia sẻ Zalo/Facebook, cảnh báo y tế. Soạn Markdown trong Admin, lên lịch đăng. | Must |
| H-07 | Trang giới thiệu & chính sách (đổi trả, giao hàng, bảo mật) quản lý trong Admin. | Must |
| H-08 | SEO: trang SP/bài viết/khuyến mãi render sẵn HTML (SSG), title/description, Open Graph (ảnh khi chia sẻ Zalo/Facebook), schema.org Product/Article/LocalBusiness, sitemap.xml, URL tiếng Việt không dấu. | Must |
| H-09 | Đo nguồn đơn: lưu UTM + bài viết dẫn tới đơn (`orders.utm`); báo cáo đơn theo nguồn. | Should |
| H-10 | Khối kêu gọi tham gia nhóm Zalo / follow OA (link cấu hình trong Cài đặt). | Should |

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
| BR-06 | Ghi nợ chỉ cho khách có SĐT; vượt hạn mức → cần quyền MANAGER. |
| BR-07 | Hủy đơn đã xuất kho: hoàn đúng lô từ `order_item_batches`; nếu lô đã hết hạn → hoàn vào lô nhưng đánh dấu không bán. |
| BR-08 | Mã đơn: `SM` + `yyMMdd` + 4 số tuần tự trong ngày (vd `SM2612060012`); nội dung CK VietQR = mã đơn. |
| BR-09 | Không xóa cứng chứng từ; chỉ hủy (status) + audit log. |
| BR-10 | Giá áp dụng cho 1 dòng (web): Flash sale còn quota > KM `ITEM_PRICE`/`BUNDLE` priority cao nhất > `web_price` > `price`. Không cộng dồn 2 KM trên 1 dòng. |
| BR-11 | Voucher tính trên tổng sau KM dòng, tối đa 1 voucher/đơn; trừ lượt (`used_count`, `voucher_redemptions`) trong cùng TX tạo đơn; hủy đơn → trả lượt. |
| BR-12 | Flash sale: `sold_qty` tăng trong TX tạo đơn (`CHECK sold_qty <= qty_limit`), hủy đơn → giảm lại. |
| BR-13 | Giá KM lưu snapshot ở `order_items.unit_price` + `promotion_id`; quà tặng là dòng `is_gift=true`, giá 0, vẫn trừ kho FEFO. |

## 5. Ngoài phạm vi go-live (v1)
Đa chi nhánh, app mobile native, tích hợp đơn vị vận chuyển (GHN/GHTK), hóa đơn điện tử, loyalty phức tạp, sàn TMĐT.

## 6. Giả định — xem `assumptions.md`; câu hỏi mở — `open-questions.md`.
