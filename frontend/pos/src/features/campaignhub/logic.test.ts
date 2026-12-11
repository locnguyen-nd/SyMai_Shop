import { describe, expect, it } from 'vitest'
import { metricText, remainingText, rowHref } from './logic'

const NOW = Date.parse('2026-12-10T00:00:00Z')
const d = (days: number) => new Date(NOW + days * 86_400_000).toISOString()

describe('chỉ số hub', () => {
  it('định dạng theo loại', () => {
    expect(metricText({ label: 'gifts', value: 4, total: 10 })).toBe('Đã tặng 4 / 10 quà')
    expect(metricText({ label: 'gifts', value: 4, total: null })).toBe('Đã tặng 4 quà')
    expect(metricText({ label: 'slots', value: 3, total: null })).toBe('Đã bán 3 / ∞ suất')
    expect(metricText({ label: 'uses', value: 25, total: 100 })).toBe('Đã dùng 25 / 100 lượt')
    expect(metricText({ label: 'items', value: 2, total: null })).toBe('2 mục')
    expect(metricText({ label: 'numbers', value: 5, total: 100 })).toBe('Đã cấp 5 / 100 số')
  })
  it('vòng quay mở trang chi tiết riêng, loại khác thì không', () => {
    expect(rowHref({ kind: 'wheel', id: 7 })).toBe('/campaigns/7')
    expect(rowHref({ kind: 'voucher', id: 7 })).toBeUndefined()
  })
  it('còn lại', () => {
    expect(remainingText(d(2), NOW)).toBe('Còn 2 ngày')
    expect(remainingText(d(-1), NOW)).toBe('')
  })
})
