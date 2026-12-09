import { describe, expect, it } from 'vitest'
import { EMPTY, buildIndex, filterIndex, fromSearch, isDefault, toSearch } from './catalog'
import { mergeFresh } from './fresh'
import type { Product } from './types'

const mk = (i: number, over: Partial<Product> = {}): Product => ({
  slug: `sp-${i}`,
  name: i % 2 ? 'Sữa Meiji số 0 800g' : 'Bỉm Bobby size M',
  brand: i % 2 ? 'Meiji' : 'Bobby',
  size_label: i % 2 ? null : 'M',
  age_ranges: i % 2 ? ['0_6M'] : [],
  tags: [i % 2 ? 'cat:sua-bot' : 'cat:bim-ta'],
  image: '/img/box.svg',
  images: ['/img/box.svg'],
  description: null,
  units: [{ unit_id: i, name: 'Lon', price: 100000 + i * 1000, compare_at_price: null, in_stock: true }],
  far_expiry_label: null,
  labels: [],
  flash: null,
  gift_promos: [],
  ...over,
})
const items = Array.from({ length: 100 }, (_, i) => mk(i))
const idx = buildIndex(items)

describe('catalog index', () => {
  it('chia shard 48 SP và giữ thứ tự phổ biến', () => {
    expect(idx[0].h).toBe(0)
    expect(idx[47].h).toBe(0)
    expect(idx[48].h).toBe(1)
    expect(idx[99].h).toBe(2)
  })
  it('tìm không dấu nhiều token', () => {
    const r = filterIndex(idx, { ...EMPTY, q: 'sua meiji 0' })
    expect(r.length).toBe(50)
    expect(r.every((e) => e.b === 'meiji')).toBe(true)
  })
  it('lọc hãng/size/giá và sắp xếp giá', () => {
    expect(filterIndex(idx, { ...EMPTY, size: 'M' }).length).toBe(50)
    expect(filterIndex(idx, { ...EMPTY, price: 'lt200' }).length).toBe(100)
    const desc = filterIndex(idx, { ...EMPTY, sort: 'price_desc' })
    expect(desc[0].s).toBe('sp-99')
  })
  it('URL round-trip và isDefault', () => {
    const f = fromSearch('?q=bim&brand=bobby,meiji&sort=price_asc')
    expect(f.brands).toEqual(['bobby', 'meiji'])
    expect(toSearch(f)).toBe('?q=bim&brand=bobby%2Cmeiji&sort=price_asc')
    expect(isDefault(EMPTY)).toBe(true)
    expect(isDefault(f)).toBe(false)
  })
})

describe('mergeFresh', () => {
  it('ghi đè giá/tồn/flash theo unit_id, giữ phần còn lại', () => {
    const p = mk(1, { flash: { ends_at: '2030-01-01T00:00:00Z', sold_qty: 1, qty_limit: 9, server_now: '2029-01-01T00:00:00Z' } })
    const m = mergeFresh(p, { slug: p.slug, units: [{ unit_id: 1, price: 90000, in_stock: false }], flash: null })
    expect(m.units[0].price).toBe(90000)
    expect(m.units[0].in_stock).toBe(false)
    expect(m.flash).toBeNull()
    expect(m.name).toBe(p.name)
  })
  it('không có dữ liệu tươi → giữ nguyên', () => {
    const p = mk(2)
    expect(mergeFresh(p, null)).toBe(p)
  })
})
