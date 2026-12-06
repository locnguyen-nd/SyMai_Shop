import { describe, expect, it } from 'vitest'
import { daysUntil, isNearExpiry } from './expiry'

const now = new Date('2026-12-06T03:00:00Z') // 10:00 giờ VN

describe('expiry', () => {
  it('đếm ngày theo giờ Việt Nam', () => {
    expect(daysUntil('2026-12-20', now)).toBe(14)
    expect(daysUntil('2026-12-06', now)).toBe(0)
    // 23:30 UTC ngày 5 đã là ngày 6 ở VN
    expect(daysUntil('2026-12-06', new Date('2026-12-05T23:30:00Z'))).toBe(0)
  })
  it('cận date < 90 ngày (đúng 90 chưa cảnh báo)', () => {
    expect(isNearExpiry('2027-03-05', now)).toBe(true) // 89 ngày
    expect(isNearExpiry('2027-03-06', now)).toBe(false) // 90 ngày
    expect(isNearExpiry(null, now)).toBe(false)
  })
})
