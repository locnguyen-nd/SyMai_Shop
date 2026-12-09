import { describe, expect, it } from 'vitest'
import { buildSlides } from './slides'

const now = new Date('2026-12-09T00:00:00Z')
describe('buildSlides', () => {
  it('gom banner + chương trình + khuyến mãi, bỏ cái đã hết hạn và trùng đích', () => {
    const s = buildSlides(
      {
        banners: [
          { id: 1, title: 'A', image_url: '/a.png', link_url: '/khuyen-mai/a', ends_at: '2026-12-31T00:00:00Z' },
          { id: 2, title: 'Hết hạn', image_url: '/x.png', ends_at: '2026-12-01T00:00:00Z' },
        ],
        campaigns: [{ id: 7, kind: 'WHEEL', name: 'Quay', intro: null, banner_url: '/w.png', ends_at: '2026-12-20T00:00:00Z' }],
        promotions: [
          { id: 3, slug: 'a', name: 'A trùng', cover_url: '/a.png', ends_at: '2026-12-31T00:00:00Z' },
          { id: 4, slug: 'b', name: 'B', cover_url: null, ends_at: '2026-12-31T00:00:00Z' },
        ],
      },
      now,
    )
    expect(s.map((x) => x.key)).toEqual(['b1', 'c7', 'p4'])
    expect(s[1].href).toBe('/vong-quay')
  })
  it('tối đa 6 slide', () => {
    const promotions = Array.from({ length: 10 }, (_, i) => ({ id: i, slug: `s${i}`, name: `S${i}`, ends_at: '2027-01-01T00:00:00Z' }))
    expect(buildSlides({ banners: [], promotions, campaigns: [] }, now)).toHaveLength(6)
  })
})
