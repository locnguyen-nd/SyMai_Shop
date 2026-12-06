# Migrate dữ liệu KiotViet → Sỹ Mai Shop (v0.1)

## 1. Phạm vi
| Dữ liệu | Nguồn KiotViet | Đích | Bắt buộc |
|---|---|---|---|
| Nhóm hàng, thương hiệu | Hàng hóa → Xuất file (cột Nhóm hàng, Thương hiệu) | `categories`, `brands` | ✅ |
| Hàng hóa + đơn vị + mã vạch + giá | Hàng hóa → Xuất file (mỗi ĐVT là 1 dòng, có "Mã ĐVT cơ bản", "Quy đổi") | `products`, `product_units`, `barcodes` | ✅ |
| Tồn kho theo lô/HSD | Báo cáo hàng hóa theo lô-hạn sử dụng (nếu shop bật lô-date) hoặc tồn tổng | `stock_batches`, `product_stock`, `stock_movements(OPENING)` | ✅ |
| Khách hàng + nợ hiện tại | Khách hàng → Xuất file (cột "Nợ cần thu hiện tại") | `customers`, `customer_debt_ledger(OPENING)` | ✅ |
| Nhà cung cấp + nợ NCC | Nhà cung cấp → Xuất file | `suppliers` | Should |
| Ảnh SP | URL ảnh trong file xuất | tải về → R2 | Should |
| Lịch sử hóa đơn | Hóa đơn → Xuất file | **Không import**; lưu file gốc lên R2 `archive/kiotviet/` để tra cứu | Won't |

> Cột cụ thể có thể khác theo phiên bản KiotViet → importer dùng **file mapping YAML** (`scripts/migration/mapping.yaml`) để map tên cột, không hardcode. Bước đầu tiên (M-01) là lấy file xuất thật của shop để chốt mapping.

## 2. Luồng

```mermaid
flowchart LR
    X[Excel KiotViet .xlsx] -->|symaishop migrate load| S[(kv_staging.*<br/>bảng thô, giữ nguyên cột)]
    S -->|validate| R[Báo cáo lỗi CSV<br/>trùng mã vạch, thiếu quy đổi,<br/>SĐT sai, HSD trống]
    R -->|chủ shop sửa file / quy tắc| X
    S -->|transform + dry-run TX ROLLBACK| D{Đối soát số liệu}
    D -->|khớp| I[Import thật: 1 TX / nhóm dữ liệu]
    I --> P[(public.*)]
    P --> V[Đối soát sau import + kiểm kê thực tế]
```
CLI (một phần binary): `symaishop migrate kiotviet --step=load|validate|dry-run|import --dir=./kv_export --mapping=mapping.yaml`.

## 3. Quy tắc chuyển đổi
| Chủ đề | Quy tắc |
|---|---|
| Mã hàng | Giữ nguyên `Mã hàng` KiotViet làm `sku`; ID KiotViet → `kv_product_id`. |
| Đơn vị | Dòng có `Quy đổi = 1` hoặc là ĐVT cơ bản → `is_base`. Các dòng ĐVT khác gộp vào SP gốc theo `Mã ĐVT cơ bản`, `factor = Quy đổi` (phải là số nguyên > 1, nếu không → lỗi). |
| Mã vạch | Mỗi ĐVT có `Mã vạch` → `barcodes`; trùng giữa 2 SP → lỗi chặn import; trống → dùng `sku` của ĐVT làm mã vạch nội bộ. |
| Tên tìm kiếm | Tự sinh `search_text`; slug = unaccent(tên) + `-` + sku. |
| Thuộc tính | Parse từ tên bằng regex: size bỉm `\b(NB|S|M|L|XL|XXL|XXXL)\d*\b`, quy cách `\d+(g|ml)`, độ tuổi "số 0/1/2…" → gợi ý `age_ranges`; xuất file review để chủ shop sửa. |
| Tồn theo lô | Mỗi dòng (mã hàng, lô, HSD, tồn) → `stock_batches` (`unit_cost` = giá vốn hiện tại KiotViet / factor) + `stock_movements(type=OPENING, ref_type='adjustment')` gắn phiếu `stock_adjustments(kind=OPENING)`. |
| Không có lô (Q1) | 1 lô `KV-OPENING`, `expiry_date = NULL`, đánh dấu SP `needs_expiry_review` (tag) → kiểm kê W3 gán HSD thật. |
| Tồn âm ở KiotViet | Không import âm: ghi 0, xuất danh sách cảnh báo. |
| Khách hàng | SĐT chuẩn hóa `84xxxxxxxxx`; trùng SĐT → gộp (giữ mã cũ nhất, ghi chú các mã gộp); không SĐT → vẫn import, `phone=NULL`. |
| Công nợ | `Nợ cần thu hiện tại > 0` → 1 dòng ledger `OPENING` với note "Số dư chuyển từ KiotViet ngày dd/mm". Nợ âm (shop nợ khách) → ledger âm. |
| Giá | `Giá bán` → `product_units.price`; `web_price = NULL`. |

## 4. Đối soát bắt buộc (tiêu chí chấp nhận)
| Kiểm tra | Điều kiện đạt |
|---|---|
| Số SP active | = số SP đang kinh doanh KiotViet |
| Số mã vạch | = số mã vạch không trống, không trùng |
| Tổng tồn (đơn vị gốc) theo SP | = KiotViet 100% |
| Tổng giá trị tồn | lệch ≤ 0,5% (do làm tròn giá vốn) |
| Tổng nợ khách | = KiotViet 100% (đến đồng) |
| Quét thử 50 mã vạch ngẫu nhiên tại quầy | 50/50 ra đúng SP + đơn vị + giá |

## 5. Kế hoạch cut-over (đề xuất, chờ Q10)
| Thời điểm | Việc |
|---|---|
| W2 – T5 | Import thử lần 1 từ file xuất thật lên staging; chủ shop review mapping & thuộc tính. |
| W3 – T3 | Import thử lần 2 (dữ liệu mới), chạy song song: nhân viên bán thử trên hệ mới (staging) cuối ngày. |
| W3 – T7 21:00 | Đóng KiotViet: chốt sổ, xuất toàn bộ file cuối cùng. |
| W3 – T7 21:30 | Import production (dry-run → import), đối soát mục 4. |
| W3 – T7 22:30 | Kiểm kê nhanh nhóm hàng giá trị cao (sữa bột) gán HSD thực tế. |
| W3 – CN 07:00 | Go-live; giữ KiotViet chế độ chỉ đọc 30 ngày để tra cứu. |
| Rollback | Nếu đối soát fail và không sửa kịp trước 06:00 → tiếp tục bán trên KiotViet, lùi go-live 1 tuần. |
