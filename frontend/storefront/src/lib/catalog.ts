import type { Product } from './types'

/** Chỉ mục tìm kiếm gọn (tải lười khi khách lọc/tìm): đủ để lọc + sắp xếp, không chứa dữ liệu thẻ đầy đủ. */
export interface IndexEntry {
  /** slug */
  s: string
  /** tên + hãng đã bỏ dấu, viết thường */
  n: string
  /** slug hãng */
  b: string
  /** giá đơn vị hiển thị */
  p: number
  /** danh mục (cat:*) */
  c: string[]
  /** độ tuổi */
  a: string[]
  /** size */
  z: string
  /** shard chứa dữ liệu đầy đủ */
  h: number
}

export const SHARD_SIZE = 48
export const PAGE_SIZE = 24

export const PRICE_RANGES = [
  { key: 'lt200', label: 'Dưới 200.000đ', min: 0, max: 200000 },
  { key: '200-500', label: '200.000đ – 500.000đ', min: 200000, max: 500000 },
  { key: '500-1000', label: '500.000đ – 1.000.000đ', min: 500000, max: 1000000 },
  { key: 'gt1000', label: 'Trên 1.000.000đ', min: 1000000, max: Infinity },
] as const

export const fold = (s: string) =>
  s.normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/đ/g, 'd').replace(/Đ/g, 'D').toLowerCase()
export const slugOf = (s: string) => fold(s).replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
export const priceOf = (p: Product) => (p.units.find((u) => u.in_stock) ?? p.units[0])?.price ?? 0

export interface Filters {
  q: string
  cat: string
  age: string
  brands: string[]
  size: string
  price: string
  sort: string
}
export const EMPTY: Filters = { q: '', cat: '', age: '', brands: [], size: '', price: '', sort: 'popular' }
export const isDefault = (f: Filters) => !f.q && !f.cat && !f.age && !f.brands.length && !f.size && !f.price && f.sort === 'popular'

export function buildIndex(items: Product[]): IndexEntry[] {
  return items.map((p, i) => ({
    s: p.slug,
    n: fold(`${p.name} ${p.brand}`),
    b: slugOf(p.brand),
    p: priceOf(p),
    c: p.tags.filter((t) => t.startsWith('cat:')).map((t) => t.slice(4)),
    a: p.age_ranges,
    z: p.size_label ?? '',
    h: Math.floor(i / SHARD_SIZE),
  }))
}

/** Lọc + sắp xếp trên chỉ mục (thứ tự gốc = phổ biến). Trả về danh sách entry đã lọc. */
export function filterIndex(index: IndexEntry[], f: Filters): IndexEntry[] {
  const tokens = fold(f.q).trim().split(/\s+/).filter(Boolean)
  const range = PRICE_RANGES.find((r) => r.key === f.price)
  let rows = index.filter((e) => {
    if (tokens.length && !tokens.every((t) => e.n.includes(t))) return false
    if (f.cat && !e.c.includes(f.cat)) return false
    if (f.age && !e.a.includes(f.age)) return false
    if (f.brands.length && !f.brands.includes(e.b)) return false
    if (f.size && e.z !== f.size) return false
    if (range && !(e.p >= range.min && e.p < range.max)) return false
    return true
  })
  if (f.sort === 'price_asc') rows = [...rows].sort((a, b) => a.p - b.p)
  if (f.sort === 'price_desc') rows = [...rows].sort((a, b) => b.p - a.p)
  return rows
}

export function fromSearch(search: string): Filters {
  const sp = new URLSearchParams(search)
  return {
    q: sp.get('q') ?? '',
    cat: sp.get('category') ?? '',
    age: sp.get('age') ?? '',
    brands: (sp.get('brand') ?? '').split(',').filter(Boolean),
    size: sp.get('size') ?? '',
    price: sp.get('price') ?? '',
    sort: sp.get('sort') ?? 'popular',
  }
}
export function toSearch(f: Filters): string {
  const sp = new URLSearchParams()
  if (f.q) sp.set('q', f.q)
  if (f.cat) sp.set('category', f.cat)
  if (f.age) sp.set('age', f.age)
  if (f.brands.length) sp.set('brand', f.brands.join(','))
  if (f.size) sp.set('size', f.size)
  if (f.price) sp.set('price', f.price)
  if (f.sort !== 'popular') sp.set('sort', f.sort)
  const s = sp.toString()
  return s ? `?${s}` : ''
}
