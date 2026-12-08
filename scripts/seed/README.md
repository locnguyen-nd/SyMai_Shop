# Bộ dữ liệu test (dev/staging)

Gồm: 54 sản phẩm (sữa bột, sữa nước, bỉm, ăn dặm, phụ kiện) với đơn vị Thùng/Lốc + mã vạch, lô hàng cận date/date xa/sắp hết, 5 NCC, 20 khách,
5 banner, 5 khuyến mãi (giá, flash sale, tặng quà, combo), 5 voucher, 8 bài viết, 4 trang tĩnh, nhãn sản phẩm, chi định kỳ.

```powershell
node scripts/seed/gen.mjs                      # sinh lại seed.sql + images (tùy chọn)
docker exec -i deploy-db-1 psql -U symai -d symaishop -v ON_ERROR_STOP=1 < scripts/seed/seed.sql
```

- Chạy lại an toàn (idempotent). Cần đã `migrate up` (tới 0240).
- Ảnh là SVG minh họa sinh tự động (không dùng ảnh có bản quyền của hãng). Upload `scripts/seed/images/seed/**` lên R2 giữ nguyên key `seed/...`
  (hoặc đặt vào nơi `R2_PUBLIC_BASE_URL` trỏ tới). Thay bằng ảnh thật của shop khi có.
- KHÔNG chạy trên production thật. Chưa gồm đơn hàng/phiếu nhập hoàn tất: tạo bằng POS/API để có dữ liệu báo cáo.
