import { useEffect, useMemo, useRef, useState } from 'react'
import type { Facets, Product } from '../lib/types'
import { AGE_LABELS, CATEGORIES, DIAPER_SIZES, formatVND } from '../lib/format'
import { EMPTY, PAGE_SIZE, PRICE_RANGES, filterIndex, fromSearch, isDefault, toSearch, type Filters, type IndexEntry } from '../lib/catalog'
import { ProductCard } from './ProductCard'
import { CategoryBanners } from './CategoryBanners'
import { bannersFor, type CategoryBanner } from '../lib/categoryBanners'

const BRAND_LIMIT = 7
const jsonCache = new Map<string, Promise<unknown>>()
function getJson<T>(url: string): Promise<T> {
  if (!jsonCache.has(url)) {
    const p = fetch(url).then((r) => {
      if (!r.ok) throw new Error(url)
      return r.json()
    })
    p.catch(() => jsonCache.delete(url))
    jsonCache.set(url, p)
  }
  return jsonCache.get(url) as Promise<T>
}

/**
 * Island danh mục (P0-4): HTML chỉ chứa PAGE_SIZE SP đầu; khi khách tìm/lọc/"Xem thêm" mới tải chỉ mục gọn
 * (/catalog/index.json) và các shard dữ liệu (/catalog/N.json), tránh nhúng toàn bộ SP vào HTML.
 */
export default function CatalogView({ items, facets, total, banners = [] }: { items: Product[]; facets: Facets; total: number; banners?: CategoryBanner[] }) {
  const [f, setF] = useState<Filters>(EMPTY)
  const [qInput, setQInput] = useState('')
  const [panel, setPanel] = useState(false)
  const [index, setIndex] = useState<IndexEntry[] | null>(null)
  const [shown, setShown] = useState(PAGE_SIZE)
  const [loading, setLoading] = useState(false)
  const [failed, setFailed] = useState(false)
  const [, bump] = useState(0)
  const [allBrands, setAllBrands] = useState(false)
  const products = useRef(new Map<string, Product>(items.map((p) => [p.slug, p])))
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)

  const needIndex = !isDefault(f) || (items.length < total && shown > items.length)

  useEffect(() => {
    const init = fromSearch(location.search)
    setF(init)
    setQInput(init.q)
  }, [])
  useEffect(() => {
    if (!needIndex || index) return
    setLoading(true)
    setFailed(false)
    getJson<IndexEntry[]>('/catalog/index.json')
      .then(setIndex)
      .catch(() => setFailed(true))
      .finally(() => setLoading(false))
  }, [needIndex, index])

  const update = (patch: Partial<Filters>) => {
    const next = { ...f, ...patch }
    setF(next)
    setShown(PAGE_SIZE)
    history.replaceState(null, '', location.pathname + toSearch(next))
  }
  // Gõ tìm kiếm: debounce 200ms để không lọc lại mỗi phím (INP)
  const onSearch = (v: string) => {
    setQInput(v)
    clearTimeout(timer.current)
    timer.current = setTimeout(() => update({ q: v }), 200)
  }
  useEffect(() => () => clearTimeout(timer.current), [])

  // Danh sách khớp: chưa có chỉ mục + đang mặc định → chính SP SSG; ngược lại lọc trên chỉ mục.
  const matches = useMemo<IndexEntry[] | null>(() => (index ? filterIndex(index, f) : null), [index, f])
  const slugs = useMemo(
    () => (matches ? matches.slice(0, shown).map((e) => e.s) : items.slice(0, shown).map((p) => p.slug)),
    [matches, items, shown],
  )

  // Tải shard còn thiếu cho các slug đang hiển thị
  useEffect(() => {
    if (!matches || !index) return
    const need = new Set<number>()
    for (const e of matches.slice(0, shown)) if (!products.current.has(e.s)) need.add(e.h)
    if (!need.size) return
    let live = true
    setLoading(true)
    Promise.all([...need].map((h) => getJson<Product[]>(`/catalog/${h}.json`)))
      .then((shards) => {
        for (const r of shards) for (const p of r) products.current.set(p.slug, p)
        if (live) bump((n) => n + 1)
      })
      .catch(() => live && setFailed(true))
      .finally(() => live && setLoading(false))
    return () => {
      live = false
    }
  }, [matches, index, shown])

  const rows = slugs.map((s) => products.current.get(s)).filter((p): p is Product => !!p)
  const count = matches ? matches.length : total
  // Tối đa 7 hãng; hãng đang được chọn luôn hiện để khách thấy mình đang lọc theo gì.
  const visibleBrands = [...facets.brands.slice(0, BRAND_LIMIT), ...facets.brands.slice(BRAND_LIMIT).filter((b) => f.brands.includes(b.slug))]
  const sizes = facets.sizes.filter((s) => DIAPER_SIZES.includes(s))
  const activeCount = f.brands.length + (f.size ? 1 : 0) + (f.price ? 1 : 0)
  const waiting = needIndex && !index && !failed
  const minPrice = rows.length ? Math.min(...rows.map((p) => (p.units.find((u) => u.in_stock) ?? p.units[0])?.price ?? 0)) : 0

  const filterPanel = (
    <div className="flex flex-col gap-4">
      <fieldset className="m-0 border-0 p-0">
        <legend className="mb-1 text-sm font-semibold">Hãng</legend>
        {(allBrands ? facets.brands : visibleBrands).map((b) => (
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
        {facets.brands.length > BRAND_LIMIT && (
          <button type="button" className="mt-1 inline-flex min-h-11 items-center font-semibold text-brand-700" aria-expanded={allBrands} onClick={() => setAllBrands((v) => !v)}>
            {allBrands ? 'Thu gọn' : `Xem thêm ${facets.brands.length - visibleBrands.length} hãng`}
          </button>
        )}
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
      <CategoryBanners banners={bannersFor(banners, f.cat)} />
      <label htmlFor="q" className="sr-only">
        Tìm sản phẩm
      </label>
      <input
        id="q"
        type="search"
        className="input"
        placeholder="Tìm sữa, bỉm…"
        value={qInput}
        onChange={(e) => onSearch(e.target.value)}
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
          {count} sản phẩm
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
      <div className="lg:grid lg:grid-cols-[240px_1fr] lg:items-start lg:gap-6">
        <aside
          id="filter-panel"
          aria-label="Bộ lọc"
          className={`${panel ? 'block' : 'hidden'} mb-3 rounded-xl border border-line-soft bg-white p-3 lg:sticky lg:top-20 lg:mb-0 lg:block`}
        >
          {filterPanel}
        </aside>
        <div>
          {waiting ? (
            <p className="rounded-xl bg-white p-6 text-center text-muted" role="status">
              Đang tìm…
            </p>
          ) : failed && rows.length === 0 ? (
            <p className="rounded-xl bg-white p-6 text-center text-muted" role="alert">
              Không tải được danh sách. Kiểm tra mạng rồi thử lại, hoặc hỏi shop qua Zalo.
            </p>
          ) : rows.length === 0 && !loading ? (
            <p className="rounded-xl bg-white p-6 text-center text-muted">Không tìm thấy sản phẩm phù hợp. Thử bỏ bớt bộ lọc hoặc hỏi shop qua Zalo.</p>
          ) : (
            <>
              <ul className="m-0 grid list-none grid-cols-2 gap-3 p-0 lg:grid-cols-4" aria-label={`Danh sách sản phẩm, từ ${formatVND(minPrice)}`}>
                {rows.map((p, i) => (
                  <ProductCard key={p.slug} product={p} eager={i < 2} />
                ))}
              </ul>
              {count > shown && (
                <div className="mt-4 flex justify-center">
                  <button type="button" className="btn border border-line bg-white text-ink-2" disabled={loading} onClick={() => setShown((n) => n + PAGE_SIZE)} data-testid="load-more">
                    {loading ? 'Đang tải…' : `Xem thêm (còn ${count - shown} sản phẩm)`}
                  </button>
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  )
}
