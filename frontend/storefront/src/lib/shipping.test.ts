import { describe, expect, it } from 'vitest'
import { deliveryEta, isYenThanhAddress, ORDER_CUTOFF_HOUR } from './config'

describe('freeship Yên Thành', () => {
  it('nhận địa chỉ có/không dấu, viết hoa thường', () => {
    expect(isYenThanhAddress('12 Lê Lợi, Thị trấn Yên Thành, Nghệ An')).toBe(true)
    expect(isYenThanhAddress('xóm 3, yen thanh')).toBe(true)
    expect(isYenThanhAddress('YÊN THÀNH')).toBe(true)
  })
  it('địa chỉ nơi khác không freeship', () => {
    expect(isYenThanhAddress('Diễn Châu, Nghệ An')).toBe(false)
    expect(isYenThanhAddress('')).toBe(false)
  })
})

describe('cắt đơn theo ngày', () => {
  it('trước giờ chốt giao trong ngày, sau giờ chốt tính sang hôm sau', () => {
    expect(deliveryEta(new Date(2026, 11, 9, ORDER_CUTOFF_HOUR - 1, 30))).toMatch(/giao trong ngày/)
    expect(deliveryEta(new Date(2026, 11, 9, ORDER_CUTOFF_HOUR, 0))).toMatch(/ngày mai/)
  })
})
