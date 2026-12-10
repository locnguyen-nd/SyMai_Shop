import { describe, expect, it } from 'vitest'
import { voucherSaving, voucherShortfall } from './vouchers'

describe('voucher', () => {
  it('phần trăm có trần', () => {
    expect(voucherSaving({ kind: 'PERCENT', value: 10, max_discount: 50000, min_order: 200000 }, 1_000_000)).toBe(50000)
    expect(voucherSaving({ kind: 'PERCENT', value: 5 }, 100000)).toBe(5000)
  })
  it('số tiền cố định, không vượt giá trị giỏ', () => {
    expect(voucherSaving({ kind: 'AMOUNT', value: 30000 }, 20000)).toBe(20000)
  })
  it('chưa đủ đơn tối thiểu', () => {
    expect(voucherSaving({ kind: 'AMOUNT', value: 30000, min_order: 300000 }, 100000)).toBe(0)
    expect(voucherShortfall({ min_order: 300000 }, 100000)).toBe(200000)
  })
})
