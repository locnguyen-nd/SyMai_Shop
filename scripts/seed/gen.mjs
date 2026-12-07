// Sinh bộ dữ liệu thật để test: node scripts/seed/gen.mjs
// Kết quả: scripts/seed/seed.sql (idempotent, chạy lại được) + scripts/seed/images/**.svg (ảnh minh họa, key trong R2: seed/...).
// Dữ liệu là dữ liệu mẫu cho môi trường dev/staging, KHÔNG chạy trên production thật.
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = dirname(fileURLToPath(import.meta.url));
const q = (s) => (s == null ? 'NULL' : `'${String(s).replace(/'/g, "''")}'`);
const slugify = (s) =>
  s.normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/đ/g, 'd').replace(/Đ/g, 'D').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
const ean = (seed) => {
  let d = String(890000000000 + seed * 137).padStart(12, '0').slice(0, 12);
  let s = 0;
  for (let i = 0; i < 12; i++) s += Number(d[i]) * (i % 2 ? 3 : 1);
  return d + ((10 - (s % 10)) % 10);
};

// ---------- ảnh SVG minh họa ----------
const palette = { Meiji: '#d6336c', Morinaga: '#f08c00', Aptamil: '#1971c2', Nutifood: '#2f9e44', Vinamilk: '#1c7ed6', Dielac: '#e8590c', Similac: '#7048e8', Abbott: '#0c8599', Merries: '#e64980', Huggies: '#1864ab', Bobby: '#37b24d', Pampers: '#0b7285', Moony: '#f76707', Pigeon: '#fab005', 'TH true MILK': '#2b8a3e', Nestle: '#c92a2a', Cerelac: '#e67700', Gerber: '#5f3dc4' };
function productSvg(name, brand, size) {
  const c = palette[brand] || '#495057';
  const lines = name.length > 22 ? [name.slice(0, name.lastIndexOf(' ', 22)), name.slice(name.lastIndexOf(' ', 22) + 1)] : [name];
  return `<svg xmlns="http://www.w3.org/2000/svg" width="800" height="800" viewBox="0 0 800 800"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#fff"/><stop offset="1" stop-color="${c}" stop-opacity=".18"/></linearGradient></defs><rect width="800" height="800" fill="url(#g)"/><rect x="250" y="120" width="300" height="520" rx="36" fill="${c}"/><rect x="250" y="120" width="300" height="70" rx="36" fill="#fff" fill-opacity=".25"/><circle cx="400" cy="330" r="86" fill="#fff"/><text x="400" y="345" font-family="Arial,sans-serif" font-size="44" font-weight="700" fill="${c}" text-anchor="middle">${esc(brand)}</text><text x="400" y="480" font-family="Arial,sans-serif" font-size="30" fill="#fff" text-anchor="middle">${esc(size || '')}</text><text x="400" y="710" font-family="Arial,sans-serif" font-size="34" fill="#212529" text-anchor="middle">${lines.map((l, i) => `<tspan x="400" dy="${i ? 40 : 0}">${esc(l)}</tspan>`).join('')}</text></svg>`;
}
const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;');
function bannerSvg(title, sub, c1, c2, w = 1200, h = 400) {
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="${c1}"/><stop offset="1" stop-color="${c2}"/></linearGradient></defs><rect width="${w}" height="${h}" fill="url(#g)"/><circle cx="${w - 140}" cy="${h / 2}" r="${h * 0.32}" fill="#fff" fill-opacity=".18"/><text x="60" y="${h / 2 - 10}" font-family="Arial,sans-serif" font-size="${Math.round(h / 7)}" font-weight="700" fill="#fff">${esc(title)}</text><text x="60" y="${h / 2 + h / 8}" font-family="Arial,sans-serif" font-size="${Math.round(h / 13)}" fill="#fff" fill-opacity=".92">${esc(sub)}</text></svg>`;
}
const files = {};
const img = (key, svg) => (files[key] = svg);

// ---------- danh mục ----------
const brands = Object.keys(palette);
const cats = [
  ['sua-bot', 'Sữa bột', 1], ['sua-nuoc', 'Sữa nước & sữa tươi', 2], ['bim-ta', 'Bỉm / Tã', 3], ['an-dam', 'Ăn dặm', 4], ['phu-kien', 'Phụ kiện mẹ và bé', 5],
];

// [brand, tên, cat, tuổi[], size, đơn vị gốc, giá gốc(đ), đơn vị lớn?{name,factor,pct giảm}, tags, min]
const P = [];
const add = (...a) => P.push(a);
// Sữa bột
for (const [n, price] of [['số 0 800g', 585000], ['số 9 800g', 560000], ['số 0 gói thanh 24 thanh', 690000]]) add('Meiji', `Sữa Meiji ${n}`, 'sua-bot', n.includes('số 0') ? ['0_6M'] : ['1_3Y'], n.split(' ').slice(-1)[0], 'Lon', price, { name: 'Thùng', factor: 6, pct: 4 }, [], 12);
for (const [n, price, a] of [['Hello Smile số 1 850g', 695000, ['6_12M']], ['Hello Smile số 2 850g', 675000, ['6_12M']], ['Hello Smile số 3 850g', 640000, ['1_3Y']], ['Kodomil 850g', 520000, ['3Y_PLUS']]]) add('Morinaga', `Sữa Morinaga ${n}`, 'sua-bot', a, '850g', 'Lon', price, { name: 'Thùng', factor: 6, pct: 4 }, [], 10);
for (const [n, price, a] of [['Profutura Duo số 1 800g', 890000, ['0_6M']], ['Profutura Duo số 2 800g', 860000, ['6_12M']], ['Profutura Duo số 3 800g', 790000, ['1_3Y']], ['Essensis số 4 800g', 690000, ['3Y_PLUS']]]) add('Aptamil', `Sữa Aptamil ${n}`, 'sua-bot', a, '800g', 'Lon', price, { name: 'Thùng', factor: 6, pct: 3 }, ['GIFT'], 8);
for (const [n, price, a] of [['Grow Plus+ 900g', 365000, ['1_3Y']], ['Nuti IQ Gold step 1 900g', 420000, ['0_6M']], ['Nuti IQ Gold step 2 900g', 405000, ['6_12M']], ['Diecerna 400g', 285000, ['ALL']]]) add('Nutifood', `Sữa Nutifood ${n}`, 'sua-bot', a, n.includes('400g') ? '400g' : '900g', 'Lon', price, { name: 'Thùng', factor: 12, pct: 5 }, [], 12);
for (const [n, price, a] of [['Optimum Gold 3 900g', 395000, ['1_3Y']], ['Dielac Alpha Gold 2 900g', 285000, ['6_12M']], ['Dielac Grow Plus 2+ 900g', 335000, ['1_3Y']], ['Dielac Pedia 400g', 215000, ['1_3Y']]]) add(n.startsWith('Optimum') ? 'Vinamilk' : 'Dielac', `Sữa ${n.startsWith('Optimum') ? 'Vinamilk' : 'Vinamilk'} ${n}`, 'sua-bot', a, n.includes('400g') ? '400g' : '900g', 'Lon', price, { name: 'Thùng', factor: 12, pct: 5 }, [], 12);
for (const [n, price, a] of [['Gold số 1 850g', 880000, ['0_6M']], ['Eye-Q Plus số 2 850g', 640000, ['6_12M']]]) add('Similac', `Sữa Similac ${n}`, 'sua-bot', a, '850g', 'Lon', price, { name: 'Thùng', factor: 6, pct: 3 }, [], 6);
for (const [n, price, a] of [['Grow Gold 3 900g', 575000, ['1_3Y']], ['PediaSure Vani 850g', 745000, ['1_3Y', '3Y_PLUS']]]) add('Abbott', `Sữa Abbott ${n}`, 'sua-bot', a, n.includes('850g') ? '850g' : '900g', 'Lon', price, { name: 'Thùng', factor: 6, pct: 3 }, ['CASE_SAVING'], 6);
// Sữa nước
for (const [b, n, price, f] of [['TH true MILK', 'Sữa tươi tiệt trùng TH true MILK ít đường 180ml', 8800, 48], ['TH true MILK', 'Sữa tươi TH true MILK nguyên chất 1 lít', 38500, 12], ['Vinamilk', 'Sữa tươi Vinamilk 100% có đường 180ml', 7600, 48], ['Vinamilk', 'Sữa tươi Vinamilk ADM Gold 110ml (lốc 4)', 28000, 12], ['Nutifood', 'Sữa bột pha sẵn Nuvi Grow 110ml', 8200, 48], ['Nestle', 'Sữa Milo hộp 180ml (lốc 4)', 29000, 12]]) add(b, n, 'sua-nuoc', ['ALL'], null, 'Hộp', price, { name: 'Thùng', factor: f, pct: 6 }, [], 24);
// Bỉm
for (const [b, n, size, price, f] of [['Bobby', 'Bỉm dán Bobby Fresh', 'NB', 189000, 6], ['Bobby', 'Bỉm dán Bobby Fresh', 'S', 205000, 6], ['Bobby', 'Bỉm quần Bobby Extra Soft Dry', 'L', 245000, 6], ['Bobby', 'Bỉm quần Bobby Extra Soft Dry', 'XL', 255000, 6], ['Merries', 'Bỉm dán Merries', 'NB', 285000, 4], ['Merries', 'Bỉm quần Merries', 'M', 395000, 4], ['Merries', 'Bỉm quần Merries', 'L', 410000, 4], ['Huggies', 'Bỉm quần Huggies Dry', 'L', 275000, 4], ['Huggies', 'Bỉm dán Huggies Dry', 'S', 235000, 4], ['Pampers', 'Bỉm quần Pampers Giữ Dáng', 'M', 285000, 4], ['Pampers', 'Bỉm quần Pampers Giữ Dáng', 'XL', 310000, 4], ['Moony', 'Bỉm quần Moony Natural', 'L', 345000, 4], ['Moony', 'Bỉm dán Moony Natural', 'NB', 355000, 4]]) add(b, `${n} size ${size}`, 'bim-ta', size === 'NB' || size === 'S' ? ['0_6M'] : size === 'M' ? ['6_12M'] : ['1_3Y'], size, 'Bịch', price, { name: 'Thùng', factor: f, pct: 4 }, size === 'NB' ? [] : ['CASE_SAVING'], 10);
// Ăn dặm
for (const [b, n, price, a] of [['Nestle', 'Bột ăn dặm Cerelac gạo sữa 200g', 69000, ['6_12M']], ['Cerelac', 'Bột ăn dặm Cerelac yến mạch rau củ 200g', 72000, ['6_12M']], ['Gerber', 'Cháo dinh dưỡng Gerber bí đỏ 113g', 49000, ['6_12M']], ['Meiji', 'Bánh ăn dặm Meiji Hohoemi 12 gói', 85000, ['6_12M']], ['Nutifood', 'Bột ăn dặm Nuti gà rau củ 200g', 58000, ['6_12M', '1_3Y']], ['Pigeon', 'Bánh quy Pigeon Bonbon vị sữa', 42000, ['1_3Y']]]) add(b, n, 'an-dam', a, null, 'Hộp', price, { name: 'Thùng', factor: 24, pct: 5 }, [], 12);
// Phụ kiện
for (const [b, n, price] of [['Pigeon', 'Bình sữa Pigeon cổ rộng PP 240ml', 145000], ['Pigeon', 'Núm ti Pigeon cổ rộng size M', 89000], ['Pigeon', 'Khăn ướt Pigeon 100 tờ', 52000], ['Pigeon', 'Nước rửa bình sữa Pigeon 700ml', 98000], ['Huggies', 'Khăn ướt Huggies không mùi 80 tờ', 45000], ['Bobby', 'Khăn ướt Bobby 100 tờ', 38000]]) add(b, n, 'phu-kien', ['ALL'], null, 'Cái', price, null, [], 6);

const products = P.map((p, i) => {
  const [brand, name, cat, ages, size, unit, price, big, tags, min] = p;
  return { i, brand, name, cat, ages, size, unit, price, big, tags, min, sku: `SM${String(i + 1).padStart(4, '0')}`, slug: slugify(name + (size && !name.includes(size) ? ' ' + size : '')) };
});
const seenSlug = new Set();
for (const p of products) { while (seenSlug.has(p.slug)) p.slug += '-' + p.i; seenSlug.add(p.slug); }
for (const p of products) img(`seed/p/${p.sku}.svg`, productSvg(p.name.replace(/^(Sữa|Bỉm dán|Bỉm quần|Bột ăn dặm) /, ''), p.brand, p.size || p.unit));

// ---------- SQL ----------
const o = [];
const w = (s) => o.push(s);
w('-- File sinh tự động bởi scripts/seed/gen.mjs. Chạy: psql "$DATABASE_URL" -f scripts/seed/seed.sql  (chạy lại an toàn).');
w('-- CHỈ dùng cho dev/staging. Ảnh: upload scripts/seed/images/seed/** lên R2 (cùng key) hoặc copy vào thư mục phục vụ ảnh.');
w('BEGIN;');
w(`INSERT INTO brands (name, slug, sort_order) VALUES ${brands.map((b, i) => `(${q(b)},${q(slugify(b))},${i})`).join(',')} ON CONFLICT (name) DO NOTHING;`);
w(`INSERT INTO categories (name, slug, sort_order) VALUES ${cats.map(([s, n, o2]) => `(${q(n)},${q(s)},${o2})`).join(',')} ON CONFLICT (slug) DO NOTHING;`);

const suppliers = [['NCC01', 'Công ty TNHH Phân phối Sữa Bình Minh', '0283812345'], ['NCC02', 'Đại lý Bỉm Sữa Hoàng Gia', '0909123456'], ['NCC03', 'Nhà phân phối Meiji - Morinaga miền Nam', '0938765432'], ['NCC04', 'Công ty Phú Gia Bảo (ăn dặm, phụ kiện)', '0911222333'], ['NCC05', 'Đại lý Vinamilk - TH Quận 3', '0977888999']];
w(`INSERT INTO suppliers (code, name, phone, address) VALUES ${suppliers.map(([c, n, ph]) => `(${q(c)},${q(n)},${q(ph)},'TP. Hồ Chí Minh')`).join(',')} ON CONFLICT (code) DO NOTHING;`);
const supOf = (p) => (['Meiji', 'Morinaga'].includes(p.brand) ? 'NCC03' : p.cat === 'bim-ta' ? 'NCC02' : ['an-dam', 'phu-kien'].includes(p.cat) ? 'NCC04' : ['Vinamilk', 'TH true MILK', 'Dielac'].includes(p.brand) ? 'NCC05' : 'NCC01');

for (const p of products) {
  const imgs = JSON.stringify([{ key: `seed/p/${p.sku}.svg`, w: 800 }]);
  const desc = `${p.name} chính hãng, hàng mới, date xa. ${p.cat === 'sua-bot' ? 'Bảo quản nơi khô ráo, đậy kín nắp sau khi mở và dùng trong 4 tuần.' : p.cat === 'bim-ta' ? 'Thấm hút nhanh, mềm mại, thoáng khí cho làn da nhạy cảm của bé.' : 'Giao nhanh nội thành, đổi trả trong 7 ngày nếu lỗi nhà sản xuất.'}`;
  w(`INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name, description, images, tags, min_stock, track_expiry, is_web_visible)
SELECT ${q(p.sku)}, ${q(p.name)}, ${q(p.slug)}, (SELECT id FROM brands WHERE name=${q(p.brand)}), (SELECT id FROM categories WHERE slug=${q(p.cat)}), '{${p.ages.join(',')}}'::age_range[], ${q(p.size)}, ${q(p.unit)}, ${q(desc)}, ${q(imgs)}::jsonb, '{${p.tags.join(',')}}', ${p.min * 1}, ${p.cat === 'phu-kien' ? 'false' : 'true'}, true
ON CONFLICT (sku) DO NOTHING;`);
  w(`INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, is_sellable, is_web_visible, sort_order) SELECT id, ${q(p.unit)}, 1, true, ${p.price}, ${Math.round(p.price * 0.99 / 1000) * 1000 || p.price}, true, true, 0 FROM products WHERE sku=${q(p.sku)} ON CONFLICT (product_id, name) DO NOTHING;`);
  w(`INSERT INTO barcodes (code, unit_id) SELECT ${q(ean(p.i * 2 + 1))}, u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku=${q(p.sku)} AND u.is_base ON CONFLICT (code) DO NOTHING;`);
  if (p.big) {
    const bp = Math.round((p.price * p.big.factor * (100 - p.big.pct)) / 100 / 1000) * 1000;
    w(`INSERT INTO product_units (product_id, name, factor, is_base, price, is_sellable, is_web_visible, sort_order) SELECT id, ${q(p.big.name)}, ${p.big.factor}, false, ${bp}, true, true, 1 FROM products WHERE sku=${q(p.sku)} ON CONFLICT (product_id, name) DO NOTHING;`);
    w(`INSERT INTO barcodes (code, unit_id) SELECT ${q(ean(p.i * 2 + 2))}, u.id FROM product_units u JOIN products pr ON pr.id=u.product_id WHERE pr.sku=${q(p.sku)} AND NOT u.is_base ON CONFLICT (code) DO NOTHING;`);
  }
  // lô hàng: lô 1 cận date (một số SP), lô 2 date xa; một vài SP sắp hết để có cảnh báo
  const near = p.i % 7 === 0 ? 45 : p.i % 5 === 0 ? 150 : 330;
  const far = p.cat === 'phu-kien' ? null : 420 + (p.i % 4) * 60;
  const costPct = 0.82;
  const cost = Math.round((p.price * costPct) / 100) * 100;
  const low = p.i % 11 === 0;
  const batches = [[`SEED-A${p.sku}`, p.cat === 'phu-kien' ? null : near, low ? 2 : 12 + (p.i % 9) * 3]];
  if (!low && far) batches.push([`SEED-B${p.sku}`, far, 24 + (p.i % 6) * 6]);
  for (const [code, days, qty] of batches) {
    w(`INSERT INTO stock_batches (product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
SELECT pr.id, ${q(code)}, ${days == null ? 'NULL' : `current_date + ${days}`}, ${cost}, ${qty}, ${qty}, (SELECT id FROM suppliers WHERE code=${q(supOf(p))})
FROM products pr WHERE pr.sku=${q(p.sku)} AND NOT EXISTS (SELECT 1 FROM stock_batches b WHERE b.product_id=pr.id AND b.batch_code=${q(code)});`);
  }
}
w(`INSERT INTO stock_movements (batch_id, product_id, type, qty_delta, ref_type, ref_id)
SELECT b.id, b.product_id, 'OPENING', b.qty_received, 'seed', b.id FROM stock_batches b WHERE b.batch_code LIKE 'SEED-%'
 AND NOT EXISTS (SELECT 1 FROM stock_movements m WHERE m.batch_id=b.id AND m.ref_type='seed');`);
w(`INSERT INTO product_stock (product_id, warehouse_id, qty_on_hand)
SELECT product_id, warehouse_id, SUM(qty_on_hand) FROM stock_batches WHERE batch_code LIKE 'SEED-%' GROUP BY product_id, warehouse_id
ON CONFLICT (product_id, warehouse_id) DO UPDATE SET qty_on_hand = EXCLUDED.qty_on_hand, updated_at = now();`);

// nhãn: gắn thủ công cho SP có tag (nhãn AUTO date xa do job tính)
w(`INSERT INTO product_label_links (product_id, label_id, source)
SELECT p.id, l.id, 'MANUAL' FROM products p JOIN product_labels l ON l.code = CASE WHEN 'GIFT' = ANY(p.tags) THEN 'gift' WHEN 'CASE_SAVING' = ANY(p.tags) THEN 'case_saving' END
WHERE p.sku LIKE 'SM%' AND (p.tags && ARRAY['GIFT','CASE_SAVING']) ON CONFLICT DO NOTHING;`);

// khách hàng
const names = ['Nguyễn Thị Lan', 'Trần Thu Hà', 'Lê Minh Châu', 'Phạm Ngọc Anh', 'Hoàng Thị Mai', 'Vũ Thanh Tâm', 'Đặng Thúy Hằng', 'Bùi Kim Ngân', 'Đỗ Phương Linh', 'Ngô Thị Hương', 'Dương Bích Ngọc', 'Lý Thu Trang', 'Phan Thị Yến', 'Võ Hồng Nhung', 'Đinh Thảo Vy', 'Trương Mỹ Duyên', 'Huỳnh Thanh Thảo', 'Lâm Quỳnh Như', 'Mai Thị Hoa', 'Cao Ngọc Diệp'];
w(`INSERT INTO customers (code, phone, name, address, child_birthday, debt_limit) VALUES
${names.map((n, i) => `(${q('KH' + String(i + 1).padStart(6, '0'))},${q('84' + String(900100200 + i * 1111))},${q(n)},${q(`${10 + i} đường số ${i + 1}, Quận ${(i % 12) + 1}, TP.HCM`)},current_date - ${90 + i * 37},${i % 4 === 0 ? 2000000 : 0})`).join(',\n')}
ON CONFLICT (code) DO NOTHING;`);

// banner, khuyến mãi, voucher
const banners = [
  ['Sữa Nhật date xa', 'Meiji - Morinaga giá tốt tuần này', 'HOME_HERO', '/khuyen-mai/tuan-le-sua-nhat', '#e64980', '#f76707'],
  ['Bỉm quần giảm đến 12%', 'Mua thùng tiết kiệm hơn', 'HOME_HERO', '/khuyen-mai/bim-mua-thung', '#1971c2', '#15aabf'],
  ['Flash sale 21h', 'Số lượng có hạn', 'HOME_HERO', '/khuyen-mai/flash-sale-toi-nay', '#c2255c', '#862e9c'],
  ['Miễn phí tư vấn chọn sữa', 'Chat Zalo với Sỹ Mai Shop', 'HOME_STRIP', '/gioi-thieu', '#2f9e44', '#94d82d'],
  ['Mã MOI50 giảm 50.000đ', 'Cho khách mua lần đầu', 'HOME_STRIP', '/khuyen-mai', '#f08c00', '#fcc419'],
];
banners.forEach(([t, s, pl, link, c1, c2], i) => img(`seed/banners/b${i + 1}.svg`, bannerSvg(t, s, c1, c2, pl === 'HOME_HERO' ? 1200 : 1200, pl === 'HOME_HERO' ? 400 : 160)));
w(`INSERT INTO banners (title, subtitle, image_key, link_url, placement, sort_order, starts_at, ends_at)
SELECT v.t, v.s, v.k, v.l, v.p::banner_placement, v.o, now() - interval '1 day', now() + interval '60 days'
FROM (VALUES ${banners.map(([t, s, pl, l], i) => `(${q(t)},${q(s)},${q(`seed/banners/b${i + 1}.svg`)},${q(l)},${q(pl)},${i})`).join(',')}) AS v(t,s,k,l,p,o)
WHERE NOT EXISTS (SELECT 1 FROM banners b WHERE b.image_key = v.k);`);

const S = (kw) => { const p = products.find((x) => x.name.includes(kw)); if (!p) throw new Error('no product ' + kw); return p.sku; };
const pu = (sku, unitIdx = 0) => `(SELECT u.id FROM product_units u JOIN products p ON p.id=u.product_id WHERE p.sku=${q(sku)} ORDER BY u.is_base ${unitIdx ? 'ASC' : 'DESC'} LIMIT 1)`;
const sk = (brand, cat) => products.filter((p) => (!brand || p.brand === brand) && (!cat || p.cat === cat));
const promos = [
  { slug: 'tuan-le-sua-nhat', name: 'Tuần lễ sữa Nhật', type: 'ITEM_PRICE', desc: 'Giảm giá sữa Meiji và Morinaga trong tuần lễ, áp dụng cả POS và web.', days: 7, items: [...sk('Meiji', 'sua-bot'), ...sk('Morinaga')].map((p) => ({ sku: p.sku, price: Math.round((p.price * 0.94) / 1000) * 1000 })) },
  { slug: 'bim-mua-thung', name: 'Bỉm mua thùng tiết kiệm', type: 'ITEM_PRICE', desc: 'Mua nguyên thùng bỉm Bobby, Merries, Huggies giảm thêm.', days: 30, items: sk(null, 'bim-ta').filter((p) => p.big).slice(0, 8).map((p) => ({ sku: p.sku, big: true, price: Math.round((p.price * p.big.factor * 0.9) / 1000) * 1000 })) },
  { slug: 'flash-sale-toi-nay', name: 'Flash sale tối nay', type: 'FLASH_SALE', desc: 'Giá sốc trong khung giờ vàng, số lượng có hạn.', days: 2, items: sk('Aptamil').slice(0, 2).concat(sk('Nutifood').slice(0, 2)).map((p) => ({ sku: p.sku, price: Math.round((p.price * 0.88) / 1000) * 1000, limit: 20, per: 2 })) },
  { slug: 'combo-khoi-dau-cho-be', name: 'Combo khởi đầu cho bé sơ sinh', type: 'BUNDLE', desc: 'Sữa Meiji số 0 + bỉm Bobby NB + khăn ướt Pigeon giá combo.', days: 30, items: [S('Meiji số 0 800g'), S('Bobby Fresh size NB'), S('Khăn ướt Pigeon')].map((s) => { const p = products.find((x) => x.sku === s); return { sku: s, price: Math.round((p.price * 0.92) / 1000) * 1000 }; }) },
  { slug: 'mua-sua-tang-khan', name: 'Mua sữa Aptamil tặng khăn ướt', type: 'GIFT', desc: 'Mua 1 lon Aptamil tặng 1 gói khăn ướt Pigeon.', days: 14, items: sk('Aptamil').map((p) => ({ sku: p.sku, gift: 'SM' + String(products.find((x) => x.name.includes('Khăn ướt Pigeon')).i + 1).padStart(4, '0') })) },
];
for (const [i, pr] of promos.entries()) {
  img(`seed/promo/${pr.slug}.svg`, bannerSvg(pr.name, pr.desc.slice(0, 60), ['#e64980', '#1971c2', '#c2255c', '#7048e8', '#2f9e44'][i], ['#f76707', '#15aabf', '#862e9c', '#f783ac', '#94d82d'][i], 1200, 630));
  w(`INSERT INTO promotions (slug, name, type, description, cover_key, starts_at, ends_at, priority)
VALUES (${q(pr.slug)}, ${q(pr.name)}, '${pr.type}', ${q(pr.desc)}, ${q(`seed/promo/${pr.slug}.svg`)}, now() - interval '1 hour', now() + interval '${pr.days} days', ${i}) ON CONFLICT (slug) DO NOTHING;`);
  for (const it of pr.items) {
    const gift = it.gift ? `${pu(it.gift)}` : 'NULL';
    w(`INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty)
SELECT (SELECT id FROM promotions WHERE slug=${q(pr.slug)}), ${pu(it.sku, it.big ? 1 : 0)}, ${it.price ?? 'NULL'}, ${it.limit ?? 'NULL'}, ${it.per ?? 'NULL'}, ${gift}, ${it.gift ? 1 : 'NULL'}
ON CONFLICT (promotion_id, unit_id) DO NOTHING;`);
  }
}
w(`INSERT INTO vouchers (code, name, kind, value, max_discount, min_order, usage_limit, per_phone_limit, new_customer_only, channels, is_public, starts_at, ends_at) VALUES
('MOI50','Giảm 50.000đ cho khách mới','AMOUNT',50000,NULL,500000,500,1,true,'{WEB}',true,now()-interval '1 day',now()+interval '90 days'),
('SUA10','Giảm 10% tối đa 80.000đ','PERCENT',10,80000,800000,300,2,false,'{WEB,POS}',true,now()-interval '1 day',now()+interval '30 days'),
('BIM30','Giảm 30.000đ đơn bỉm từ 600.000đ','AMOUNT',30000,NULL,600000,200,1,false,'{WEB}',true,now()-interval '1 day',now()+interval '45 days'),
('VIP100','Ưu đãi khách thân thiết 100.000đ','AMOUNT',100000,NULL,1500000,100,1,false,'{WEB,POS}',false,now()-interval '1 day',now()+interval '120 days'),
('HETHAN','Mã đã hết hạn (dữ liệu test)','AMOUNT',20000,NULL,0,50,1,false,'{WEB}',true,now()-interval '30 days',now()-interval '1 day')
ON CONFLICT (code) DO NOTHING;`);

// bài viết + trang tĩnh
w(`INSERT INTO post_categories (name, slug, sort_order) VALUES ('Chọn sữa cho bé','chon-sua-cho-be',1),('Chăm sóc bé','cham-soc-be',2),('Ăn dặm','an-dam',3),('Mẹo bỉm sữa','meo-bim-sua',4) ON CONFLICT (slug) DO NOTHING;`);
const posts = [
  ['cach-chon-sua-bot-cho-be-so-sinh', 'Cách chọn sữa bột cho bé sơ sinh', 'chon-sua-cho-be', ['0_6M'], 'Sữa mẹ là tốt nhất, khi cần bổ sung hãy chọn sữa đúng độ tuổi, thành phần gần sữa mẹ và có nguồn gốc rõ ràng.', [S('Meiji số 0 800g'), S('Hello Smile số 1')]],
  ['bang-chon-size-bim-theo-can-nang', 'Bảng chọn size bỉm theo cân nặng của bé', 'meo-bim-sua', ['0_6M', '6_12M'], 'NB dưới 5kg, S 4–8kg, M 6–11kg, L 9–14kg, XL trên 12kg. Chọn theo cân nặng và dáng người của bé.', [S('Bobby Fresh size NB'), S('Merries size L')]],
  ['khi-nao-bat-dau-an-dam', 'Khi nào nên cho bé ăn dặm?', 'an-dam', ['6_12M'], 'Hầu hết bé sẵn sàng ăn dặm từ tròn 6 tháng khi biết ngồi, giữ cổ vững và tỏ ra thích thú với thức ăn.', [S('Cerelac gạo sữa'), S('Gerber')]],
  ['pha-sua-dung-cach-de-be-khong-day-bung', 'Pha sữa đúng cách để bé không đầy bụng', 'cham-soc-be', ['0_6M', '6_12M'], 'Dùng nước đun sôi để nguội còn khoảng 40–50°C, đong đúng muỗng và lắc đều, không pha đặc hơn hướng dẫn.', [S('Profutura Duo số 1')]],
  ['phan-biet-hang-sua-nhat-chinh-hang', 'Phân biệt sữa Nhật chính hãng và hàng xách tay', 'chon-sua-cho-be', ['ALL'], 'Kiểm tra tem phụ tiếng Việt, hạn sử dụng, mã vạch và mua ở cửa hàng uy tín có hóa đơn.', [S('Meiji số 0 800g'), S('Kodomil')]],
  ['bao-quan-sua-bot-sau-khi-mo-lon', 'Bảo quản sữa bột sau khi mở lon', 'cham-soc-be', ['ALL'], 'Đậy kín nắp, để nơi khô ráo thoáng mát, dùng hết trong 4 tuần và không để muỗng ướt trong lon.', [S('Meiji số 9')]],
  ['meo-thay-bim-cho-be-khong-hang', 'Mẹo thay bỉm cho bé không bị hăm', 'meo-bim-sua', ['0_6M'], 'Thay bỉm 3–4 giờ/lần, vệ sinh bằng nước ấm, để da khô hẳn rồi mới mặc bỉm mới.', [S('Bobby Fresh size S')]],
  ['thuc-don-an-dam-7-ngay-cho-be-6-thang', 'Thực đơn ăn dặm 7 ngày cho bé 6 tháng', 'an-dam', ['6_12M'], 'Bắt đầu bằng bột loãng gạo sữa, thêm rau củ từng loại một và theo dõi phản ứng của bé 3 ngày.', [S('Cerelac yến mạch')]],
];
posts.forEach(([slug, title, , , ex], i) => img(`seed/posts/${slug}.svg`, bannerSvg(title.slice(0, 34), ex.slice(0, 56) + '…', ['#e64980', '#1971c2', '#2f9e44', '#f08c00', '#7048e8', '#0c8599', '#c2255c', '#e8590c'][i], '#212529', 1200, 630)));
for (const [slug, title, cat, ages, ex, skus] of posts) {
  const body = `## ${title}\n\n${ex}\n\n### Những điều mẹ cần nhớ\n\n- Đọc kỹ hướng dẫn trên bao bì và hạn sử dụng.\n- Chọn sản phẩm đúng độ tuổi của bé.\n- Cần tư vấn thêm, nhắn Zalo cho Sỹ Mai Shop để được hỗ trợ miễn phí.\n\n### Lời khuyên từ Sỹ Mai Shop\n\nMỗi bé có cơ địa khác nhau. Nếu bé có dấu hiệu bất thường (nôn trớ nhiều, tiêu chảy, nổi mẩn), mẹ nên ngưng sản phẩm mới và hỏi ý kiến bác sĩ nhi khoa.\n\nXem thêm [khuyến mãi đang diễn ra](/khuyen-mai).`;
  w(`INSERT INTO posts (slug, title, excerpt, cover_key, body_md, category_id, tags, age_ranges, status, published_at, reading_minutes, seo_title, seo_description)
SELECT ${q(slug)}, ${q(title)}, ${q(ex)}, ${q(`seed/posts/${slug}.svg`)}, ${q(body)}, (SELECT id FROM post_categories WHERE slug=${q(cat)}), '{me-be}', '{${ages.join(',')}}'::age_range[], 'PUBLISHED', now() - interval '${posts.findIndex((x) => x[0] === slug) + 1} days', 3, ${q(title + ' | Sỹ Mai Shop')}, ${q(ex)}
WHERE NOT EXISTS (SELECT 1 FROM posts WHERE slug=${q(slug)});`);
  skus.forEach((s, j) => w(`INSERT INTO post_products (post_id, product_id, sort_order) SELECT po.id, pr.id, ${j} FROM posts po, products pr WHERE po.slug=${q(slug)} AND pr.sku=${q(s)} ON CONFLICT DO NOTHING;`));
}
const pages = [
  ['gioi-thieu', 'Giới thiệu Sỹ Mai Shop', '## Sỹ Mai Shop\n\nCửa hàng sữa, bỉm và đồ dùng cho mẹ và bé. Hàng chính hãng, date xa, giá rõ ràng, giao nhanh nội thành.\n\n- Tư vấn miễn phí qua Zalo và Messenger\n- Quét mã vạch, hóa đơn rõ ràng\n- Đổi trả khi lỗi nhà sản xuất'],
  ['chinh-sach-doi-tra', 'Chính sách đổi trả', '## Đổi trả\n\nĐổi trả trong 7 ngày với sản phẩm còn nguyên tem, hộp, có hóa đơn. Không đổi trả sữa đã mở nắp, trừ lỗi nhà sản xuất.'],
  ['giao-hang', 'Giao hàng và thanh toán', '## Giao hàng\n\nShop không thu phí vận chuyển (giao nội thành). Thanh toán COD hoặc chuyển khoản VietQR. Đơn đặt trước 17h giao trong ngày.'],
  ['bao-mat', 'Chính sách bảo mật', '## Bảo mật\n\nShop chỉ thu thập tên, số điện thoại và địa chỉ để xử lý đơn hàng, không chia sẻ cho bên thứ ba ngoài đơn vị vận chuyển.'],
];
w(`INSERT INTO pages (slug, title, body_md, seo_description) VALUES ${pages.map(([s, t, b]) => `(${q(s)},${q(t)},${q(b)},${q(t + ' - Sỹ Mai Shop')})`).join(',')} ON CONFLICT (slug) DO NOTHING;`);

// thông tin shop + sổ quỹ mẫu
w(`INSERT INTO settings (key, value) VALUES ('shop_name','"Sỹ Mai Shop"'),('shop_phone','"0909000111"'),('shop_address','"123 Nguyễn Trãi, Quận 5, TP.HCM"'),('shop_hours','"7:30 - 21:30 mỗi ngày"') ON CONFLICT (key) DO NOTHING;`);
w(`INSERT INTO recurring_expenses (category_id, name, amount, account, frequency, day_of_month, auto_post, next_run_date)
SELECT c.id, v.n, v.a, v.ac::cash_account, 'MONTHLY', v.d, v.ap, date_trunc('month', current_date)::date + (v.d - 1) + CASE WHEN extract(day from current_date) > v.d THEN interval '1 month' ELSE interval '0' END
FROM (VALUES ('Thuê mặt bằng',12000000,'BANK',5,true),('Tiền điện',1800000,'BANK',10,false)) AS v(n,a,ac,d,ap)
JOIN LATERAL (SELECT id FROM cash_categories WHERE kind='RECURRING' AND direction='OUT' ORDER BY id OFFSET (CASE WHEN v.n='Tiền điện' THEN 1 ELSE 0 END) LIMIT 1) c ON true
WHERE NOT EXISTS (SELECT 1 FROM recurring_expenses r WHERE r.name=v.n);`);
w('COMMIT;');

mkdirSync(join(root, 'images'), { recursive: true });
for (const [k, svg] of Object.entries(files)) {
  const f = join(root, 'images', k);
  mkdirSync(dirname(f), { recursive: true });
  writeFileSync(f, svg);
}
writeFileSync(join(root, 'seed.sql'), o.join('\n') + '\n');
console.log(`products=${products.length} images=${Object.keys(files).length}`);
