import { useEffect, useMemo, useState } from 'react'
import type { Facets, Product } from '../lib/types'
import { AGE_LABELS, CATEGORIES, DIAPER_SIZES, formatVND } from '../lib/format'
import { addToCart } from '../lib/cart'
import { ProductCard } from './ProductCard'

const PRICE_RANGES = [
  { key: 'lt200', label: 'Dưới 200.000đ', min: 0, max: 200000 },
  { key: '200-500', label: '200.000đ – 500.000đ', min: 200000, max: 500000 },
  { key: '500-1000', label: '500.000đ – 1.000.000đ', min: 500000, max: 1000000 },
  { key: 'gt1000', label: 'Trên 1.000.000đ', min: 1000000, max: Infinity },
] as const

const fold = (s: string) =>
  s.normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/đ/g, 'd').replace(/Đ/g, 'D').toLowerCase()
const slugOf = (s: string) => fold(s).replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
const priceOf = (p: Product) => (p.units.find((u) => u.in_stock) ?? p.units[0])?.price ?? 0

interface Filters {
  q: string
  cat: string
  age: string
  brands: string[]
  size: string
  price: string
  sort: string
}
const EMPTY: Filters = { q: '', cat: '', age: '', brands: [], size: '', price: '', sort: 'popular' }

function fromUrl(): Filters {
  const sp = new URLSearchParams(location.search)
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
function toUrl(f: Filters) {
  const sp = new URLSearchParams()
  if (f.q) sp.set('q', f.q)
  if (f.cat) sp.set('category', f.cat)
  if (f.age) sp.set('age', f.age)
  if (f.brands.length) sp.set('brand', f.brands.join(','))
  if (f.size) sp.set('size', f.size)
  if (f.price) sp.set('price', f.price)
  if (f.sort !== 'popular') sp.set('sort', f.sort)
  const s = sp.toString()
  return location.pathname + (s ? `?${s}` : '')
}

export function applyFilters(items: Product[], f: Filters): Product[] {
  const q = fold(f.q).trim()
  const range = PRICE_RANGES.find((r) => r.key === f.price)
  let rows = items.filter((p) => {
    if (q && !q.split(/\s+/).every((t) => fold(`${p.name} ${p.brand}`).includes(t))) return false
    if (f.cat && !p.tags.includes(`cat:${f.cat}`)) return false
    if (f.age && !p.age_ranges.includes(f.age)) return false
    if (f.brands.length && !f.brands.includes(slugOf(p.brand))) return false
    if (f.size && p.size_label !== f.size) return false
    if (range && !(priceOf(p) >= range.min && priceOf(p) < range.max)) return false
    return true
  })
  if (f.sort === 'price_asc') rows = [...rows].sort((a, b) => priceOf(a) - priceOf(b))
  if (f.sort === 'price_desc') rows = [...rows].sort((a, b) => priceOf(b) - priceOf(a))
  return rows
}

export default function CatalogView({ items, facets }: { items: Product[]; facets: Facets }) {
  const [f, setF] = useState<Filters>(EMPTY)
  const [panel, setPanel] = useState(false)
  const [added, setAdded] = useState('')

  useEffect(() => setF(fromUrl()), [])
  const update = (patch: Partial<Filters>) => {
    const next = { ...f, ...patch }
    setF(next)
    history.replaceState(null, '', toUrl(next))
  }

  const rows = useMemo(() => applyFilters(items, f), [items, f])
  const sizes = facets.sizes.filter((s) => DIAPER_SIZES.includes(s))
  const activeCount = f.brands.length + (f.size ? 1 : 0) + (f.price ? 1 : 0)

  const onAdd = (p: Product) => {
    const u = p.units.find((x) => x.in_stock)
    if (!u) return
    addToCart({ unit_id: u.unit_id, slug: p.slug, name: p.name, unit_name: u.name, price: u.price, image: p.image })
    setAdded(`Đã thêm ${p.name} vào giỏ`)
  }

  const filterPanel = (
    <div className="flex flex-col gap-4">
      <fieldset className="m-0 border-0 p-0">
        <legend className="mb-1 text-sm font-semibold">Hãng</legend>
        {facets.brands.map((b) => (
          <label key={b.slug} className="flex min-h-11 items-center gap-3">
            <input
              type="checkbox"
              className="h-5 w-5 accent-brand-700"
              checked={f.brands.includes(b.slug)}
              onChange={(e) => update({ brands: e.target.checked ? [...f.brands, b.slug] : f.brands.filter((x) => x !== b.slug) })}
            />
            <span>
              {b.name} <span className="text-muted">({b.count})</span>
            </span>
          </label>
        ))}
      </fieldset>
      {sizes.length > 0 && (
        <fieldset className="m-0 border-0 p-0">
          <legend className="mb-1 text-sm font-semibold">Size bỉm</legend>
          <div className="flex flex-wrap gap-2">
            {sizes.map((s) => (
              <button key={s} type="button" className="chip" aria-pressed={f.size === s} onClick={() => update({ size: f.size === s ? '' : s })}>
                {s}
              </button>
            ))}
          </div>
        </fieldset>
      )}
      <fieldset className="m-0 border-0 p-0">
        <legend className="mb-1 text-sm font-semibold">Khoảng giá</legend>
        {PRICE_RANGES.map((r) => (
          <label key={r.key} className="flex min-h-11 items-center gap-3">
            <input
              type="radio"
              name="price"
              className="h-5 w-5 accent-brand-700"
              checked={f.price === r.key}
              onChange={() => update({ price: r.key })}
            />
            {r.label}
          </label>
        ))}
      </fieldset>
      <button
        type="button"
        className="btn border border-line bg-white text-ink-2"
        onClick={() => update({ brands: [], size: '', price: '' })}
      >
        Xóa bộ lọc
      </button>
    </div>
  )

  return (
    <div className="flex flex-col gap-3">
      <label htmlFor="q" className="sr-only">
        Tìm sản phẩm
      </label>
      <input
        id="q"
        type="search"
        className="input"
        placeholder="Tìm sữa, bỉm… (gõ không dấu)"
        value={f.q}
        onChange={(e) => update({ q: e.target.value })}
      />
      <div className="-mx-4 flex gap-2 overflow-x-auto px-4 pb-1" role="group" aria-label="Danh mục">
        <button type="button" className="chip" aria-pressed={f.cat === ''} onClick={() => update({ cat: '' })}>
          Tất cả
        </button>
        {CATEGORIES.map((c) => (
          <button key={c.slug} type="button" className="chip" aria-pressed={f.cat === c.slug} onClick={() => update({ cat: f.cat === c.slug ? '' : c.slug })}>
            {c.name}
          </button>
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label="Độ tuổi của bé">
        <span className="text-sm text-muted">Bé:</span>
        {Object.entries(AGE_LABELS).map(([k, label]) => (
          <button key={k} type="button" className="chip !px-3" aria-pressed={f.age === k} onClick={() => update({ age: f.age === k ? '' : k })}>
            {label}
          </button>
        ))}
      </div>
      <div className="flex items-center justify-between gap-2 text-sm text-muted">
        <span data-testid="result-count" role="status">
          {rows.length} sản phẩm
        </span>
        <div className="flex items-center gap-2">
          <label htmlFor="sort" className="sr-only">
            Sắp xếp
          </label>
          <select id="sort" className="input !w-auto" value={f.sort} onChange={(e) => update({ sort: e.target.value })}>
            <option value="popular">Phổ biến</option>
            <option value="price_asc">Giá tăng dần</option>
            <option value="price_desc">Giá giảm dần</option>
          </select>
          <button
            type="button"
            className="btn !min-h-12 border border-line bg-white text-ink-2 lg:hidden"
            aria-expanded={panel}
            aria-controls="filter-panel"
            onClick={() => setPanel((v) => !v)}
          >
            Bộ lọc{activeCount ? ` (${activeCount})` : ''}
          </button>
        </div>
      </div>
      {added && (
        <p role="status" className="m-0 rounded-xl bg-mint-50 px-3 py-2 text-mint-800">
          {added}.{' '}
          <a href="/gio-hang" className="inline-flex min-h-11 items-center font-semibold">
            Xem giỏ hàng
          </a>
        </p>
      )}
      <div className="lg:grid lg:grid-cols-[240px_1fr] lg:items-start lg:gap-6">
        <aside
          id="filter-panel"
          aria-label="Bộ lọc"
          className={`${panel ? 'block' : 'hidden'} mb-3 rounded-xl border border-line-soft bg-white p-3 lg:sticky lg:top-20 lg:mb-0 lg:block`}
        >
          {filterPanel}
        </aside>
        <div>
          {rows.length === 0 ? (
            <p className="rounded-xl bg-white p-6 text-center text-muted">Không tìm thấy sản phẩm phù hợp. Thử bỏ bớt bộ lọc hoặc hỏi shop qua Zalo.</p>
          ) : (
            <ul className="m-0 grid list-none grid-cols-2 gap-3 p-0 lg:grid-cols-4" aria-label={`Danh sách sản phẩm, từ ${formatVND(Math.min(...rows.map(priceOf)))}`}>
              {rows.map((p, i) => (
                <ProductCard key={p.slug} product={p} eager={i < 2} onAdd={onAdd} />
              ))}
            </ul>
          )}
        </div>
      </div>
    </div>
  )
}
