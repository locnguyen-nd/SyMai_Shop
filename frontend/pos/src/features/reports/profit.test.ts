import { describe, expect, it } from 'vitest'
import { isNegative, marginPct, negativeCount, summarize, type ProfitRow } from './profit'

const row = (revenue: number, cogs: number): ProfitRow => ({ key: 'x', qty_sold_base: 1, revenue, cogs, gross_profit: revenue - cogs, margin_pct: marginPct(revenue - cogs, revenue) })

describe('lãi gộp theo lô', () => {
  it('biên % làm tròn 1 chữ số, doanh thu 0 → 0', () => {
    expect(marginPct(3_690_000, 18_450_000)).toBe(20)
    expect(marginPct(1, 3)).toBe(33.3)
    expect(marginPct(-32_000, 704_000)).toBe(-4.5)
    expect(marginPct(0, 0)).toBe(0)
  })
  it('lô bán dưới giá vốn có lãi gộp âm', () => {
    expect(isNegative(row(704_000, 736_000))).toBe(true)
    expect(isNegative(row(100, 100))).toBe(false)
    expect(negativeCount([row(1, 2), row(5, 1), row(3, 9)])).toBe(2)
  })
  it('tổng gộp lô âm trừ vào lãi', () => {
    const t = summarize([row(1_000_000, 800_000), row(500_000, 600_000)])
    expect(t).toEqual({ revenue: 1_500_000, cogs: 1_400_000, gross_profit: 100_000, margin_pct: 6.7 })
  })
})
