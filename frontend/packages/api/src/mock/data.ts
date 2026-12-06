import type { components } from '../schema'

type S = components['schemas']
export type Role = NonNullable<S['User']['role']>

/**
 * Dữ liệu giả lập bám openapi.yaml v0.3 — CHỈ dùng cho dev/test frontend khi chưa có API thật.
 * Tài khoản demo (mật khẩu chung MOCK_PASSWORD) chỉ tồn tại trong mock, không phải tài khoản thật.
 */
export const MOCK_PASSWORD = 'demo1234'

export const users: (S['User'] & { role: Role })[] = [
  { id: 1, username: 'owner', full_name: 'Chủ shop Sỹ Mai', role: 'OWNER', max_discount_pct: 100 },
  { id: 2, username: 'manager', full_name: 'Quản lý Hằng', role: 'MANAGER', max_discount_pct: 20 },
  { id: 3, username: 'cashier', full_name: 'Thu ngân Lan', role: 'CASHIER', max_discount_pct: 5 },
  { id: 4, username: 'kho', full_name: 'Thủ kho Tuấn', role: 'WAREHOUSE', max_discount_pct: 0 },
]

const brands = {
  meiji: { id: 1, name: 'Meiji' },
  morinaga: { id: 2, name: 'Morinaga' },
  aptamil: { id: 3, name: 'Aptamil' },
  merries: { id: 4, name: 'Merries' },
  huggies: { id: 5, name: 'Huggies' },
  bobby: { id: 6, name: 'Bobby' },
}
const cats = {
  milk: { id: 1, name: 'Sữa bột' },
  liquid: { id: 2, name: 'Sữa nước' },
  diaper: { id: 3, name: 'Bỉm/Tã' },
  food: { id: 4, name: 'Ăn dặm' },
}

let unitSeq = 100
let barcodeSeq = 4902705000000
function unit(name: string, factor: number, price: number, extra: Partial<S['Unit']> = {}): S['Unit'] {
  return {
    id: ++unitSeq,
    name,
    factor,
    is_base: factor === 1,
    price,
    web_price: null,
    compare_at_price: null,
    barcodes: [String(++barcodeSeq)],
    ...extra,
  }
}

function product(
  id: number,
  sku: string,
  name: string,
  brand: { id: number; name: string },
  category: { id: number; name: string },
  base: string,
  units: S['Unit'][],
  onHand: number,
  extra: Partial<S['Product']> = {},
): S['Product'] {
  return {
    id,
    sku,
    name,
    slug: sku.toLowerCase(),
    brand,
    category,
    age_ranges: ['ALL'],
    size_label: null,
    base_unit_name: base,
    units,
    tags: [],
    images: [],
    min_stock: 6,
    track_expiry: true,
    stock: { on_hand: onHand, reserved: 0 },
    is_active: true,
    is_web_visible: true,
    ...extra,
  }
}

export const products: S['Product'][] = [
  product(1, 'MJ0-800', 'Sữa Meiji số 0 800g', brands.meiji, cats.milk, 'Lon',
    [unit('Lon', 1, 520000), unit('Thùng', 6, 3000000)], 8,
    { age_ranges: ['0_6M', '6_12M'], size_label: '800g', tags: ['FAR_EXPIRY', 'CASE_SAVING'] }),
  product(2, 'MJ9-800', 'Sữa Meiji số 9 800g', brands.meiji, cats.milk, 'Lon',
    [unit('Lon', 1, 495000), unit('Thùng', 6, 2850000)], 14, { age_ranges: ['1_3Y'], size_label: '800g' }),
  product(3, 'MRN-HP1', 'Sữa Morinaga Hagukumi số 1 850g', brands.morinaga, cats.milk, 'Lon',
    [unit('Lon', 1, 545000)], 3, { age_ranges: ['0_6M'], size_label: '850g', tags: ['GIFT'] }),
  product(4, 'APT-PF1', 'Sữa Aptamil Profutura 1 800g', brands.aptamil, cats.milk, 'Lon',
    [unit('Lon', 1, 680000)], 7, { age_ranges: ['0_6M'], size_label: '800g' }),
  product(5, 'MRS-M58', 'Bỉm Merries quần M58', brands.merries, cats.diaper, 'Bịch',
    [unit('Bịch', 1, 520000), unit('Combo 2 Bịch', 2, 1010000)], 22,
    { size_label: 'M', track_expiry: false, tags: ['GIFT'] }),
  product(6, 'HGS-L68', 'Bỉm Huggies dán L68', brands.huggies, cats.diaper, 'Bịch',
    [unit('Bịch', 1, 389000)], 2, { size_label: 'L', track_expiry: false }),
  product(7, 'BOB-NB70', 'Bỉm Bobby sơ sinh NB70', brands.bobby, cats.diaper, 'Bịch',
    [unit('Bịch', 1, 165000)], 30, { size_label: 'NB', track_expiry: false, age_ranges: ['0_6M'] }),
  product(8, 'MJ-LQ180', 'Sữa nước Meiji 180ml', brands.meiji, cats.liquid, 'Hộp',
    [unit('Hộp', 1, 28000), unit('Lốc', 4, 108000), unit('Thùng', 24, 630000)], 96,
    { age_ranges: ['1_3Y', '3Y_PLUS'], size_label: '180ml' }),
]

const today = new Date()
function addDays(n: number): string {
  const d = new Date(today)
  d.setDate(d.getDate() + n)
  return d.toISOString().slice(0, 10)
}

export const batches: S['Batch'][] = [
  { id: 1, product_id: 1, product_name: 'Sữa Meiji số 0 800g', batch_code: 'MJ2405A', expiry_date: addDays(14), qty_on_hand: 3, unit_cost: 455000, is_blocked: false },
  { id: 2, product_id: 1, product_name: 'Sữa Meiji số 0 800g', batch_code: 'MJ2411C', expiry_date: addDays(380), qty_on_hand: 5, unit_cost: 460000, is_blocked: false },
  { id: 3, product_id: 4, product_name: 'Sữa Aptamil Profutura 1 800g', batch_code: 'AP2311', expiry_date: addDays(40), qty_on_hand: 7, unit_cost: 600000, is_blocked: false },
  { id: 4, product_id: 3, product_name: 'Sữa Morinaga Hagukumi số 1 850g', batch_code: 'MR2502', expiry_date: addDays(150), qty_on_hand: 3, unit_cost: 480000, is_blocked: false },
  { id: 5, product_id: 2, product_name: 'Sữa Meiji số 9 800g', batch_code: 'MJ9-2410', expiry_date: addDays(-3), qty_on_hand: 2, unit_cost: 430000, is_blocked: true },
  { id: 6, product_id: 2, product_name: 'Sữa Meiji số 9 800g', batch_code: 'MJ9-2506', expiry_date: addDays(520), qty_on_hand: 12, unit_cost: 432000, is_blocked: false },
  { id: 7, product_id: 8, product_name: 'Sữa nước Meiji 180ml', batch_code: 'ML2601', expiry_date: addDays(75), qty_on_hand: 96, unit_cost: 22000, is_blocked: false },
]

export const customers: S['Customer'][] = [
  { id: 152, code: 'KH000152', name: 'Chị Hoa', phone: '0912345678', address: '12 Lê Lợi', debt_balance: 350000, debt_limit: 2000000, total_spent: 18450000 },
  { id: 153, code: 'KH000153', name: 'Anh Minh', phone: '0987654321', address: null, debt_balance: 0, debt_limit: 0, total_spent: 2350000 },
  { id: 154, code: 'KH000154', name: 'Chị Thảo', phone: '0365111222', address: '45 Trần Phú', debt_balance: 1200000, debt_limit: 1500000, total_spent: 9800000 },
]

/** Bỏ dấu tiếng Việt + chữ thường (mô phỏng unaccent ở server). */
export function fold(s: string): string {
  return s.normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/đ/g, 'd').replace(/Đ/g, 'D').toLowerCase()
}

export function daysLeft(date: string | null | undefined): number | null {
  if (!date) return null
  const ms = new Date(date + 'T00:00:00').getTime() - new Date(today.toISOString().slice(0, 10) + 'T00:00:00').getTime()
  return Math.round(ms / 86400000)
}
