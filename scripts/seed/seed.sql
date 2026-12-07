-- File sinh tự động bởi scripts/seed/gen.mjs. Chạy: psql "$DATABASE_URL" -f scripts/seed/seed.sql  (chạy lại an toàn).
-- CHỈ dùng cho dev/staging. Ảnh: upload scripts/seed/images/seed/** lên R2 (cùng key) hoặc copy vào thư mục phục vụ ảnh.
BEGIN;
INSERT INTO brands (name, slug, sort_order) VALUES ('Meiji','meiji',0),('Morinaga','morinaga',1),('Aptamil','aptamil',2),('Nutifood','nutifood',3),('Vinamilk','vinamilk',4),('Dielac','dielac',5),('Similac','similac',6),('Abbott','abbott',7),('Merries','merries',8),('Huggies','huggies',9),('Bobby','bobby',10),('Pampers','pampers',11),('Moony','moony',12),('Pigeon','pigeon',13),('TH true MILK','th-true-milk',14),('Nestle','nestle',15),('Cerelac','cerelac',16),('Gerber','gerber',17) ON CONFLICT (name) DO NOTHING;
INSERT INTO categories (name, slug, sort_order) VALUES ('Sữa bột','sua-bot',1),('Sữa nước & sữa tươi','sua-nuoc',2),('Bỉm / Tã','bim-ta',3),('Ăn dặm','an-dam',4),('Phụ kiện mẹ và bé','phu-kien',5) ON CONFLICT (slug) DO NOTHING;
INSERT INTO suppliers (code, name, phone, address) VALUES ('NCC01','Công ty TNHH Phân phối Sữa Bình Minh','0283812345','TP. Hồ Chí Minh'),('NCC02','Đại lý Bỉm Sữa Hoàng Gia','0909123456','TP. Hồ Chí Minh'),('NCC03','Nhà phân phối Meiji - Morinaga miền Nam','0938765432','TP. Hồ Chí Minh'),('NCC04','Công ty Phú Gia Bảo (ăn dặm, phụ kiện)','0911222333','TP. Hồ Chí Minh'),('NCC05','Đại lý Vinamilk - TH Quận 3','0977888999','TP. Hồ Chí Minh') ON CONFLICT (code) DO NOTHING;
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0001', 'Sữa Meiji số 0 800g', 'sua-meiji-so-0-800g', (SELECT id FROM brands WHERE name='Meiji'), (SELECT id FROM categories WHERE slug='sua-bot'), '{0_6M}'::age_range[], '800g', 'Lon', 'Sữa Meiji số 0 800g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0001.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 585000, 579000, true, true, 0 FROM products WHERE sku='SM0001' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000001378', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0001' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 3370000, true, true, 1 FROM products WHERE sku='SM0001' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000002740', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0001' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0001', current_date + 45, 479700, 2, 2, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0001' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0001');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0002', 'Sữa Meiji số 9 800g', 'sua-meiji-so-9-800g', (SELECT id FROM brands WHERE name='Meiji'), (SELECT id FROM categories WHERE slug='sua-bot'), '{1_3Y}'::age_range[], '800g', 'Lon', 'Sữa Meiji số 9 800g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0002.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 560000, 554000, true, true, 0 FROM products WHERE sku='SM0002' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000004119', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0002' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 3226000, true, true, 1 FROM products WHERE sku='SM0002' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000005482', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0002' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0002', current_date + 330, 459200, 15, 15, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0002' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0002');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0002', current_date + 480, 459200, 30, 30, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0002' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0002');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0003', 'Sữa Meiji số 0 gói thanh 24 thanh', 'sua-meiji-so-0-goi-thanh-24-thanh', (SELECT id FROM brands WHERE name='Meiji'), (SELECT id FROM categories WHERE slug='sua-bot'), '{0_6M}'::age_range[], 'thanh', 'Lon', 'Sữa Meiji số 0 gói thanh 24 thanh chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0003.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 690000, 683000, true, true, 0 FROM products WHERE sku='SM0003' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000006854', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0003' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 3974000, true, true, 1 FROM products WHERE sku='SM0003' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000008223', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0003' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0003', current_date + 330, 565800, 18, 18, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0003' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0003');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0003', current_date + 540, 565800, 36, 36, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0003' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0003');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0004', 'Sữa Morinaga Hello Smile số 1 850g', 'sua-morinaga-hello-smile-so-1-850g', (SELECT id FROM brands WHERE name='Morinaga'), (SELECT id FROM categories WHERE slug='sua-bot'), '{6_12M}'::age_range[], '850g', 'Lon', 'Sữa Morinaga Hello Smile số 1 850g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0004.svg","w":800}]'::jsonb, '{}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 695000, 688000, true, true, 0 FROM products WHERE sku='SM0004' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000009596', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0004' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 4003000, true, true, 1 FROM products WHERE sku='SM0004' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000010967', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0004' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0004', current_date + 330, 569900, 21, 21, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0004' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0004');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0004', current_date + 600, 569900, 42, 42, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0004' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0004');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0005', 'Sữa Morinaga Hello Smile số 2 850g', 'sua-morinaga-hello-smile-so-2-850g', (SELECT id FROM brands WHERE name='Morinaga'), (SELECT id FROM categories WHERE slug='sua-bot'), '{6_12M}'::age_range[], '850g', 'Lon', 'Sữa Morinaga Hello Smile số 2 850g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0005.svg","w":800}]'::jsonb, '{}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 675000, 668000, true, true, 0 FROM products WHERE sku='SM0005' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000012336', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0005' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 3888000, true, true, 1 FROM products WHERE sku='SM0005' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000013708', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0005' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0005', current_date + 330, 553500, 24, 24, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0005' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0005');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0005', current_date + 420, 553500, 48, 48, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0005' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0005');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0006', 'Sữa Morinaga Hello Smile số 3 850g', 'sua-morinaga-hello-smile-so-3-850g', (SELECT id FROM brands WHERE name='Morinaga'), (SELECT id FROM categories WHERE slug='sua-bot'), '{1_3Y}'::age_range[], '850g', 'Lon', 'Sữa Morinaga Hello Smile số 3 850g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0006.svg","w":800}]'::jsonb, '{}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 640000, 634000, true, true, 0 FROM products WHERE sku='SM0006' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000015078', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0006' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 3686000, true, true, 1 FROM products WHERE sku='SM0006' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000016440', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0006' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0006', current_date + 150, 524800, 27, 27, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0006' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0006');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0006', current_date + 480, 524800, 54, 54, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0006' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0006');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0007', 'Sữa Morinaga Kodomil 850g', 'sua-morinaga-kodomil-850g', (SELECT id FROM brands WHERE name='Morinaga'), (SELECT id FROM categories WHERE slug='sua-bot'), '{3Y_PLUS}'::age_range[], '850g', 'Lon', 'Sữa Morinaga Kodomil 850g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0007.svg","w":800}]'::jsonb, '{}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 520000, 515000, true, true, 0 FROM products WHERE sku='SM0007' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000017812', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0007' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 2995000, true, true, 1 FROM products WHERE sku='SM0007' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000019182', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0007' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0007', current_date + 330, 426400, 30, 30, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0007' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0007');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0007', current_date + 540, 426400, 24, 24, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0007' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0007');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0008', 'Sữa Aptamil Profutura Duo số 1 800g', 'sua-aptamil-profutura-duo-so-1-800g', (SELECT id FROM brands WHERE name='Aptamil'), (SELECT id FROM categories WHERE slug='sua-bot'), '{0_6M}'::age_range[], '800g', 'Lon', 'Sữa Aptamil Profutura Duo số 1 800g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0008.svg","w":800}]'::jsonb, '{GIFT}', 8, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 890000, 881000, true, true, 0 FROM products WHERE sku='SM0008' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000020553', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0008' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 5180000, true, true, 1 FROM products WHERE sku='SM0008' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000021925', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0008' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0008', current_date + 45, 729800, 33, 33, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0008' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0008');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0008', current_date + 600, 729800, 30, 30, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0008' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0008');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0009', 'Sữa Aptamil Profutura Duo số 2 800g', 'sua-aptamil-profutura-duo-so-2-800g', (SELECT id FROM brands WHERE name='Aptamil'), (SELECT id FROM categories WHERE slug='sua-bot'), '{6_12M}'::age_range[], '800g', 'Lon', 'Sữa Aptamil Profutura Duo số 2 800g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0009.svg","w":800}]'::jsonb, '{GIFT}', 8, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 860000, 851000, true, true, 0 FROM products WHERE sku='SM0009' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000023295', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0009' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 5005000, true, true, 1 FROM products WHERE sku='SM0009' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000024667', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0009' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0009', current_date + 330, 705200, 36, 36, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0009' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0009');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0009', current_date + 420, 705200, 36, 36, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0009' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0009');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0010', 'Sữa Aptamil Profutura Duo số 3 800g', 'sua-aptamil-profutura-duo-so-3-800g', (SELECT id FROM brands WHERE name='Aptamil'), (SELECT id FROM categories WHERE slug='sua-bot'), '{1_3Y}'::age_range[], '800g', 'Lon', 'Sữa Aptamil Profutura Duo số 3 800g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0010.svg","w":800}]'::jsonb, '{GIFT}', 8, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 790000, 782000, true, true, 0 FROM products WHERE sku='SM0010' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000026036', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0010' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 4598000, true, true, 1 FROM products WHERE sku='SM0010' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000027408', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0010' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0010', current_date + 330, 647800, 12, 12, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0010' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0010');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0010', current_date + 480, 647800, 42, 42, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0010' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0010');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0011', 'Sữa Aptamil Essensis số 4 800g', 'sua-aptamil-essensis-so-4-800g', (SELECT id FROM brands WHERE name='Aptamil'), (SELECT id FROM categories WHERE slug='sua-bot'), '{3Y_PLUS}'::age_range[], '800g', 'Lon', 'Sữa Aptamil Essensis số 4 800g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0011.svg","w":800}]'::jsonb, '{GIFT}', 8, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 690000, 683000, true, true, 0 FROM products WHERE sku='SM0011' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000028771', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0011' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 4016000, true, true, 1 FROM products WHERE sku='SM0011' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000030149', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0011' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0011', current_date + 150, 565800, 15, 15, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0011' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0011');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0011', current_date + 540, 565800, 48, 48, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0011' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0011');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0012', 'Sữa Nutifood Grow Plus+ 900g', 'sua-nutifood-grow-plus-900g', (SELECT id FROM brands WHERE name='Nutifood'), (SELECT id FROM categories WHERE slug='sua-bot'), '{1_3Y}'::age_range[], '900g', 'Lon', 'Sữa Nutifood Grow Plus+ 900g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0012.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 365000, 361000, true, true, 0 FROM products WHERE sku='SM0012' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000031511', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0012' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 12, false, 4161000, true, true, 1 FROM products WHERE sku='SM0012' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000032884', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0012' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0012', current_date + 330, 299300, 2, 2, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0012' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0012');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0013', 'Sữa Nutifood Nuti IQ Gold step 1 900g', 'sua-nutifood-nuti-iq-gold-step-1-900g', (SELECT id FROM brands WHERE name='Nutifood'), (SELECT id FROM categories WHERE slug='sua-bot'), '{0_6M}'::age_range[], '900g', 'Lon', 'Sữa Nutifood Nuti IQ Gold step 1 900g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0013.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 420000, 416000, true, true, 0 FROM products WHERE sku='SM0013' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000034253', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0013' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 12, false, 4788000, true, true, 1 FROM products WHERE sku='SM0013' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000035625', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0013' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0013', current_date + 330, 344400, 21, 21, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0013' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0013');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0013', current_date + 420, 344400, 24, 24, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0013' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0013');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0014', 'Sữa Nutifood Nuti IQ Gold step 2 900g', 'sua-nutifood-nuti-iq-gold-step-2-900g', (SELECT id FROM brands WHERE name='Nutifood'), (SELECT id FROM categories WHERE slug='sua-bot'), '{6_12M}'::age_range[], '900g', 'Lon', 'Sữa Nutifood Nuti IQ Gold step 2 900g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0014.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 405000, 401000, true, true, 0 FROM products WHERE sku='SM0014' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000036998', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0014' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 12, false, 4617000, true, true, 1 FROM products WHERE sku='SM0014' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000038367', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0014' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0014', current_date + 330, 332100, 24, 24, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0014' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0014');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0014', current_date + 480, 332100, 30, 30, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0014' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0014');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0015', 'Sữa Nutifood Diecerna 400g', 'sua-nutifood-diecerna-400g', (SELECT id FROM brands WHERE name='Nutifood'), (SELECT id FROM categories WHERE slug='sua-bot'), '{ALL}'::age_range[], '400g', 'Lon', 'Sữa Nutifood Diecerna 400g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0015.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 285000, 282000, true, true, 0 FROM products WHERE sku='SM0015' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000039739', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0015' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 12, false, 3249000, true, true, 1 FROM products WHERE sku='SM0015' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000041107', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0015' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0015', current_date + 45, 233700, 27, 27, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0015' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0015');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0015', current_date + 540, 233700, 36, 36, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0015' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0015');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0016', 'Sữa Vinamilk Optimum Gold 3 900g', 'sua-vinamilk-optimum-gold-3-900g', (SELECT id FROM brands WHERE name='Vinamilk'), (SELECT id FROM categories WHERE slug='sua-bot'), '{1_3Y}'::age_range[], '900g', 'Lon', 'Sữa Vinamilk Optimum Gold 3 900g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0016.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 395000, 391000, true, true, 0 FROM products WHERE sku='SM0016' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000042470', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0016' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 12, false, 4503000, true, true, 1 FROM products WHERE sku='SM0016' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000043842', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0016' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0016', current_date + 150, 323900, 30, 30, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0016' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0016');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0016', current_date + 600, 323900, 42, 42, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0016' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0016');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0017', 'Sữa Vinamilk Dielac Alpha Gold 2 900g', 'sua-vinamilk-dielac-alpha-gold-2-900g', (SELECT id FROM brands WHERE name='Dielac'), (SELECT id FROM categories WHERE slug='sua-bot'), '{6_12M}'::age_range[], '900g', 'Lon', 'Sữa Vinamilk Dielac Alpha Gold 2 900g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0017.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 285000, 282000, true, true, 0 FROM products WHERE sku='SM0017' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000045211', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0017' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 12, false, 3249000, true, true, 1 FROM products WHERE sku='SM0017' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000046584', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0017' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0017', current_date + 330, 233700, 33, 33, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0017' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0017');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0017', current_date + 420, 233700, 48, 48, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0017' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0017');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0018', 'Sữa Vinamilk Dielac Grow Plus 2+ 900g', 'sua-vinamilk-dielac-grow-plus-2-900g', (SELECT id FROM brands WHERE name='Dielac'), (SELECT id FROM categories WHERE slug='sua-bot'), '{1_3Y}'::age_range[], '900g', 'Lon', 'Sữa Vinamilk Dielac Grow Plus 2+ 900g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0018.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 335000, 332000, true, true, 0 FROM products WHERE sku='SM0018' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000047956', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0018' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 12, false, 3819000, true, true, 1 FROM products WHERE sku='SM0018' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000049325', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0018' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0018', current_date + 330, 274700, 36, 36, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0018' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0018');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0018', current_date + 480, 274700, 54, 54, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0018' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0018');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0019', 'Sữa Vinamilk Dielac Pedia 400g', 'sua-vinamilk-dielac-pedia-400g', (SELECT id FROM brands WHERE name='Dielac'), (SELECT id FROM categories WHERE slug='sua-bot'), '{1_3Y}'::age_range[], '400g', 'Lon', 'Sữa Vinamilk Dielac Pedia 400g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0019.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 215000, 213000, true, true, 0 FROM products WHERE sku='SM0019' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000050697', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0019' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 12, false, 2451000, true, true, 1 FROM products WHERE sku='SM0019' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000052066', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0019' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0019', current_date + 330, 176300, 12, 12, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0019' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0019');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0019', current_date + 540, 176300, 24, 24, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0019' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0019');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0020', 'Sữa Similac Gold số 1 850g', 'sua-similac-gold-so-1-850g', (SELECT id FROM brands WHERE name='Similac'), (SELECT id FROM categories WHERE slug='sua-bot'), '{0_6M}'::age_range[], '850g', 'Lon', 'Sữa Similac Gold số 1 850g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0020.svg","w":800}]'::jsonb, '{}', 6, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 880000, 871000, true, true, 0 FROM products WHERE sku='SM0020' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000053438', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0020' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 5122000, true, true, 1 FROM products WHERE sku='SM0020' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000054800', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0020' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0020', current_date + 330, 721600, 15, 15, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0020' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0020');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0020', current_date + 600, 721600, 30, 30, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0020' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0020');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0021', 'Sữa Similac Eye-Q Plus số 2 850g', 'sua-similac-eye-q-plus-so-2-850g', (SELECT id FROM brands WHERE name='Similac'), (SELECT id FROM categories WHERE slug='sua-bot'), '{6_12M}'::age_range[], '850g', 'Lon', 'Sữa Similac Eye-Q Plus số 2 850g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0021.svg","w":800}]'::jsonb, '{}', 6, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 640000, 634000, true, true, 0 FROM products WHERE sku='SM0021' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000056170', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0021' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 3725000, true, true, 1 FROM products WHERE sku='SM0021' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000057542', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0021' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0021', current_date + 150, 524800, 18, 18, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0021' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0021');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0021', current_date + 420, 524800, 36, 36, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0021' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0021');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0022', 'Sữa Abbott Grow Gold 3 900g', 'sua-abbott-grow-gold-3-900g', (SELECT id FROM brands WHERE name='Abbott'), (SELECT id FROM categories WHERE slug='sua-bot'), '{1_3Y}'::age_range[], '900g', 'Lon', 'Sữa Abbott Grow Gold 3 900g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0022.svg","w":800}]'::jsonb, '{CASE_SAVING}', 6, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 575000, 569000, true, true, 0 FROM products WHERE sku='SM0022' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000058914', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0022' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 3347000, true, true, 1 FROM products WHERE sku='SM0022' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000060283', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0022' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0022', current_date + 45, 471500, 21, 21, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0022' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0022');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0022', current_date + 480, 471500, 42, 42, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0022' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0022');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0023', 'Sữa Abbott PediaSure Vani 850g', 'sua-abbott-pediasure-vani-850g', (SELECT id FROM brands WHERE name='Abbott'), (SELECT id FROM categories WHERE slug='sua-bot'), '{1_3Y,3Y_PLUS}'::age_range[], '850g', 'Lon', 'Sữa Abbott PediaSure Vani 850g chính hãng, hàng mới, date xa. Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.', '[{"key":"seed/p/SM0023.svg","w":800}]'::jsonb, '{CASE_SAVING}', 6, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Lon', 1, true, 745000, 738000, true, true, 0 FROM products WHERE sku='SM0023' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000061655', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0023' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 4336000, true, true, 1 FROM products WHERE sku='SM0023' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000063024', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0023' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0023', current_date + 330, 610900, 2, 2, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0023' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0023');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0024', 'Sữa tươi tiệt trùng TH true MILK ít đường 180ml', 'sua-tuoi-tiet-trung-th-true-milk-it-duong-180ml', (SELECT id FROM brands WHERE name='TH true MILK'), (SELECT id FROM categories WHERE slug='sua-nuoc'), '{ALL}'::age_range[], NULL, 'Hộp', 'Sữa tươi tiệt trùng TH true MILK ít đường 180ml chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0024.svg","w":800}]'::jsonb, '{}', 24, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 8800, 9000, true, true, 0 FROM products WHERE sku='SM0024' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000064397', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0024' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 48, false, 397000, true, true, 1 FROM products WHERE sku='SM0024' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000065769', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0024' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0024', current_date + 330, 7200, 27, 27, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0024' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0024');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0024', current_date + 600, 7200, 54, 54, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0024' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0024');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0025', 'Sữa tươi TH true MILK nguyên chất 1 lít', 'sua-tuoi-th-true-milk-nguyen-chat-1-lit', (SELECT id FROM brands WHERE name='TH true MILK'), (SELECT id FROM categories WHERE slug='sua-nuoc'), '{ALL}'::age_range[], NULL, 'Hộp', 'Sữa tươi TH true MILK nguyên chất 1 lít chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0025.svg","w":800}]'::jsonb, '{}', 24, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 38500, 38000, true, true, 0 FROM products WHERE sku='SM0025' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000067138', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0025' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 12, false, 434000, true, true, 1 FROM products WHERE sku='SM0025' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000068500', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0025' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0025', current_date + 330, 31600, 30, 30, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0025' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0025');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0025', current_date + 420, 31600, 24, 24, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0025' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0025');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0026', 'Sữa tươi Vinamilk 100% có đường 180ml', 'sua-tuoi-vinamilk-100-co-duong-180ml', (SELECT id FROM brands WHERE name='Vinamilk'), (SELECT id FROM categories WHERE slug='sua-nuoc'), '{ALL}'::age_range[], NULL, 'Hộp', 'Sữa tươi Vinamilk 100% có đường 180ml chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0026.svg","w":800}]'::jsonb, '{}', 24, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 7600, 8000, true, true, 0 FROM products WHERE sku='SM0026' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000069873', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0026' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 48, false, 343000, true, true, 1 FROM products WHERE sku='SM0026' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000071241', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0026' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0026', current_date + 150, 6200, 33, 33, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0026' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0026');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0026', current_date + 480, 6200, 30, 30, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0026' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0026');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0027', 'Sữa tươi Vinamilk ADM Gold 110ml (lốc 4)', 'sua-tuoi-vinamilk-adm-gold-110ml-loc-4', (SELECT id FROM brands WHERE name='Vinamilk'), (SELECT id FROM categories WHERE slug='sua-nuoc'), '{ALL}'::age_range[], NULL, 'Hộp', 'Sữa tươi Vinamilk ADM Gold 110ml (lốc 4) chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0027.svg","w":800}]'::jsonb, '{}', 24, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 28000, 28000, true, true, 0 FROM products WHERE sku='SM0027' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000072613', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0027' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 12, false, 316000, true, true, 1 FROM products WHERE sku='SM0027' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000073986', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0027' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0027', current_date + 330, 23000, 36, 36, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0027' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0027');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0027', current_date + 540, 23000, 36, 36, (SELECT id FROM suppliers WHERE code='NCC05')
FROM products pr WHERE pr.sku='SM0027' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0027');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0028', 'Sữa bột pha sẵn Nuvi Grow 110ml', 'sua-bot-pha-san-nuvi-grow-110ml', (SELECT id FROM brands WHERE name='Nutifood'), (SELECT id FROM categories WHERE slug='sua-nuoc'), '{ALL}'::age_range[], NULL, 'Hộp', 'Sữa bột pha sẵn Nuvi Grow 110ml chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0028.svg","w":800}]'::jsonb, '{}', 24, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 8200, 8000, true, true, 0 FROM products WHERE sku='SM0028' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000075355', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0028' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 48, false, 370000, true, true, 1 FROM products WHERE sku='SM0028' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000076727', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0028' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0028', current_date + 330, 6700, 12, 12, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0028' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0028');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0028', current_date + 600, 6700, 42, 42, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0028' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0028');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0029', 'Sữa Milo hộp 180ml (lốc 4)', 'sua-milo-hop-180ml-loc-4', (SELECT id FROM brands WHERE name='Nestle'), (SELECT id FROM categories WHERE slug='sua-nuoc'), '{ALL}'::age_range[], NULL, 'Hộp', 'Sữa Milo hộp 180ml (lốc 4) chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0029.svg","w":800}]'::jsonb, '{}', 24, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 29000, 29000, true, true, 0 FROM products WHERE sku='SM0029' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000078097', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0029' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 12, false, 327000, true, true, 1 FROM products WHERE sku='SM0029' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000079469', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0029' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0029', current_date + 45, 23800, 15, 15, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0029' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0029');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0029', current_date + 420, 23800, 48, 48, (SELECT id FROM suppliers WHERE code='NCC01')
FROM products pr WHERE pr.sku='SM0029' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0029');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0030', 'Bỉm dán Bobby Fresh size NB', 'bim-dan-bobby-fresh-size-nb', (SELECT id FROM brands WHERE name='Bobby'), (SELECT id FROM categories WHERE slug='bim-ta'), '{0_6M}'::age_range[], 'NB', 'Bịch', 'Bỉm dán Bobby Fresh size NB chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0030.svg","w":800}]'::jsonb, '{}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 189000, 187000, true, true, 0 FROM products WHERE sku='SM0030' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000080830', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0030' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 1089000, true, true, 1 FROM products WHERE sku='SM0030' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000082209', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0030' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0030', current_date + 330, 155000, 18, 18, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0030' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0030');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0030', current_date + 480, 155000, 54, 54, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0030' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0030');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0031', 'Bỉm dán Bobby Fresh size S', 'bim-dan-bobby-fresh-size-s', (SELECT id FROM brands WHERE name='Bobby'), (SELECT id FROM categories WHERE slug='bim-ta'), '{0_6M}'::age_range[], 'S', 'Bịch', 'Bỉm dán Bobby Fresh size S chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0031.svg","w":800}]'::jsonb, '{CASE_SAVING}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 205000, 203000, true, true, 0 FROM products WHERE sku='SM0031' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000083572', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0031' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 1181000, true, true, 1 FROM products WHERE sku='SM0031' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000084944', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0031' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0031', current_date + 150, 168100, 21, 21, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0031' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0031');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0031', current_date + 540, 168100, 24, 24, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0031' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0031');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0032', 'Bỉm quần Bobby Extra Soft Dry size L', 'bim-quan-bobby-extra-soft-dry-size-l', (SELECT id FROM brands WHERE name='Bobby'), (SELECT id FROM categories WHERE slug='bim-ta'), '{1_3Y}'::age_range[], 'L', 'Bịch', 'Bỉm quần Bobby Extra Soft Dry size L chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0032.svg","w":800}]'::jsonb, '{CASE_SAVING}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 245000, 243000, true, true, 0 FROM products WHERE sku='SM0032' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000086313', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0032' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 1411000, true, true, 1 FROM products WHERE sku='SM0032' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000087686', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0032' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0032', current_date + 330, 200900, 24, 24, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0032' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0032');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0032', current_date + 600, 200900, 30, 30, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0032' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0032');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0033', 'Bỉm quần Bobby Extra Soft Dry size XL', 'bim-quan-bobby-extra-soft-dry-size-xl', (SELECT id FROM brands WHERE name='Bobby'), (SELECT id FROM categories WHERE slug='bim-ta'), '{1_3Y}'::age_range[], 'XL', 'Bịch', 'Bỉm quần Bobby Extra Soft Dry size XL chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0033.svg","w":800}]'::jsonb, '{CASE_SAVING}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 255000, 252000, true, true, 0 FROM products WHERE sku='SM0033' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000089055', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0033' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 6, false, 1469000, true, true, 1 FROM products WHERE sku='SM0033' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000090426', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0033' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0033', current_date + 330, 209100, 27, 27, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0033' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0033');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0033', current_date + 420, 209100, 36, 36, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0033' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0033');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0034', 'Bỉm dán Merries size NB', 'bim-dan-merries-size-nb', (SELECT id FROM brands WHERE name='Merries'), (SELECT id FROM categories WHERE slug='bim-ta'), '{0_6M}'::age_range[], 'NB', 'Bịch', 'Bỉm dán Merries size NB chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0034.svg","w":800}]'::jsonb, '{}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 285000, 282000, true, true, 0 FROM products WHERE sku='SM0034' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000091799', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0034' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 4, false, 1094000, true, true, 1 FROM products WHERE sku='SM0034' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000093168', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0034' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0034', current_date + 330, 233700, 2, 2, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0034' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0034');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0035', 'Bỉm quần Merries size M', 'bim-quan-merries-size-m', (SELECT id FROM brands WHERE name='Merries'), (SELECT id FROM categories WHERE slug='bim-ta'), '{6_12M}'::age_range[], 'M', 'Bịch', 'Bỉm quần Merries size M chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0035.svg","w":800}]'::jsonb, '{CASE_SAVING}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 395000, 391000, true, true, 0 FROM products WHERE sku='SM0035' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000094530', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0035' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 4, false, 1517000, true, true, 1 FROM products WHERE sku='SM0035' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000095902', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0035' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0035', current_date + 330, 323900, 33, 33, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0035' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0035');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0035', current_date + 540, 323900, 48, 48, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0035' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0035');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0036', 'Bỉm quần Merries size L', 'bim-quan-merries-size-l', (SELECT id FROM brands WHERE name='Merries'), (SELECT id FROM categories WHERE slug='bim-ta'), '{1_3Y}'::age_range[], 'L', 'Bịch', 'Bỉm quần Merries size L chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0036.svg","w":800}]'::jsonb, '{CASE_SAVING}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 410000, 406000, true, true, 0 FROM products WHERE sku='SM0036' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000097272', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0036' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 4, false, 1574000, true, true, 1 FROM products WHERE sku='SM0036' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000098644', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0036' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0036', current_date + 45, 336200, 36, 36, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0036' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0036');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0036', current_date + 600, 336200, 54, 54, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0036' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0036');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0037', 'Bỉm quần Huggies Dry size L', 'bim-quan-huggies-dry-size-l', (SELECT id FROM brands WHERE name='Huggies'), (SELECT id FROM categories WHERE slug='bim-ta'), '{1_3Y}'::age_range[], 'L', 'Bịch', 'Bỉm quần Huggies Dry size L chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0037.svg","w":800}]'::jsonb, '{CASE_SAVING}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 275000, 272000, true, true, 0 FROM products WHERE sku='SM0037' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000100019', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0037' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 4, false, 1056000, true, true, 1 FROM products WHERE sku='SM0037' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000101382', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0037' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0037', current_date + 330, 225500, 12, 12, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0037' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0037');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0037', current_date + 420, 225500, 24, 24, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0037' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0037');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0038', 'Bỉm dán Huggies Dry size S', 'bim-dan-huggies-dry-size-s', (SELECT id FROM brands WHERE name='Huggies'), (SELECT id FROM categories WHERE slug='bim-ta'), '{0_6M}'::age_range[], 'S', 'Bịch', 'Bỉm dán Huggies Dry size S chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0038.svg","w":800}]'::jsonb, '{CASE_SAVING}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 235000, 233000, true, true, 0 FROM products WHERE sku='SM0038' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000102754', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0038' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 4, false, 902000, true, true, 1 FROM products WHERE sku='SM0038' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000104123', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0038' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0038', current_date + 330, 192700, 15, 15, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0038' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0038');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0038', current_date + 480, 192700, 30, 30, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0038' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0038');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0039', 'Bỉm quần Pampers Giữ Dáng size M', 'bim-quan-pampers-giu-dang-size-m', (SELECT id FROM brands WHERE name='Pampers'), (SELECT id FROM categories WHERE slug='bim-ta'), '{6_12M}'::age_range[], 'M', 'Bịch', 'Bỉm quần Pampers Giữ Dáng size M chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0039.svg","w":800}]'::jsonb, '{CASE_SAVING}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 285000, 282000, true, true, 0 FROM products WHERE sku='SM0039' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000105496', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0039' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 4, false, 1094000, true, true, 1 FROM products WHERE sku='SM0039' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000106868', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0039' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0039', current_date + 330, 233700, 18, 18, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0039' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0039');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0039', current_date + 540, 233700, 36, 36, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0039' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0039');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0040', 'Bỉm quần Pampers Giữ Dáng size XL', 'bim-quan-pampers-giu-dang-size-xl', (SELECT id FROM brands WHERE name='Pampers'), (SELECT id FROM categories WHERE slug='bim-ta'), '{1_3Y}'::age_range[], 'XL', 'Bịch', 'Bỉm quần Pampers Giữ Dáng size XL chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0040.svg","w":800}]'::jsonb, '{CASE_SAVING}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 310000, 307000, true, true, 0 FROM products WHERE sku='SM0040' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000108237', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0040' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 4, false, 1190000, true, true, 1 FROM products WHERE sku='SM0040' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000109609', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0040' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0040', current_date + 330, 254200, 21, 21, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0040' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0040');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0040', current_date + 600, 254200, 42, 42, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0040' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0040');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0041', 'Bỉm quần Moony Natural size L', 'bim-quan-moony-natural-size-l', (SELECT id FROM brands WHERE name='Moony'), (SELECT id FROM categories WHERE slug='bim-ta'), '{1_3Y}'::age_range[], 'L', 'Bịch', 'Bỉm quần Moony Natural size L chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0041.svg","w":800}]'::jsonb, '{CASE_SAVING}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 345000, 342000, true, true, 0 FROM products WHERE sku='SM0041' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000110971', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0041' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 4, false, 1325000, true, true, 1 FROM products WHERE sku='SM0041' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000112340', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0041' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0041', current_date + 150, 282900, 24, 24, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0041' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0041');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0041', current_date + 420, 282900, 48, 48, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0041' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0041');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0042', 'Bỉm dán Moony Natural size NB', 'bim-dan-moony-natural-size-nb', (SELECT id FROM brands WHERE name='Moony'), (SELECT id FROM categories WHERE slug='bim-ta'), '{0_6M}'::age_range[], 'NB', 'Bịch', 'Bỉm dán Moony Natural size NB chính hãng, hàng mới, date xa. Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.', '[{"key":"seed/p/SM0042.svg","w":800}]'::jsonb, '{}', 10, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Bịch', 1, true, 355000, 351000, true, true, 0 FROM products WHERE sku='SM0042' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000113712', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0042' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 4, false, 1363000, true, true, 1 FROM products WHERE sku='SM0042' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000115082', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0042' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0042', current_date + 330, 291100, 27, 27, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0042' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0042');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0042', current_date + 480, 291100, 54, 54, (SELECT id FROM suppliers WHERE code='NCC02')
FROM products pr WHERE pr.sku='SM0042' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0042');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0043', 'Bột ăn dặm Cerelac gạo sữa 200g', 'bot-an-dam-cerelac-gao-sua-200g', (SELECT id FROM brands WHERE name='Nestle'), (SELECT id FROM categories WHERE slug='an-dam'), '{6_12M}'::age_range[], NULL, 'Hộp', 'Bột ăn dặm Cerelac gạo sữa 200g chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0043.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 69000, 68000, true, true, 0 FROM products WHERE sku='SM0043' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000116454', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0043' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 24, false, 1573000, true, true, 1 FROM products WHERE sku='SM0043' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000117826', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0043' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0043', current_date + 45, 56600, 30, 30, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0043' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0043');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0043', current_date + 540, 56600, 24, 24, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0043' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0043');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0044', 'Bột ăn dặm Cerelac yến mạch rau củ 200g', 'bot-an-dam-cerelac-yen-mach-rau-cu-200g', (SELECT id FROM brands WHERE name='Cerelac'), (SELECT id FROM categories WHERE slug='an-dam'), '{6_12M}'::age_range[], NULL, 'Hộp', 'Bột ăn dặm Cerelac yến mạch rau củ 200g chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0044.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 72000, 71000, true, true, 0 FROM products WHERE sku='SM0044' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000119196', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0044' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 24, false, 1642000, true, true, 1 FROM products WHERE sku='SM0044' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000120567', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0044' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0044', current_date + 330, 59000, 33, 33, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0044' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0044');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0044', current_date + 600, 59000, 30, 30, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0044' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0044');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0045', 'Cháo dinh dưỡng Gerber bí đỏ 113g', 'chao-dinh-duong-gerber-bi-do-113g', (SELECT id FROM brands WHERE name='Gerber'), (SELECT id FROM categories WHERE slug='an-dam'), '{6_12M}'::age_range[], NULL, 'Hộp', 'Cháo dinh dưỡng Gerber bí đỏ 113g chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0045.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 49000, 49000, true, true, 0 FROM products WHERE sku='SM0045' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000121939', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0045' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 24, false, 1117000, true, true, 1 FROM products WHERE sku='SM0045' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000123308', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0045' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0045', current_date + 330, 40200, 2, 2, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0045' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0045');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0046', 'Bánh ăn dặm Meiji Hohoemi 12 gói', 'banh-an-dam-meiji-hohoemi-12-goi', (SELECT id FROM brands WHERE name='Meiji'), (SELECT id FROM categories WHERE slug='an-dam'), '{6_12M}'::age_range[], NULL, 'Hộp', 'Bánh ăn dặm Meiji Hohoemi 12 gói chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0046.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 85000, 84000, true, true, 0 FROM products WHERE sku='SM0046' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000124671', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0046' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 24, false, 1938000, true, true, 1 FROM products WHERE sku='SM0046' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000126040', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0046' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0046', current_date + 150, 69700, 12, 12, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0046' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0046');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0046', current_date + 480, 69700, 42, 42, (SELECT id FROM suppliers WHERE code='NCC03')
FROM products pr WHERE pr.sku='SM0046' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0046');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0047', 'Bột ăn dặm Nuti gà rau củ 200g', 'bot-an-dam-nuti-ga-rau-cu-200g', (SELECT id FROM brands WHERE name='Nutifood'), (SELECT id FROM categories WHERE slug='an-dam'), '{6_12M,1_3Y}'::age_range[], NULL, 'Hộp', 'Bột ăn dặm Nuti gà rau củ 200g chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0047.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 58000, 57000, true, true, 0 FROM products WHERE sku='SM0047' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000127412', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0047' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 24, false, 1322000, true, true, 1 FROM products WHERE sku='SM0047' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000128785', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0047' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0047', current_date + 330, 47600, 15, 15, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0047' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0047');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0047', current_date + 540, 47600, 48, 48, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0047' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0047');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0048', 'Bánh quy Pigeon Bonbon vị sữa', 'banh-quy-pigeon-bonbon-vi-sua', (SELECT id FROM brands WHERE name='Pigeon'), (SELECT id FROM categories WHERE slug='an-dam'), '{1_3Y}'::age_range[], NULL, 'Hộp', 'Bánh quy Pigeon Bonbon vị sữa chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0048.svg","w":800}]'::jsonb, '{}', 12, true, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Hộp', 1, true, 42000, 42000, true, true, 0 FROM products WHERE sku='SM0048' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000130153', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0048' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, 'Thùng', 24, false, 958000, true, true, 1 FROM products WHERE sku='SM0048' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000131525', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0048' AND NOT u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0048', current_date + 330, 34400, 18, 18, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0048' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0048');
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-BSM0048', current_date + 600, 34400, 54, 54, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0048' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-BSM0048');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0049', 'Bình sữa Pigeon cổ rộng PP 240ml', 'binh-sua-pigeon-co-rong-pp-240ml', (SELECT id FROM brands WHERE name='Pigeon'), (SELECT id FROM categories WHERE slug='phu-kien'), '{ALL}'::age_range[], NULL, 'Cái', 'Bình sữa Pigeon cổ rộng PP 240ml chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0049.svg","w":800}]'::jsonb, '{}', 6, false, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Cái', 1, true, 145000, 144000, true, true, 0 FROM products WHERE sku='SM0049' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000132898', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0049' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0049', NULL, 118900, 21, 21, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0049' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0049');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0050', 'Núm ti Pigeon cổ rộng size M', 'num-ti-pigeon-co-rong-size-m', (SELECT id FROM brands WHERE name='Pigeon'), (SELECT id FROM categories WHERE slug='phu-kien'), '{ALL}'::age_range[], NULL, 'Cái', 'Núm ti Pigeon cổ rộng size M chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0050.svg","w":800}]'::jsonb, '{}', 6, false, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Cái', 1, true, 89000, 88000, true, true, 0 FROM products WHERE sku='SM0050' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000135639', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0050' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0050', NULL, 73000, 24, 24, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0050' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0050');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0051', 'Khăn ướt Pigeon 100 tờ', 'khan-uot-pigeon-100-to', (SELECT id FROM brands WHERE name='Pigeon'), (SELECT id FROM categories WHERE slug='phu-kien'), '{ALL}'::age_range[], NULL, 'Cái', 'Khăn ướt Pigeon 100 tờ chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0051.svg","w":800}]'::jsonb, '{}', 6, false, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Cái', 1, true, 52000, 51000, true, true, 0 FROM products WHERE sku='SM0051' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000138371', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0051' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0051', NULL, 42600, 27, 27, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0051' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0051');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0052', 'Nước rửa bình sữa Pigeon 700ml', 'nuoc-rua-binh-sua-pigeon-700ml', (SELECT id FROM brands WHERE name='Pigeon'), (SELECT id FROM categories WHERE slug='phu-kien'), '{ALL}'::age_range[], NULL, 'Cái', 'Nước rửa bình sữa Pigeon 700ml chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0052.svg","w":800}]'::jsonb, '{}', 6, false, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Cái', 1, true, 98000, 97000, true, true, 0 FROM products WHERE sku='SM0052' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000141111', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0052' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0052', NULL, 80400, 30, 30, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0052' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0052');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0053', 'Khăn ướt Huggies không mùi 80 tờ', 'khan-uot-huggies-khong-mui-80-to', (SELECT id FROM brands WHERE name='Huggies'), (SELECT id FROM categories WHERE slug='phu-kien'), '{ALL}'::age_range[], NULL, 'Cái', 'Khăn ướt Huggies không mùi 80 tờ chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0053.svg","w":800}]'::jsonb, '{}', 6, false, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Cái', 1, true, 45000, 45000, true, true, 0 FROM products WHERE sku='SM0053' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000143856', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0053' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0053', NULL, 36900, 33, 33, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0053' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0053');
INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT 'SM0054', 'Khăn ướt Bobby 100 tờ', 'khan-uot-bobby-100-to', (SELECT id FROM brands WHERE name='Bobby'), (SELECT id FROM categories WHERE slug='phu-kien'), '{ALL}'::age_range[], NULL, 'Cái', 'Khăn ướt Bobby 100 tờ chính hãng, hàng mới, date xa. Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.', '[{"key":"seed/p/SM0054.svg","w":800}]'::jsonb, '{}', 6, false, true
ON CONFLICT (sku) DO NOTHING;
INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, 'Cái', 1, true, 38000, 38000, true, true, 0 FROM products WHERE sku='SM0054' ON CONFLICT (product_id, name) DO NOTHING;
INSERT INTO barcodes (code, unit_id) SELECT '8900000146598', u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku='SM0054' AND u.is_base ON CONFLICT (code) DO NOTHING;
INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, 'SEED-ASM0054', NULL, 31200, 36, 36, (SELECT id FROM suppliers WHERE code='NCC04')
FROM products pr WHERE pr.sku='SM0054' AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code='SEED-ASM0054');
INSERT INTO stock_movements (batch_id, product_id, type, qty_delta, ref_type, ref_id)
SELECT b.id, b.product_id, 'OPENING', b.qty_received, 'seed', b.id FROM stock_batches b WHERE b.batch_code LIKE 'SEED-%'
 AND NOT EXISTS (SELECT 1 FROM stock_movements m WHERE m.batch_id=b.id AND m.ref_type='seed');
INSERT INTO product_stock (product_id, warehouse_id, qty_on_hand)
SELECT product_id, warehouse_id, SUM(qty_on_hand) FROM stock_batches WHERE batch_code LIKE 'SEED-%' GROUP BY product_id, warehouse_id
ON CONFLICT (product_id, warehouse_id) DO UPDATE SET qty_on_hand = EXCLUDED.qty_on_hand, updated_at = now();
INSERT INTO product_label_links (product_id, label_id, source)
SELECT p.id, l.id, 'MANUAL' FROM products p JOIN product_labels l ON l.code = CASE WHEN 'GIFT' = ANY(p.tags) THEN 'gift' WHEN 'CASE_SAVING' = ANY(p.tags) THEN 'case_saving' END
WHERE p.sku LIKE 'SM%' AND (p.tags && ARRAY['GIFT','CASE_SAVING']) ON CONFLICT DO NOTHING;
INSERT INTO customers (code, phone, name, address, child_birthday, debt_limit) VALUES
('KH000001','84900100200','Nguyễn Thị Lan','10 đường số 1, Quận 1, TP.HCM',current_date - 90,2000000),
('KH000002','84900101311','Trần Thu Hà','11 đường số 2, Quận 2, TP.HCM',current_date - 127,0),
('KH000003','84900102422','Lê Minh Châu','12 đường số 3, Quận 3, TP.HCM',current_date - 164,0),
('KH000004','84900103533','Phạm Ngọc Anh','13 đường số 4, Quận 4, TP.HCM',current_date - 201,0),
('KH000005','84900104644','Hoàng Thị Mai','14 đường số 5, Quận 5, TP.HCM',current_date - 238,2000000),
('KH000006','84900105755','Vũ Thanh Tâm','15 đường số 6, Quận 6, TP.HCM',current_date - 275,0),
('KH000007','84900106866','Đặng Thúy Hằng','16 đường số 7, Quận 7, TP.HCM',current_date - 312,0),
('KH000008','84900107977','Bùi Kim Ngân','17 đường số 8, Quận 8, TP.HCM',current_date - 349,0),
('KH000009','84900109088','Đỗ Phương Linh','18 đường số 9, Quận 9, TP.HCM',current_date - 386,2000000),
('KH000010','84900110199','Ngô Thị Hương','19 đường số 10, Quận 10, TP.HCM',current_date - 423,0),
('KH000011','84900111310','Dương Bích Ngọc','20 đường số 11, Quận 11, TP.HCM',current_date - 460,0),
('KH000012','84900112421','Lý Thu Trang','21 đường số 12, Quận 12, TP.HCM',current_date - 497,0),
('KH000013','84900113532','Phan Thị Yến','22 đường số 13, Quận 1, TP.HCM',current_date - 534,2000000),
('KH000014','84900114643','Võ Hồng Nhung','23 đường số 14, Quận 2, TP.HCM',current_date - 571,0),
('KH000015','84900115754','Đinh Thảo Vy','24 đường số 15, Quận 3, TP.HCM',current_date - 608,0),
('KH000016','84900116865','Trương Mỹ Duyên','25 đường số 16, Quận 4, TP.HCM',current_date - 645,0),
('KH000017','84900117976','Huỳnh Thanh Thảo','26 đường số 17, Quận 5, TP.HCM',current_date - 682,2000000),
('KH000018','84900119087','Lâm Quỳnh Như','27 đường số 18, Quận 6, TP.HCM',current_date - 719,0),
('KH000019','84900120198','Mai Thị Hoa','28 đường số 19, Quận 7, TP.HCM',current_date - 756,0),
('KH000020','84900121309','Cao Ngọc Diệp','29 đường số 20, Quận 8, TP.HCM',current_date - 793,0)
ON CONFLICT (code) DO NOTHING;
INSERT INTO banners (title, subtitle, image_key, link_url, placement, sort_order, starts_at, ends_at)
SELECT v.t, v.s, v.k, v.l, v.p::banner_placement, v.o, now() - interval '1 day', now() + interval '60 days'
FROM (VALUES ('Sữa Nhật date xa','Meiji - Morinaga giá tốt tuần này','seed/banners/b1.svg','/khuyen-mai/tuan-le-sua-nhat','HOME_HERO',0),('Bỉm quần giảm đến 12%','Mua thùng tiết kiệm hơn','seed/banners/b2.svg','/khuyen-mai/bim-mua-thung','HOME_HERO',1),('Flash sale 21h','Số lượng có hạn','seed/banners/b3.svg','/khuyen-mai/flash-sale-toi-nay','HOME_HERO',2),('Miễn phí tư vấn chọn sữa','Chat Zalo với Sỹ Mai Shop','seed/banners/b4.svg','/gioi-thieu','HOME_STRIP',3),('Mã MOI50 giảm 50.000đ','Cho khách mua lần đầu','seed/banners/b5.svg','/khuyen-mai','HOME_STRIP',4)) AS v(t,s,k,l,p,o)
WHERE NOT EXISTS (SELECT 1 FROM banners b WHERE b.image_key = v.k);
INSERT INTO promotions (slug, name, type, description, cover_key, starts_at, ends_at, priority)
VALUES ('tuan-le-sua-nhat', 'Tuần lễ sữa Nhật', 'ITEM_PRICE', 'Giảm giá sữa Meiji và Morinaga trong tuần lễ, áp dụng cả POS và web.', 'seed/promo/tuan-le-sua-nhat.svg', now() - interval '1 hour', now() + interval '7 days', 0) ON CONFLICT (slug) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='tuan-le-sua-nhat'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0001' ORDER BY u.is_base DESC LIMIT 1), 550000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='tuan-le-sua-nhat'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0002' ORDER BY u.is_base DESC LIMIT 1), 526000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='tuan-le-sua-nhat'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0003' ORDER BY u.is_base DESC LIMIT 1), 649000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='tuan-le-sua-nhat'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0004' ORDER BY u.is_base DESC LIMIT 1), 653000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='tuan-le-sua-nhat'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0005' ORDER BY u.is_base DESC LIMIT 1), 635000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='tuan-le-sua-nhat'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0006' ORDER BY u.is_base DESC LIMIT 1), 602000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='tuan-le-sua-nhat'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0007' ORDER BY u.is_base DESC LIMIT 1), 489000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotions (slug, name, type, description, cover_key, starts_at, ends_at, priority)
VALUES ('bim-mua-thung', 'Bỉm mua thùng tiết kiệm', 'ITEM_PRICE', 'Mua nguyên thùng bỉm Bobby, Merries, Huggies giảm thêm.', 'seed/promo/bim-mua-thung.svg', now() - interval '1 hour', now() + interval '30 days', 1) ON CONFLICT (slug) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='bim-mua-thung'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0030' ORDER BY u.is_base ASC LIMIT 1), 1021000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='bim-mua-thung'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0031' ORDER BY u.is_base ASC LIMIT 1), 1107000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='bim-mua-thung'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0032' ORDER BY u.is_base ASC LIMIT 1), 1323000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='bim-mua-thung'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0033' ORDER BY u.is_base ASC LIMIT 1), 1377000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='bim-mua-thung'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0034' ORDER BY u.is_base ASC LIMIT 1), 1026000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='bim-mua-thung'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0035' ORDER BY u.is_base ASC LIMIT 1), 1422000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='bim-mua-thung'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0036' ORDER BY u.is_base ASC LIMIT 1), 1476000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='bim-mua-thung'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0037' ORDER BY u.is_base ASC LIMIT 1), 990000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotions (slug, name, type, description, cover_key, starts_at, ends_at, priority)
VALUES ('flash-sale-toi-nay', 'Flash sale tối nay', 'FLASH_SALE', 'Giá sốc trong khung giờ vàng, số lượng có hạn.', 'seed/promo/flash-sale-toi-nay.svg', now() - interval '1 hour', now() + interval '2 days', 2) ON CONFLICT (slug) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='flash-sale-toi-nay'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0008' ORDER BY u.is_base DESC LIMIT 1), 783000, 20, 2, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='flash-sale-toi-nay'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0009' ORDER BY u.is_base DESC LIMIT 1), 757000, 20, 2, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='flash-sale-toi-nay'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0012' ORDER BY u.is_base DESC LIMIT 1), 321000, 20, 2, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='flash-sale-toi-nay'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0013' ORDER BY u.is_base DESC LIMIT 1), 370000, 20, 2, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotions (slug, name, type, description, cover_key, starts_at, ends_at, priority)
VALUES ('combo-khoi-dau-cho-be', 'Combo khởi đầu cho bé sơ sinh', 'BUNDLE', 'Sữa Meiji số 0 + bỉm Bobby NB + khăn ướt Pigeon giá combo.', 'seed/promo/combo-khoi-dau-cho-be.svg', now() - interval '1 hour', now() + interval '30 days', 3) ON CONFLICT (slug) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='combo-khoi-dau-cho-be'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0001' ORDER BY u.is_base DESC LIMIT 1), 538000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='combo-khoi-dau-cho-be'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0030' ORDER BY u.is_base DESC LIMIT 1), 174000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='combo-khoi-dau-cho-be'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0051' ORDER BY u.is_base DESC LIMIT 1), 48000, NULL, NULL, NULL, NULL
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotions (slug, name, type, description, cover_key, starts_at, ends_at, priority)
VALUES ('mua-sua-tang-khan', 'Mua sữa Aptamil tặng khăn ướt', 'GIFT', 'Mua 1 lon Aptamil tặng 1 gói khăn ướt Pigeon.', 'seed/promo/mua-sua-tang-khan.svg', now() - interval '1 hour', now() + interval '14 days', 4) ON CONFLICT (slug) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='mua-sua-tang-khan'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0008' ORDER BY u.is_base DESC LIMIT 1), NULL, NULL, NULL, (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0051' ORDER BY u.is_base DESC LIMIT 1), 1
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='mua-sua-tang-khan'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0009' ORDER BY u.is_base DESC LIMIT 1), NULL, NULL, NULL, (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0051' ORDER BY u.is_base DESC LIMIT 1), 1
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='mua-sua-tang-khan'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0010' ORDER BY u.is_base DESC LIMIT 1), NULL, NULL, NULL, (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0051' ORDER BY u.is_base DESC LIMIT 1), 1
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug='mua-sua-tang-khan'), (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0011' ORDER BY u.is_base DESC LIMIT 1), NULL, NULL, NULL, (SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku='SM0051' ORDER BY u.is_base DESC LIMIT 1), 1
ON CONFLICT (promotion_id, unit_id) DO NOTHING;
INSERT INTO vouchers (code, name, kind, value, max_discount, min_order, usage_limit, per_phone_limit, new_customer_only, channels, is_public, starts_at, ends_at) VALUES
('MOI50','Giảm 50.000đ cho khách mới','AMOUNT',50000,NULL,500000,500,1,true,'{WEB}',true,now()-interval '1 day',now()+interval '90 days'),
('SUA10','Giảm 10% tối đa 80.000đ','PERCENT',10,80000,800000,300,2,false,'{WEB,POS}',true,now()-interval '1 day',now()+interval '30 days'),
('BIM30','Giảm 30.000đ đơn bỉm từ 600.000đ','AMOUNT',30000,NULL,600000,200,1,false,'{WEB}',true,now()-interval '1 day',now()+interval '45 days'),
('VIP100','Ưu đãi khách thân thiết 100.000đ','AMOUNT',100000,NULL,1500000,100,1,false,'{WEB,POS}',false,now()-interval '1 day',now()+interval '120 days'),
('HETHAN','Mã đã hết hạn (dữ liệu test)','AMOUNT',20000,NULL,0,50,1,false,'{WEB}',true,now()-interval '30 days',now()-interval '1 day')
ON CONFLICT (code) DO NOTHING;
INSERT INTO post_categories (name, slug, sort_order) VALUES ('Chọn sữa cho bé','chon-sua-cho-be',1),('Chăm sóc bé','cham-soc-be',2),('Ăn dặm','an-dam',3),('Mẹo bỉm sữa','meo-bim-sua',4) ON CONFLICT (slug) DO NOTHING;
INSERT INTO posts (slug, title, excerpt, cover_key, body_md, category_id, tags, age_ranges, status, published_at, reading_minutes, seo_title, seo_description)
SELECT 'cach-chon-sua-bot-cho-be-so-sinh', 'Cách chọn sữa bột cho bé sơ sinh', 'Sữa mẹ là tốt nhất, khi cần bổ sung hãy chọn sữa đúng độ tuổi, thành phần gần sữa mẹ và có nguồn gốc rõ ràng.', 'seed/posts/cach-chon-sua-bot-cho-be-so-sinh.svg', '## Cách chọn sữa bột cho bé sơ sinh

Sữa mẹ là tốt nhất, khi cần bổ sung hãy chọn sữa đúng độ tuổi, thành phần gần sữa mẹ và có nguồn gốc rõ ràng.

### Những điều mẹ cần nhớ

- Đọc kỹ hướng dẫn trên bao bì và hạn sử dụng.
- Chọn sản phẩm đúng độ tuổi của bé.
- Cần tư vấn thêm, nhắn Zalo cho Sỹ Mai Shop để được hỗ trợ miễn phí.

### Lời khuyên từ Sỹ Mai Shop

Mỗi bé có cơ địa khác nhau. Nếu bé có dấu hiệu bất thường (nôn trớ nhiều, tiêu chảy, nổi mẩn), mẹ nên ngưng sản phẩm mới và hỏi ý kiến bác sĩ nhi khoa.

Xem thêm [khuyến mãi đang diễn ra](/khuyen-mai).', (SELECT id FROM post_categories WHERE slug='chon-sua-cho-be'), '{me-be}', '{0_6M}'::age_range[], 'PUBLISHED', now() - interval '1 days', 3, 'Cách chọn sữa bột cho bé sơ sinh | Sỹ Mai Shop', 'Sữa mẹ là tốt nhất, khi cần bổ sung hãy chọn sữa đúng độ tuổi, thành phần gần sữa mẹ và có nguồn gốc rõ ràng.'
WHERE NOT EXISTS (SELECT 1 FROM posts WHERE slug='cach-chon-sua-bot-cho-be-so-sinh');
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 0 FROM posts po, products pr WHERE po.slug='cach-chon-sua-bot-cho-be-so-sinh' AND pr.sku='SM0001' ON CONFLICT DO NOTHING;
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 1 FROM posts po, products pr WHERE po.slug='cach-chon-sua-bot-cho-be-so-sinh' AND pr.sku='SM0004' ON CONFLICT DO NOTHING;
INSERT INTO posts (slug, title, excerpt, cover_key, body_md, category_id, tags, age_ranges, status, published_at, reading_minutes, seo_title, seo_description)
SELECT 'bang-chon-size-bim-theo-can-nang', 'Bảng chọn size bỉm theo cân nặng của bé', 'NB dưới 5kg, S 4–8kg, M 6–11kg, L 9–14kg, XL trên 12kg. Chọn theo cân nặng và dáng người của bé.', 'seed/posts/bang-chon-size-bim-theo-can-nang.svg', '## Bảng chọn size bỉm theo cân nặng của bé

NB dưới 5kg, S 4–8kg, M 6–11kg, L 9–14kg, XL trên 12kg. Chọn theo cân nặng và dáng người của bé.

### Những điều mẹ cần nhớ

- Đọc kỹ hướng dẫn trên bao bì và hạn sử dụng.
- Chọn sản phẩm đúng độ tuổi của bé.
- Cần tư vấn thêm, nhắn Zalo cho Sỹ Mai Shop để được hỗ trợ miễn phí.

### Lời khuyên từ Sỹ Mai Shop

Mỗi bé có cơ địa khác nhau. Nếu bé có dấu hiệu bất thường (nôn trớ nhiều, tiêu chảy, nổi mẩn), mẹ nên ngưng sản phẩm mới và hỏi ý kiến bác sĩ nhi khoa.

Xem thêm [khuyến mãi đang diễn ra](/khuyen-mai).', (SELECT id FROM post_categories WHERE slug='meo-bim-sua'), '{me-be}', '{0_6M,6_12M}'::age_range[], 'PUBLISHED', now() - interval '2 days', 3, 'Bảng chọn size bỉm theo cân nặng của bé | Sỹ Mai Shop', 'NB dưới 5kg, S 4–8kg, M 6–11kg, L 9–14kg, XL trên 12kg. Chọn theo cân nặng và dáng người của bé.'
WHERE NOT EXISTS (SELECT 1 FROM posts WHERE slug='bang-chon-size-bim-theo-can-nang');
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 0 FROM posts po, products pr WHERE po.slug='bang-chon-size-bim-theo-can-nang' AND pr.sku='SM0030' ON CONFLICT DO NOTHING;
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 1 FROM posts po, products pr WHERE po.slug='bang-chon-size-bim-theo-can-nang' AND pr.sku='SM0036' ON CONFLICT DO NOTHING;
INSERT INTO posts (slug, title, excerpt, cover_key, body_md, category_id, tags, age_ranges, status, published_at, reading_minutes, seo_title, seo_description)
SELECT 'khi-nao-bat-dau-an-dam', 'Khi nào nên cho bé ăn dặm?', 'Hầu hết bé sẵn sàng ăn dặm từ tròn 6 tháng khi biết ngồi, giữ cổ vững và tỏ ra thích thú với thức ăn.', 'seed/posts/khi-nao-bat-dau-an-dam.svg', '## Khi nào nên cho bé ăn dặm?

Hầu hết bé sẵn sàng ăn dặm từ tròn 6 tháng khi biết ngồi, giữ cổ vững và tỏ ra thích thú với thức ăn.

### Những điều mẹ cần nhớ

- Đọc kỹ hướng dẫn trên bao bì và hạn sử dụng.
- Chọn sản phẩm đúng độ tuổi của bé.
- Cần tư vấn thêm, nhắn Zalo cho Sỹ Mai Shop để được hỗ trợ miễn phí.

### Lời khuyên từ Sỹ Mai Shop

Mỗi bé có cơ địa khác nhau. Nếu bé có dấu hiệu bất thường (nôn trớ nhiều, tiêu chảy, nổi mẩn), mẹ nên ngưng sản phẩm mới và hỏi ý kiến bác sĩ nhi khoa.

Xem thêm [khuyến mãi đang diễn ra](/khuyen-mai).', (SELECT id FROM post_categories WHERE slug='an-dam'), '{me-be}', '{6_12M}'::age_range[], 'PUBLISHED', now() - interval '3 days', 3, 'Khi nào nên cho bé ăn dặm? | Sỹ Mai Shop', 'Hầu hết bé sẵn sàng ăn dặm từ tròn 6 tháng khi biết ngồi, giữ cổ vững và tỏ ra thích thú với thức ăn.'
WHERE NOT EXISTS (SELECT 1 FROM posts WHERE slug='khi-nao-bat-dau-an-dam');
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 0 FROM posts po, products pr WHERE po.slug='khi-nao-bat-dau-an-dam' AND pr.sku='SM0043' ON CONFLICT DO NOTHING;
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 1 FROM posts po, products pr WHERE po.slug='khi-nao-bat-dau-an-dam' AND pr.sku='SM0045' ON CONFLICT DO NOTHING;
INSERT INTO posts (slug, title, excerpt, cover_key, body_md, category_id, tags, age_ranges, status, published_at, reading_minutes, seo_title, seo_description)
SELECT 'pha-sua-dung-cach-de-be-khong-day-bung', 'Pha sữa đúng cách để bé không đầy bụng', 'Dùng nước đun sôi để nguội còn khoảng 40–50°C, đong đúng muỗng và lắc đều, không pha đặc hơn hướng dẫn.', 'seed/posts/pha-sua-dung-cach-de-be-khong-day-bung.svg', '## Pha sữa đúng cách để bé không đầy bụng

Dùng nước đun sôi để nguội còn khoảng 40–50°C, đong đúng muỗng và lắc đều, không pha đặc hơn hướng dẫn.

### Những điều mẹ cần nhớ

- Đọc kỹ hướng dẫn trên bao bì và hạn sử dụng.
- Chọn sản phẩm đúng độ tuổi của bé.
- Cần tư vấn thêm, nhắn Zalo cho Sỹ Mai Shop để được hỗ trợ miễn phí.

### Lời khuyên từ Sỹ Mai Shop

Mỗi bé có cơ địa khác nhau. Nếu bé có dấu hiệu bất thường (nôn trớ nhiều, tiêu chảy, nổi mẩn), mẹ nên ngưng sản phẩm mới và hỏi ý kiến bác sĩ nhi khoa.

Xem thêm [khuyến mãi đang diễn ra](/khuyen-mai).', (SELECT id FROM post_categories WHERE slug='cham-soc-be'), '{me-be}', '{0_6M,6_12M}'::age_range[], 'PUBLISHED', now() - interval '4 days', 3, 'Pha sữa đúng cách để bé không đầy bụng | Sỹ Mai Shop', 'Dùng nước đun sôi để nguội còn khoảng 40–50°C, đong đúng muỗng và lắc đều, không pha đặc hơn hướng dẫn.'
WHERE NOT EXISTS (SELECT 1 FROM posts WHERE slug='pha-sua-dung-cach-de-be-khong-day-bung');
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 0 FROM posts po, products pr WHERE po.slug='pha-sua-dung-cach-de-be-khong-day-bung' AND pr.sku='SM0008' ON CONFLICT DO NOTHING;
INSERT INTO posts (slug, title, excerpt, cover_key, body_md, category_id, tags, age_ranges, status, published_at, reading_minutes, seo_title, seo_description)
SELECT 'phan-biet-hang-sua-nhat-chinh-hang', 'Phân biệt sữa Nhật chính hãng và hàng xách tay', 'Kiểm tra tem phụ tiếng Việt, hạn sử dụng, mã vạch và mua ở cửa hàng uy tín có hóa đơn.', 'seed/posts/phan-biet-hang-sua-nhat-chinh-hang.svg', '## Phân biệt sữa Nhật chính hãng và hàng xách tay

Kiểm tra tem phụ tiếng Việt, hạn sử dụng, mã vạch và mua ở cửa hàng uy tín có hóa đơn.

### Những điều mẹ cần nhớ

- Đọc kỹ hướng dẫn trên bao bì và hạn sử dụng.
- Chọn sản phẩm đúng độ tuổi của bé.
- Cần tư vấn thêm, nhắn Zalo cho Sỹ Mai Shop để được hỗ trợ miễn phí.

### Lời khuyên từ Sỹ Mai Shop

Mỗi bé có cơ địa khác nhau. Nếu bé có dấu hiệu bất thường (nôn trớ nhiều, tiêu chảy, nổi mẩn), mẹ nên ngưng sản phẩm mới và hỏi ý kiến bác sĩ nhi khoa.

Xem thêm [khuyến mãi đang diễn ra](/khuyen-mai).', (SELECT id FROM post_categories WHERE slug='chon-sua-cho-be'), '{me-be}', '{ALL}'::age_range[], 'PUBLISHED', now() - interval '5 days', 3, 'Phân biệt sữa Nhật chính hãng và hàng xách tay | Sỹ Mai Shop', 'Kiểm tra tem phụ tiếng Việt, hạn sử dụng, mã vạch và mua ở cửa hàng uy tín có hóa đơn.'
WHERE NOT EXISTS (SELECT 1 FROM posts WHERE slug='phan-biet-hang-sua-nhat-chinh-hang');
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 0 FROM posts po, products pr WHERE po.slug='phan-biet-hang-sua-nhat-chinh-hang' AND pr.sku='SM0001' ON CONFLICT DO NOTHING;
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 1 FROM posts po, products pr WHERE po.slug='phan-biet-hang-sua-nhat-chinh-hang' AND pr.sku='SM0007' ON CONFLICT DO NOTHING;
INSERT INTO posts (slug, title, excerpt, cover_key, body_md, category_id, tags, age_ranges, status, published_at, reading_minutes, seo_title, seo_description)
SELECT 'bao-quan-sua-bot-sau-khi-mo-lon', 'Bảo quản sữa bột sau khi mở lon', 'Đậy kín nắp, để nơi khô ráo thoáng mát, dùng hết trong 4 tuần và không để muỗng ướt trong lon.', 'seed/posts/bao-quan-sua-bot-sau-khi-mo-lon.svg', '## Bảo quản sữa bột sau khi mở lon

Đậy kín nắp, để nơi khô ráo thoáng mát, dùng hết trong 4 tuần và không để muỗng ướt trong lon.

### Những điều mẹ cần nhớ

- Đọc kỹ hướng dẫn trên bao bì và hạn sử dụng.
- Chọn sản phẩm đúng độ tuổi của bé.
- Cần tư vấn thêm, nhắn Zalo cho Sỹ Mai Shop để được hỗ trợ miễn phí.

### Lời khuyên từ Sỹ Mai Shop

Mỗi bé có cơ địa khác nhau. Nếu bé có dấu hiệu bất thường (nôn trớ nhiều, tiêu chảy, nổi mẩn), mẹ nên ngưng sản phẩm mới và hỏi ý kiến bác sĩ nhi khoa.

Xem thêm [khuyến mãi đang diễn ra](/khuyen-mai).', (SELECT id FROM post_categories WHERE slug='cham-soc-be'), '{me-be}', '{ALL}'::age_range[], 'PUBLISHED', now() - interval '6 days', 3, 'Bảo quản sữa bột sau khi mở lon | Sỹ Mai Shop', 'Đậy kín nắp, để nơi khô ráo thoáng mát, dùng hết trong 4 tuần và không để muỗng ướt trong lon.'
WHERE NOT EXISTS (SELECT 1 FROM posts WHERE slug='bao-quan-sua-bot-sau-khi-mo-lon');
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 0 FROM posts po, products pr WHERE po.slug='bao-quan-sua-bot-sau-khi-mo-lon' AND pr.sku='SM0002' ON CONFLICT DO NOTHING;
INSERT INTO posts (slug, title, excerpt, cover_key, body_md, category_id, tags, age_ranges, status, published_at, reading_minutes, seo_title, seo_description)
SELECT 'meo-thay-bim-cho-be-khong-hang', 'Mẹo thay bỉm cho bé không bị hăm', 'Thay bỉm 3–4 giờ/lần, vệ sinh bằng nước ấm, để da khô hẳn rồi mới mặc bỉm mới.', 'seed/posts/meo-thay-bim-cho-be-khong-hang.svg', '## Mẹo thay bỉm cho bé không bị hăm

Thay bỉm 3–4 giờ/lần, vệ sinh bằng nước ấm, để da khô hẳn rồi mới mặc bỉm mới.

### Những điều mẹ cần nhớ

- Đọc kỹ hướng dẫn trên bao bì và hạn sử dụng.
- Chọn sản phẩm đúng độ tuổi của bé.
- Cần tư vấn thêm, nhắn Zalo cho Sỹ Mai Shop để được hỗ trợ miễn phí.

### Lời khuyên từ Sỹ Mai Shop

Mỗi bé có cơ địa khác nhau. Nếu bé có dấu hiệu bất thường (nôn trớ nhiều, tiêu chảy, nổi mẩn), mẹ nên ngưng sản phẩm mới và hỏi ý kiến bác sĩ nhi khoa.

Xem thêm [khuyến mãi đang diễn ra](/khuyen-mai).', (SELECT id FROM post_categories WHERE slug='meo-bim-sua'), '{me-be}', '{0_6M}'::age_range[], 'PUBLISHED', now() - interval '7 days', 3, 'Mẹo thay bỉm cho bé không bị hăm | Sỹ Mai Shop', 'Thay bỉm 3–4 giờ/lần, vệ sinh bằng nước ấm, để da khô hẳn rồi mới mặc bỉm mới.'
WHERE NOT EXISTS (SELECT 1 FROM posts WHERE slug='meo-thay-bim-cho-be-khong-hang');
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 0 FROM posts po, products pr WHERE po.slug='meo-thay-bim-cho-be-khong-hang' AND pr.sku='SM0031' ON CONFLICT DO NOTHING;
INSERT INTO posts (slug, title, excerpt, cover_key, body_md, category_id, tags, age_ranges, status, published_at, reading_minutes, seo_title, seo_description)
SELECT 'thuc-don-an-dam-7-ngay-cho-be-6-thang', 'Thực đơn ăn dặm 7 ngày cho bé 6 tháng', 'Bắt đầu bằng bột loãng gạo sữa, thêm rau củ từng loại một và theo dõi phản ứng của bé 3 ngày.', 'seed/posts/thuc-don-an-dam-7-ngay-cho-be-6-thang.svg', '## Thực đơn ăn dặm 7 ngày cho bé 6 tháng

Bắt đầu bằng bột loãng gạo sữa, thêm rau củ từng loại một và theo dõi phản ứng của bé 3 ngày.

### Những điều mẹ cần nhớ

- Đọc kỹ hướng dẫn trên bao bì và hạn sử dụng.
- Chọn sản phẩm đúng độ tuổi của bé.
- Cần tư vấn thêm, nhắn Zalo cho Sỹ Mai Shop để được hỗ trợ miễn phí.

### Lời khuyên từ Sỹ Mai Shop

Mỗi bé có cơ địa khác nhau. Nếu bé có dấu hiệu bất thường (nôn trớ nhiều, tiêu chảy, nổi mẩn), mẹ nên ngưng sản phẩm mới và hỏi ý kiến bác sĩ nhi khoa.

Xem thêm [khuyến mãi đang diễn ra](/khuyen-mai).', (SELECT id FROM post_categories WHERE slug='an-dam'), '{me-be}', '{6_12M}'::age_range[], 'PUBLISHED', now() - interval '8 days', 3, 'Thực đơn ăn dặm 7 ngày cho bé 6 tháng | Sỹ Mai Shop', 'Bắt đầu bằng bột loãng gạo sữa, thêm rau củ từng loại một và theo dõi phản ứng của bé 3 ngày.'
WHERE NOT EXISTS (SELECT 1 FROM posts WHERE slug='thuc-don-an-dam-7-ngay-cho-be-6-thang');
INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, 0 FROM posts po, products pr WHERE po.slug='thuc-don-an-dam-7-ngay-cho-be-6-thang' AND pr.sku='SM0044' ON CONFLICT DO NOTHING;
INSERT INTO pages (slug, title, body_md, seo_description) VALUES ('gioi-thieu','Giới thiệu Sỹ Mai Shop','## Sỹ Mai Shop

Cửa hàng sữa, bỉm và đồ dùng cho mẹ và bé. Hàng chính hãng, date xa, giá rõ ràng, giao nhanh nội thành.

- Tư vấn miễn phí qua Zalo và Messenger
- Quét mã vạch, hóa đơn rõ ràng
- Đổi trả khi lỗi nhà sản xuất','Giới thiệu Sỹ Mai Shop - Sỹ Mai Shop'),('chinh-sach-doi-tra','Chính sách đổi trả','## Đổi trả

Đổi trả trong 7 ngày với sản phẩm còn nguyên tem, hộp, có hóa đơn. Không đổi trả sữa đã mở nắp, trừ lỗi nhà sản xuất.','Chính sách đổi trả - Sỹ Mai Shop'),('giao-hang','Giao hàng và thanh toán','## Giao hàng

Shop không thu phí vận chuyển (giao nội thành). Thanh toán COD hoặc chuyển khoản VietQR. Đơn đặt trước 17h giao trong ngày.','Giao hàng và thanh toán - Sỹ Mai Shop'),('bao-mat','Chính sách bảo mật','## Bảo mật

Shop chỉ thu thập tên, số điện thoại và địa chỉ để xử lý đơn hàng, không chia sẻ cho bên thứ ba ngoài đơn vị vận chuyển.','Chính sách bảo mật - Sỹ Mai Shop') ON CONFLICT (slug) DO NOTHING;
INSERT INTO settings (key, value) VALUES ('shop_name','"Sỹ Mai Shop"'),('shop_phone','"0909000111"'),('shop_address','"123 Nguyễn Trãi, Quận 5, TP.HCM"'),('shop_hours','"7:30 - 21:30 mỗi ngày"') ON CONFLICT (key) DO NOTHING;
INSERT INTO recurring_expenses (category_id, name, amount, account, frequency, day_of_month, auto_post, next_run_date)
SELECT c.id, v.n, v.a, v.ac::cash_account, 'MONTHLY', v.d, v.ap, date_trunc('month', current_date)::date + (v.d - 1) + CASE WHEN extract(day from current_date) > v.d THEN interval '1 month' ELSE interval '0' END
FROM (VALUES ('Thuê mặt bằng',12000000,'BANK',5,true),('Tiền điện',1800000,'BANK',10,false)) AS v(n,a,ac,d,ap)
JOIN LATERAL (SELECT id FROM cash_categories WHERE kind='RECURRING' AND direction='OUT' ORDER BY id OFFSET (CASE WHEN v.n='Tiền điện' THEN 1 ELSE 0 END) LIMIT 1) c ON true
WHERE NOT EXISTS (SELECT 1 FROM recurring_expenses r WHERE r.name=v.n);
COMMIT;
