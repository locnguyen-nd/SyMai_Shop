import { describe, expect, it } from 'vitest'
import {
  buildPayments, calcTotals, canUseDebt, cashChange, debtNeedsApproval, discountNeedsApproval, exceedsDiscountLimit,
  parseMoney, pctToAmount, suggestCash,
} from './money'

describe('calcTotals', () => {
  it('ví dụ wireframe: 2×520k + 2×520k, giảm 20k → 2.060.000', () => {
    const t = calcTotals(
      [{ price: 520000, qty: 2, discount: 0 }, { price: 520000, qty: 2, discount: 0 }],
      20000,
    )
    expect(t).toEqual({ subtotal: 2080000, lineDiscount: 0, orderDiscount: 20000, discount: 20000, total: 2060000 })
  })
  it('giảm dòng + giảm đơn cộng đúng, không vượt thành tiền', () => {
    const t = calcTotals([{ price: 100000, qty: 1, discount: 30000 }, { price: 50000, qty: 2, discount: 999999 }], 10000)
    expect(t.lineDiscount).toBe(30000 + 100000)
    expect(t.orderDiscount).toBe(10000)
    expect(t.total).toBe(70000 - 10000)
  })
  it('giảm đơn bị chặn bằng phần còn lại, không âm', () => {
    expect(calcTotals([{ price: 10000, qty: 1, discount: 0 }], 50000).total).toBe(0)
    expect(calcTotals([], 5000).total).toBe(0)
  })
  it('luôn là số nguyên, không sai số float', () => {
    const t = calcTotals([{ price: 3000000, qty: 3, discount: 0 }, { price: 28000, qty: 7, discount: 0 }], 0)
    expect(Number.isInteger(t.total)).toBe(true)
    expect(t.total).toBe(9196000)
  })
})

describe('pctToAmount (BR-05: làm tròn xuống 100đ)', () => {
  it('10% của 2.080.000 = 208.000', () => expect(pctToAmount(2080000, 10)).toBe(208000))
  it('làm tròn xuống 100đ', () => expect(pctToAmount(123456, 5)).toBe(6100)) // 6172,8 → 6100
  it('hỗ trợ 1 chữ số thập phân', () => expect(pctToAmount(1000000, 2.5)).toBe(25000))
  it('0 hoặc âm → 0', () => {
    expect(pctToAmount(100000, 0)).toBe(0)
    expect(pctToAmount(100000, -3)).toBe(0)
  })
})

describe('hạn mức giảm giá theo role', () => {
  it('thu ngân 5%: 5% đúng ngưỡng không cần PIN, vượt 1đ cần PIN', () => {
    expect(exceedsDiscountLimit(50000, 1000000, 5)).toBe(false)
    expect(exceedsDiscountLimit(50001, 1000000, 5)).toBe(true)
  })
  it('xét từng dòng và giảm đơn', () => {
    const lines = [{ price: 100000, qty: 1, discount: 6000 }]
    expect(discountNeedsApproval(lines, 0, 5)).toBe(true)
    expect(discountNeedsApproval([{ price: 100000, qty: 1, discount: 5000 }], 0, 5)).toBe(false)
    expect(discountNeedsApproval([{ price: 100000, qty: 1, discount: 0 }], 6000, 5)).toBe(true)
  })
  it('chủ shop 100% không bao giờ cần PIN', () => {
    expect(discountNeedsApproval([{ price: 100000, qty: 1, discount: 100000 }], 0, 100)).toBe(false)
  })
  it('không giảm → không cần', () => expect(discountNeedsApproval([{ price: 1, qty: 1, discount: 0 }], 0, 0)).toBe(false))
  it('role hạn mức 0% mà có giảm → cần', () => expect(exceedsDiscountLimit(1, 1000, 0)).toBe(true))
})

describe('ghi nợ', () => {
  it('chỉ khách có SĐT', () => {
    expect(canUseDebt(null)).toBe(false)
    expect(canUseDebt({ phone: '' })).toBe(false)
    expect(canUseDebt({ phone: '0912345678' })).toBe(true)
  })
  it('nợ cũ + nợ mới vượt hạn mức → cần duyệt', () => {
    const c = { debt_balance: 1200000, debt_limit: 1500000 }
    expect(debtNeedsApproval(c, 300000)).toBe(false)
    expect(debtNeedsApproval(c, 300001)).toBe(true)
    expect(debtNeedsApproval({ debt_balance: 0, debt_limit: 0 }, 1)).toBe(true)
    expect(debtNeedsApproval(c, 0)).toBe(false)
  })
})

describe('tiền mặt', () => {
  it('tiền thừa = đưa − phải thu, không âm', () => {
    expect(cashChange(2060000, 2100000)).toBe(40000)
    expect(cashChange(2060000, 2000000)).toBe(0)
  })
  it('gợi ý mệnh giá giống wireframe', () => {
    expect(suggestCash(2060000)).toEqual([2060000, 2100000, 2200000, 2500000])
    expect(suggestCash(100000)).toEqual([100000, 200000, 500000])
    expect(suggestCash(0)).toEqual([])
  })
  it('parseMoney bỏ dấu chấm/phẩy/chữ', () => {
    expect(parseMoney('2.100.000')).toBe(2100000)
    expect(parseMoney('')).toBe(0)
    expect(parseMoney('abc')).toBe(0)
  })
})

describe('buildPayments (tổng payments = total)', () => {
  it('tiền mặt có tiền thừa → cash_received', () => {
    const r = buildPayments({ cash: 2060000, transfer: 0, debt: 0, cashReceived: 2100000 }, 2060000)
    expect(r).toEqual({ ok: true, payments: [{ method: 'CASH', amount: 2060000, cash_received: 2100000 }] })
  })
  it('kết hợp TM + CK + nợ', () => {
    const r = buildPayments({ cash: 500000, transfer: 530000, debt: 30000, cashReceived: 500000 }, 1060000)
    expect(r.ok).toBe(true)
    if (r.ok) expect(r.payments.map((p) => p.method)).toEqual(['CASH', 'BANK_TRANSFER', 'DEBT'])
  })
  it('thiếu / dư → báo lỗi kèm chênh lệch', () => {
    const lack = buildPayments({ cash: 100, transfer: 0, debt: 0 }, 1000)
    expect(lack).toMatchObject({ ok: false, diff: 900 })
    const over = buildPayments({ cash: 1000, transfer: 100, debt: 0 }, 1000)
    expect(over).toMatchObject({ ok: false, diff: -100 })
  })
  it('khách đưa thiếu so với phần tiền mặt → lỗi', () => {
    expect(buildPayments({ cash: 1000, transfer: 0, debt: 0, cashReceived: 900 }, 1000).ok).toBe(false)
  })
  it('không âm; bỏ dòng 0đ; đơn 0đ không tạo payment', () => {
    expect(buildPayments({ cash: -1, transfer: 1001, debt: 0 }, 1000).ok).toBe(false)
    expect(buildPayments({ cash: 0, transfer: 0, debt: 0 }, 0).ok).toBe(false)
    const r = buildPayments({ cash: 0, transfer: 1000, debt: 0 }, 1000)
    expect(r).toEqual({ ok: true, payments: [{ method: 'BANK_TRANSFER', amount: 1000 }] })
  })
})
