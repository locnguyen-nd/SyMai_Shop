import { describe, expect, it } from 'vitest'
import { MAX_CARD_LABELS, clockOffset, flashLive, flashRemainingMs, formatClock, salePct, savingsLabel, splitLabels } from './card'
import type { Flash, Label } from './types'

const lb = (code: string): Label => ({ code, name: code, description: null, icon_key: code, color_key: 'brand' })

describe('card', () => {
  it('salePct làm tròn, 640000 -> 585000 = 9%', () => {
    expect(salePct(640000, 585000)).toBe(9)
    expect(salePct(259000, 215000)).toBe(17)
    expect(salePct(null, 100)).toBe(0)
    expect(salePct(100, 100)).toBe(0)
    expect(salePct(100, 120)).toBe(0)
  })
  it('savingsLabel làm tròn nghìn, ẩn khi < 1.000đ', () => {
    expect(savingsLabel(640000, 585000)).toBe('55K')
    expect(savingsLabel(1000, 400)).toBeNull()
    expect(savingsLabel(2000, 1000)).toBe('1K')
    expect(savingsLabel(null, 500)).toBeNull()
  })
  it('splitLabels: tối đa 3 icon + phần dư', () => {
    const r = splitLabels(['date', 'gift', 'case', 'flash'].map(lb))
    expect(MAX_CARD_LABELS).toBe(3)
    expect(r.shown.map((x) => x.code)).toEqual(['date', 'gift', 'case'])
    expect(r.rest).toHaveLength(1)
    expect(splitLabels([lb('a')]).rest).toHaveLength(0)
    expect(splitLabels([]).shown).toHaveLength(0)
  })
  it('flash đếm theo server_now, hết giờ/hết suất -> không còn live', () => {
    const f: Flash = { ends_at: '2026-12-07T12:00:00Z', sold_qty: 10, qty_limit: 20, server_now: '2026-12-07T10:00:00Z' }
    const clientNow = Date.parse('2026-12-07T10:30:00Z') // máy khách lệch +30 phút
    const off = clockOffset(f, clientNow)
    expect(off).toBe(-30 * 60_000)
    const rem = flashRemainingMs(f, off, clientNow)
    expect(rem).toBe(2 * 3600_000)
    expect(formatClock(rem)).toBe('02:00:00')
    expect(flashLive(f, rem)).toBe(true)
    expect(flashLive(f, 0)).toBe(false)
    expect(flashLive(f, rem, 20)).toBe(false)
    expect(flashLive(null, rem)).toBe(false)
  })
})
