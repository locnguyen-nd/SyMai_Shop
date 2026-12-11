import { describe, expect, it } from 'vitest'
import { DEFAULT_BRAND, brandCss, brandPalette, contrastOnWhite, isBrandHex, normalizeBrand } from './brand'

describe('brand', () => {
  it('mã lạ → mặc định', () => {
    expect(normalizeBrand('đỏ')).toBe(DEFAULT_BRAND)
    expect(normalizeBrand(undefined)).toBe(DEFAULT_BRAND)
    expect(normalizeBrand('#ABCDEF')).toBe('#abcdef')
    expect(isBrandHex('#fff')).toBe(false)
  })
  it('màu chính đạt tương phản chữ trắng, kể cả màu rất sáng', () => {
    for (const c of ['#d92b2d', '#ffeb3b', '#00ff00', '#ffffff']) {
      const p = brandPalette(c)
      const n = [1, 3, 5].map((i) => parseInt(p['700'].slice(i, i + 2), 16)) as [number, number, number]
      expect(contrastOnWhite(n)).toBeGreaterThanOrEqual(4.5)
    }
  })
  it('sinh đủ biến CSS', () => {
    const css = brandCss('#1d4ed8')
    expect(css.startsWith('html:root{')).toBe(true)
    for (const k of ['50', '100', '300', '400', '600', '700', '800']) expect(css).toContain(`--color-brand-${k}:#`)
  })
})
