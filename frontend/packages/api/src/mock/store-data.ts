import type { components } from '../schema'
import { fold, products } from './data'

type S = components['schemas']
type Unit = NonNullable<S['StoreProduct']['units']>[number]

/**
 * Dữ liệu Storefront mock, thuần (không phụ thuộc msw) để Astro SSG đọc thẳng khi build không cần backend.
 * handler MSW ở ./store.ts dùng lại cùng các hàm này.
 */

const SOLD_OUT = new Set([3]) // Morinaga: hết hàng (hiển thị nhãn "Hết hàng")
const CAT_SLUG: Record<number, string> = { 1: 'sua-bot', 2: 'sua-nuoc', 3: 'bim-ta', 4: 'an-dam' }
const IMG: Record<number, string> = { 1: '/img/milk.svg', 2: '/img/box.svg', 3: '/img/diaper.svg', 4: '/img/food.svg' }

/** Giá khuyến mãi đang chạy (% giảm) theo `slug|tên đơn vị` — giá StoreProduct là giá hiệu lực, compare_at_price là giá gốc. */
export const SALE_PCT: Record<string, number> = {
  'sua-aptamil-profutura-1-800g|Lon': 7,
  'sua-nuoc-meiji-180ml|Hộp': 10,
  'sua-nuoc-meiji-180ml|Lốc': 5,
}
export const saleKey = (slug: string, unitName: string) => `${slug}|${unitName}`

export const slugify = (s: string) => fold(s).replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')

/** Tồn nội bộ (đơn vị cơ sở) và hệ số quy đổi theo unit_id — không lộ ra API công khai. */
export const unitIndex = new Map<number, { productId: number; factor: number; price: number; name: string }>()
export const stock = new Map<number, number>()

function toStore(p: S['Product']): S['StoreProduct'] {
  const sold = SOLD_OUT.has(p.id!) || (p.stock?.on_hand ?? 0) <= 0
  const baseUnit = p.units?.find((u) => u.is_base) ?? p.units?.[0]
  stock.set(p.id!, SOLD_OUT.has(p.id!) ? 0 : (p.stock?.on_hand ?? 0))
  const units: Unit[] = (p.units ?? []).map((u) => {
    const base = u.web_price ?? u.price!
    const pct = SALE_PCT[saleKey(slugify(p.name!), u.name!)] ?? 0
    const price = pct ? Math.round((base * (100 - pct)) / 100 / 1000) * 1000 : base
    unitIndex.set(u.id!, { productId: p.id!, factor: u.factor ?? 1, price, name: u.name! })
    // Đơn vị thùng/lốc: so với mua lẻ theo giá đơn vị cơ sở → "Tiết kiệm".
    const retail = (u.factor ?? 1) > 1 && baseUnit ? (baseUnit.web_price ?? baseUnit.price!) * u.factor! : null
    return {
      unit_id: u.id!,
      name: u.name!,
      price,
      compare_at_price: pct ? base : (u.compare_at_price ?? (retail && retail > price ? retail : null)),
      in_stock: !sold && (stock.get(p.id!) ?? 0) >= (u.factor ?? 1),
    }
  })
  const tags = [...(p.tags ?? []), `cat:${CAT_SLUG[p.category?.id ?? 0] ?? 'khac'}`]
  const image = IMG[p.category?.id ?? 0] ?? '/img/box.svg'
  return {
    slug: slugify(p.name!),
    name: p.name!,
    brand: p.brand?.name ?? '',
    size_label: p.size_label ?? null,
    age_ranges: (p.age_ranges ?? []).filter((a) => a !== 'ALL'),
    tags,
    image,
    images: [image, image.replace('.svg', '-2.svg')],
    description: `${p.name} chính hãng, nhập khẩu, date mới. Bảo quản nơi khô ráo, thoáng mát. Liên hệ shop để được tư vấn theo độ tuổi của bé.`,
    units,
    far_expiry_label: (p.tags ?? []).includes('FAR_EXPIRY') ? 'Date xa T12/2027' : null,
  }
}

export const storeProducts = (): S['StoreProduct'][] => products.filter((p) => p.is_web_visible && p.is_active).map(toStore)
export const minPrice = (p: S['StoreProduct']) => Math.min(...(p.units ?? []).map((u) => u.price ?? 0))

/** Tương đương GET /store/catalog (lọc phía server mock). */
export function catalogQuery(sp: URLSearchParams) {
  const q = fold(sp.get('q') ?? '').trim()
  const brands = (sp.get('brand') ?? '').split(',').filter(Boolean)
  const cat = sp.get('category')
  const age = sp.get('age')
  const size = sp.get('size')
  const pmin = Number(sp.get('price_min') ?? 0)
  const pmax = Number(sp.get('price_max') ?? 0)
  const sort = sp.get('sort') ?? 'popular'
  const all = storeProducts()
  let rows = all
  if (q) rows = rows.filter((p) => q.split(/\s+/).every((t) => fold(`${p.name} ${p.brand}`).includes(t)))
  if (brands.length) rows = rows.filter((p) => brands.includes(slugify(p.brand!)))
  if (cat) rows = rows.filter((p) => p.tags?.includes(`cat:${cat}`))
  if (age) rows = rows.filter((p) => p.age_ranges?.includes(age))
  if (size) rows = rows.filter((p) => p.size_label === size)
  if (pmin) rows = rows.filter((p) => minPrice(p) >= pmin)
  if (pmax) rows = rows.filter((p) => minPrice(p) <= pmax)
  if (sort === 'price_asc') rows = [...rows].sort((a, b) => minPrice(a) - minPrice(b))
  if (sort === 'price_desc') rows = [...rows].sort((a, b) => minPrice(b) - minPrice(a))
  const counts = new Map<string, { slug: string; name: string; count: number }>()
  for (const p of all) {
    const slug = slugify(p.brand!)
    counts.set(slug, { slug, name: p.brand!, count: (counts.get(slug)?.count ?? 0) + 1 })
  }
  const sizes = [...new Set(all.map((p) => p.size_label).filter((s): s is string => !!s))]
  return { items: rows, facets: { brands: [...counts.values()], sizes }, next_cursor: null }
}
