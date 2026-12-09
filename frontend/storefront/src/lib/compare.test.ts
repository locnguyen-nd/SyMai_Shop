import { describe, expect, it } from 'vitest'
import { MAX_COMPARE, snapshot } from './compare'
import type { Product } from './types'

const p = (slug: string): Product => ({
  slug, name: slug, brand: 'Meiji', size_label: '800g', age_ranges: ['0_6M'], tags: [], image: '/a.png', images: [], description: null,
  units: [{ unit_id: 1, name: 'Lon', price: 100000, compare_at_price: 120000, in_stock: true }],
  far_expiry_label: 'T12/2027', labels: [{ code: 'x', name: 'Date xa', description: null, icon_key: '', color_key: 'brand' }], flash: null, gift_promos: [],
})

describe('compare', () => {
  it('snapshot lấy đơn vị hiển thị, nhãn, giá', () => {
    const s = snapshot(p('a'))
    expect(s).toMatchObject({ slug: 'a', price: 100000, compare_at: 120000, unit_name: 'Lon', labels: ['Date xa'], in_stock: true })
  })
  it('giới hạn 3 sản phẩm', () => expect(MAX_COMPARE).toBe(3))
})
