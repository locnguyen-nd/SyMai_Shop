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

import { bestVoucherCode, rankVouchers } from './vouchers'

describe('rankVouchers / bestVoucherCode', () => {
  const vs = [
    { code: 'MIN500', kind: 'AMOUNT', value: 50000, min_order: 500000 },
    { code: 'P10', kind: 'PERCENT', value: 10, max_discount: 30000, min_order: 100000 },
    { code: 'A20', kind: 'AMOUNT', value: 20000, min_order: 0 },
  ]
  it('mã giảm nhiều nhất lên đầu, mã chưa đủ điều kiện xếp cuối', () => {
    const r = rankVouchers(vs, 300000)
    expect(r.map((x) => x.code)).toEqual(['P10', 'A20', 'MIN500'])
    expect(r[2].lack).toBe(200000)
    expect(bestVoucherCode(r)).toBe('P10')
  })
  it('đủ điều kiện mã lớn thì chọn mã lớn', () => {
    expect(bestVoucherCode(rankVouchers(vs, 600000))).toBe('MIN500')
  })
  it('không có mã dùng được -> rỗng', () => {
    expect(bestVoucherCode(rankVouchers([vs[0]], 100))).toBe('')
  })
})
