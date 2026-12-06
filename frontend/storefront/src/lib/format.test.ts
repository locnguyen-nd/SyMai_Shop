import { describe, expect, it } from 'vitest'
import { formatVND, isValidVnPhone, normalizePhone } from './format'

describe('format', () => {
  it('formatVND', () => {
    expect(formatVND(1560000)).toBe('1.560.000đ')
    expect(formatVND(520000)).toBe('520.000đ')
    expect(formatVND(0)).toBe('0đ')
  })
  it('phone VN', () => {
    expect(isValidVnPhone('0912 345 678')).toBe(true)
    expect(isValidVnPhone('+84912345678')).toBe(true)
    expect(isValidVnPhone('0212345678')).toBe(false)
    expect(isValidVnPhone('091234567')).toBe(false)
    expect(normalizePhone('0912.345.678')).toBe('0912345678')
  })
})
