import { describe, expect, it } from 'vitest'
import { campaignStatus, countBy, expiringSoon, promoStatusOf, remainingText, sortRows, timeStatus, type HubRow } from './logic'

const NOW = Date.parse('2026-12-10T00:00:00Z')
const d = (days: number) => new Date(NOW + days * 86_400_000).toISOString()
const row = (status: HubRow['status'], endDays: number): HubRow => ({ key: String(endDays) + status, kind: 'promo', id: 1, name: 'x', status, starts_at: d(-5), ends_at: d(endDays), metric: '', progress: null })

describe('trạng thái hub', () => {
  it('timeStatus', () => {
    expect(timeStatus(true, d(-1), d(1), NOW)).toBe('running')
    expect(timeStatus(true, d(1), d(2), NOW)).toBe('upcoming')
    expect(timeStatus(false, d(-1), d(1), NOW)).toBe('paused')
    expect(timeStatus(false, d(-3), d(-1), NOW)).toBe('ended')
  })
  it('campaignStatus', () => {
    expect(campaignStatus('DRAFT', d(-1), d(1), NOW)).toBe('draft')
    expect(campaignStatus('ACTIVE', d(1), d(2), NOW)).toBe('upcoming')
    expect(campaignStatus('ACTIVE', d(-3), d(-1), NOW)).toBe('ended')
  })
  it('promoStatusOf', () => {
    expect(promoStatusOf('DISABLED', d(-1), d(1), NOW)).toBe('paused')
    expect(promoStatusOf('ACTIVE', d(-1), d(1), NOW)).toBe('running')
  })
  it('đếm, sắp xếp, sắp hết hạn, còn lại', () => {
    const rows = [row('ended', -1), row('running', 5), row('running', 1), row('upcoming', 9)]
    expect(countBy(rows)).toMatchObject({ all: 4, running: 2, ended: 1, upcoming: 1 })
    expect(sortRows(rows).map((r) => r.status)).toEqual(['running', 'running', 'upcoming', 'ended'])
    expect(sortRows(rows)[0].ends_at).toBe(d(1))
    expect(expiringSoon(row('running', 1), NOW)).toBe(true)
    expect(expiringSoon(row('running', 5), NOW)).toBe(false)
    expect(remainingText(d(2), NOW)).toBe('Còn 2 ngày')
    expect(remainingText(d(-1), NOW)).toBe('')
  })
})
