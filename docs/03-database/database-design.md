# Database Design (v0.1)

DDL đầy đủ: [`schema.sql`](schema.sql) — đã chạy thử thành công trên PostgreSQL 16 (34 bảng/view).

## 1. ERD (rút gọn)

```mermaid
erDiagram
    brands ||--o{ products : has
    categories ||--o{ products : has
    products ||--|{ product_units : "bán theo"
    product_units ||--o{ barcodes : "mã vạch"
    products ||--o{ stock_batches : "lô/HSD"
    products ||--|| product_stock : "tồn tổng"
    stock_batches ||--o{ stock_movements : "sổ cái"
    goods_receipts ||--|{ goods_receipt_items : ""
    goods_receipt_items }o--|| stock_batches : "tạo/cộng"
    customers ||--o{ orders : ""
    customers ||--o{ customer_debt_ledger : "công nợ"
    orders ||--|{ order_items : ""
    order_items ||--|{ order_item_batches : "FEFO"
    order_item_batches }o--|| stock_batches : ""
    orders ||--o{ stock_reservations : "giữ chỗ web"
    orders ||--o{ payments : ""
    payments ||--o| bank_transactions : "đối soát"
    orders ||--o{ order_status_history : ""
    shifts ||--o{ payments : ""
```

## 2. Quyết định thiết kế
| Chủ đề | Thiết kế | Lý do |
|---|---|---|
| Đơn vị tính | Tồn lưu theo **đơn vị gốc**; `product_units.factor`; mỗi unit có giá + nhiều `barcodes` | Quét mã thùng hay lon đều ra đúng `unit_id`; quy đổi bằng phép nhân, không float |
| Lô/HSD | `stock_batches` + `CHECK qty_on_hand >= 0` là chốt chặn cuối | Dù code lỗi, DB vẫn không cho âm kho |
| Sổ cái kho | `stock_movements` bất biến | Truy vết, tính lại tồn, đối chiếu kiểm kê: `SUM(qty_delta) = qty_on_hand` |
| Tồn tổng | `product_stock` (denormalized, cập nhật cùng TX) | Đọc nhanh cho storefront + điểm khóa cho reservation (tránh khóa nhiều lô) |
| Hoàn hàng đúng lô | `order_item_batches` | BR-07 |
| Công nợ | Ledger `customer_debt_ledger`, số dư = SUM | Không có "số dư" bị ghi đè sai; audit được |
| Snapshot | `order_items` lưu tên, đơn vị, factor, giá | Đổi giá/tên SP không làm sai hóa đơn cũ |
| Mã chứng từ | `daily_counters` (`INSERT … ON CONFLICT DO UPDATE SET value = value+1 RETURNING value`) | Mã ngắn, tuần tự theo ngày, an toàn đồng thời |
| Tìm kiếm | `search_text` generated (unaccent + lower) + GIN trigram | "mej 0" khớp "sua meiji so 0" |
| Truy vết migrate | `kv_*_id` trên products/customers/suppliers | Đối chiếu với KiotViet |

## 3. Truy vấn then chốt

### 3.1 FEFO allocation (trong TX checkout)
```sql
-- 1) Khóa tồn tổng theo thứ tự product_id tăng dần (tránh deadlock giữa 2 quầy)
SELECT product_id, qty_on_hand, qty_reserved
FROM product_stock WHERE product_id = ANY($1::bigint[]) AND warehouse_id = 1
ORDER BY product_id FOR UPDATE;

-- 2) Lấy lô theo FEFO cho từng product
SELECT id, qty_on_hand, unit_cost
FROM stock_batches
WHERE product_id = $1 AND warehouse_id = 1 AND qty_on_hand > 0 AND NOT is_blocked
  AND (expiry_date IS NULL OR expiry_date >= CURRENT_DATE)
ORDER BY expiry_date NULLS LAST, received_at, id
FOR UPDATE;
-- Go: duyệt lô, lấy min(need, qty_on_hand) tới khi need = 0; thiếu → 409.

-- 3) Ghi
UPDATE stock_batches SET qty_on_hand = qty_on_hand - $take WHERE id = $batch;
UPDATE product_stock SET qty_on_hand = qty_on_hand - $total, updated_at = now() WHERE product_id = $1;
INSERT INTO stock_movements(batch_id, product_id, type, qty_delta, ref_type, ref_id, created_by) VALUES (...,'SALE', -$take, 'order', $order_id, $uid);
INSERT INTO order_item_batches(order_item_id, batch_id, base_qty, unit_cost) VALUES (...);
```
POS: tồn khả dụng = `qty_on_hand - qty_reserved` (không bán phần đã giữ cho đơn web).

### 3.2 Tìm sản phẩm POS
```sql
SELECT p.id, p.name, u.id unit_id, u.name unit_name, u.price, ps.qty_on_hand
FROM products p
JOIN product_units u ON u.product_id = p.id AND u.is_base
LEFT JOIN product_stock ps ON ps.product_id = p.id
WHERE p.is_active AND p.search_text ~ ALL ($1::text[])
ORDER BY (p.search_text LIKE $3) DESC,                  -- $3 = '%' || f_unaccent(query) || '%' (khớp nguyên cụm lên đầu)
         similarity(p.search_text, f_unaccent($2)) DESC
LIMIT 20;
```
`$1` do Go sinh: chuẩn hóa query (bỏ dấu, lowercase), tách token, mỗi token → **regex subsequence bắt đầu từ đầu từ**, escape ký tự đặc biệt:
`"mej 0"` → `{'\mm\w*e\w*j', '\m0'}`. Đã chạy thử trên PG16: "mej 0" chỉ khớp "Sữa Meiji số 0 800g" (không khớp Meiji số 9, Merries M58, Morinaga). Lưu ý: `LIKE '%mej%'` thuần **không** khớp "meiji", nên không dùng.
Quét mã vạch đi đường riêng: `SELECT … FROM barcodes WHERE code = $1` (PK lookup, < 1ms).
Hiệu năng: 5k SKU, regex quét tuần tự ~ vài ms; nếu > 20k SKU thì thêm bước lọc trigram `search_text % $2` trước.

### 3.3 Hết hạn giữ chỗ (cron mỗi 5 phút)
```sql
WITH exp AS (
  UPDATE stock_reservations SET released_at = now(), release_reason = 'EXPIRED'
  WHERE released_at IS NULL AND expires_at < now()
  RETURNING product_id, base_qty)
UPDATE product_stock ps SET qty_reserved = ps.qty_reserved - x.q
FROM (SELECT product_id, SUM(base_qty) q FROM exp GROUP BY product_id) x
WHERE ps.product_id = x.product_id;
```

### 3.4 Kiểm tra toàn vẹn (chạy đêm, cảnh báo nếu lệch)
```sql
SELECT b.id FROM stock_batches b
LEFT JOIN (SELECT batch_id, SUM(qty_delta) s FROM stock_movements GROUP BY batch_id) m ON m.batch_id = b.id
WHERE COALESCE(m.s,0) <> b.qty_on_hand;
```

## 4. Dung lượng ước tính (1 năm)
500 đơn/ngày × 4 dòng × 365 ≈ 730k `order_items`, ~1M `stock_movements` → < 1 GB gồm index. Không cần partition ở v1.
