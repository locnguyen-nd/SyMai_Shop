# Review mức sẵn sàng: chụp phiếu NCC (OCR), quét mã vạch, in phiếu

Ngày 07/12/2026. Chỉ đọc, không sửa code. Nguồn: spec v0.4 mục N, v0.5 mục O-06/O-08, ADR-12/14, handoff/STATUS-*.md, code frontend/pos, backend/internal, backend/migrations.

## Kết luận nhanh

| Tính năng | Spec | Backend | Frontend | Test thiết bị thật | Ngày công còn lại |
|---|---|---|---|---|---|
| Quét mã vạch (USB + camera) | Đủ | Dùng /pos/lookup (đã có) | **Đã có** (POS, kiểm kho), thiếu nhập hàng/tạo SP nhanh | Chưa | ~1,5 |
| In phiếu K80/K58 | Đủ (mục N, ADR-12) | **Chưa có gì** (0 route, 0 migration) | Mới có in trình duyệt + màn cài đặt máy in chạy mock | Chưa | ~5 (T-05 gồm) |
| Chụp phiếu NCC → OCR | Đủ (O-08, ADR-14) | **Chưa có gì** | **Chưa có gì** | Chưa | ~3 (+0,5 PoC) |

Trả lời câu "kết nối máy in": hiện CHƯA kết nối được máy in thật nào ngoài hộp thoại in của trình duyệt. Print Agent, hàng đợi print_jobs, renderer ESC/POS chưa có dòng code. Bảng print_agents/printers/print_jobs/receipt_scans mới có trong docs/03-database/schema.sql, chưa có migration trong backend/migrations (dừng ở 0170).

## 1. Quét mã vạch

Đã có:
- Súng USB: chạy kiểu bàn phím (keyboard wedge). ScanBox.tsx đo tốc độ gõ (`isScanBurst`) để phân biệt quét và gõ tay, Enter thì tra mã. Không cần driver.
- Camera điện thoại: `components/scanner/BarcodeScanner.tsx` dùng `BarcodeDetector`, dự phòng `@zxing/browser`; quét liên tục, chống lặp 1,5s, rung, bíp, đèn flash, báo lỗi tiếng Việt. Dùng ở POS và kiểm kho (+1 mỗi lần quét).
- Backend: /pos/lookup (B-03, p95 346ms trên máy dev, mục tiêu 50ms, chưa đo trên VPS).

Thiếu / rủi ro:
- Chưa thử trên điện thoại thật và súng thật (STATUS-frontend ghi rõ). Camera cần HTTPS (Cloudflare Pages có sẵn; dev trên LAN thì không).
- Quét trong màn Nhập hàng chưa xác nhận có; tạo SP nhanh khi quét mã lạ (B-21, 1 ngày công) chưa làm.
- iOS Safari không có BarcodeDetector → chạy bằng zxing, chậm và kém hơn với mã nhỏ/cong trên lon sữa; cần test.
- Súng USB: cần cài súng ở chế độ "kết thúc bằng Enter", layout US; có thể lỗi dấu/ký tự nếu bàn phím Telex đang bật (Unikey) → ghi vào hướng dẫn.
- Mã thùng/đơn vị lớn: phụ thuộc /pos/lookup trả đúng đơn vị (đã có trong B-03, cần test với dữ liệu KiotViet thật).

Ngày công còn lại: ~1,5 (B-21 1,0 + test thiết bị 0,5).

## 2. In phiếu K80/K58

Đã có:
- Spec đủ: N-01..N-08, ADR-12, schema, OpenAPI /print/* và /agent/print/* (đã validate).
- FE: component Receipt.tsx khổ K80/K58, in bằng `window.print()` (dùng được trên desktop); tab Cài đặt → Máy in (PrintersTab.tsx) thêm/xóa/in thử nhưng chạy trên MOCK; đang in thử bằng hộp thoại trình duyệt.
- Thông tin shop in trên hóa đơn còn placeholder: địa chỉ, SĐT, link Zalo/Messenger.

Chưa có:
- B-17: renderer ESC/POS raster, bảng + hàng đợi print_jobs (claim SKIP LOCKED, retry 5s/15s/60s, idempotency), API /print/*, /agent/print/*. (1,5 ngày)
- Print Agent (Go, .exe chạy service Windows): long-poll claim, gửi TCP 9100. (1 ngày)
- F-14a: nối UI cài đặt máy in với API thật, toast trạng thái job, "In lại", chia sẻ PNG/PDF (Web Share API) cho iOS. (1 ngày)
- F-14b: Web Bluetooth BLE + RawBT (`rawbt:`), flag print_ble/print_rawbt. Chưa có dòng code, PoC payload RawBT chưa làm. (1 ngày)
- T-05: test máy in thật, Android + iOS. (0,5)

Thứ tự trong STATUS-backend: B-17 đứng sau lô test hiện tại và B-07; Docker Desktop đang lỗi nên backend đang đứng.

Rủi ro:
- R-P1: Web Bluetooth chỉ Chrome Android, chỉ máy BLE; nhiều máy K58 rẻ là Classic (SPP) → qua RawBT, payload ảnh raster lớn có thể vượt giới hạn URL `rawbt:` → phương án chia sẻ file.
- R-P2: Print Agent cần 1 máy trong LAN bật liên tục; mất điện/ngủ máy → không in. Mini PC/Raspberry khắc phục.
- R-P3: ESC/POS raster tiếng Việt: render font phía server, kiểm tra độ nét ở 203 dpi (576 chấm K80, 384 chấm K58). Cần đo thực tế trên máy in thật.
- R-P4: Chưa chốt model máy in và Android/iPhone (Q12 còn mở). Cần chốt trước khi mua phần cứng.

Ngày công còn lại: ~5 (đúng như plan: B-17 1,5 + Agent 1 + F-14a 1 + F-14b 1 + T-05 0,5).

## 3. Chụp phiếu NCC → OCR → phiếu nhập nháp (B-23)

Đã có: spec O-08/ADR-14/A16 (Claude Haiku 5.5 hoặc tương đương, ~30 ảnh/ngày, luôn DRAFT, flag `ocr_receipt`), schema receipt_scans + receipt_scan_lines, OpenAPI /inventory/receipt-scans (202, sửa dòng), settings ocr_provider/ocr_api_key/ocr_daily_limit. Phụ thuộc đã xong: B-04 (phiếu nhập lô/HSD).

Chưa có: worker + provider, khớp SP pg_trgm, upload R2 presigned, FE chụp nhiều ảnh + màn rà soát màu (xanh/vàng/đỏ), "Tạo SP nhanh" từ dòng vàng (cần B-21).

Rủi ro:
- Q14 (gửi ảnh phiếu ra AI ngoài) chưa được chủ shop trả lời chính thức; nếu từ chối thì bỏ O-08, chỉ giữ gợi ý nhập O-07.
- Độ chính xác chưa đo; plan yêu cầu PoC 10 phiếu thật. Phiếu in nhiệt mờ/viết tay sẽ kém. Luôn DRAFT nên rủi ro nhập sai tồn thấp.
- Chi phí API chưa đo; hạn mức ngày và giám sát cần có.
- Phụ thuộc R2 (chưa dựng) để lưu ảnh.

Ngày công còn lại: ~3 (B-23) + 0,5 PoC + B-21 (đã tính ở mục 1).

## 4. Kết nối máy in: hướng dẫn cho shop (khi code xong)

Phần cứng gợi ý (để giảm rủi ro nhất):
- Máy in K80 có cổng LAN/Ethernet hỗ trợ ESC/POS + RAW 9100 (Xprinter XP-N160II, XP-Q200, Epson TM-T82, Rongta RP326…). Dùng dây mạng cắm modem/router → IP cố định.
- Máy in K58 Bluetooth cầm tay (Xprinter XP-P300/58IIH, GOOJPRT PT-210…) cho nhân viên bán lưu động; kiểm tra có BLE hay chỉ Classic.
- 1 máy chạy Print Agent bật 24/7: mini PC / PC quầy chạy Windows, hoặc Raspberry Pi (~1 triệu đồng). Cùng mạng LAN với máy in.
- Chưa mua gì trước khi xác nhận model với Q12. Hướng dẫn chung: ưu tiên máy in mạng (chạy cả Android + iPhone).

Các bước cài đặt (đường chính, máy in mạng, dự kiến sau B-17 + Agent):
1. Cắm máy in vào router bằng dây mạng, in tờ test (giữ nút FEED khi bật) để xem IP; đặt IP tĩnh hoặc DHCP reservation trên router.
2. Trên PC quầy, mở Admin → Cài đặt → Máy in → Thêm Print Agent → sao chép token (chỉ hiện 1 lần).
3. Tải `print-agent.exe`, nhập URL API + token, cài làm service Windows (tự khởi động cùng máy).
4. Admin → Máy in → Thêm: loại "Máy in mạng", nhập IP:9100, khổ 80, chọn Agent, đặt mặc định.
5. Bấm "In thử" → phiếu in ra. Điện thoại nhân viên chỉ cần mở app và bấm In.
Đường Bluetooth (Android): bật print_ble/print_rawbt; BLE ghép cặp ngay trong PWA; Classic cài app RawBT, ghép cặp máy trong Cài đặt Bluetooth của Android, chọn "RawBT" ở cài đặt máy in. iPhone: dùng máy in mạng hoặc nút Chia sẻ PDF.
Chi tiết bước này sẽ cần bản hướng dẫn có hình sau T-05.

## 5. Đề xuất

1. Tách TASK-B-17 (renderer + print_jobs + API) và TASK-I-02b (Print Agent) thành phiếu riêng để chạy trước B-09/B-10? In hóa đơn không chặn go-live nếu in trình duyệt đủ dùng; nhưng người dùng đã chốt in từ điện thoại là Must.
2. Mua 1 máy in K80 LAN + 1 K58 BLE ngay tuần này để PoC (R5/R11), kể cả khi code chưa xong: PoC payload RawBT + ESC/POS raster tiếng Việt có thể làm độc lập bằng script Go nhỏ, không phụ thuộc backend.
3. Hỏi chủ shop chốt Q12 (model, Android/iPhone) và Q14 (gửi ảnh ra AI).
4. Phiếu đề xuất: handoff/TASK-P-01.md (PoC phần cứng in) và TASK-P-02.md (PoC OCR 10 phiếu thật). Đã soạn dưới đây.

### TASK-P-01 PoC in (0,5 ngày)
Script Go gửi ESC/POS raster tiếng Việt qua TCP 9100; thử BLE bằng Web Bluetooth từ Chrome Android; thử `rawbt:` với payload ~100KB và ~300KB. Ghi: nét chữ, tốc độ, giới hạn kích thước, model đã thử. Đầu ra: docs/06-integrations/print-poc.md.

### TASK-P-02 PoC OCR (0,5 ngày)
Gom 10 phiếu NCC thật (chủ shop chụp), chạy qua vision LLM, so với nhập tay: tỉ lệ dòng đúng (tên/SL/giá/HSD), chi phí/ảnh. Đạt ≥ 85% dòng khớp thì làm B-23, không thì hạ xuống gợi ý nhập. Cần Q14 trước khi gửi ảnh thật.
