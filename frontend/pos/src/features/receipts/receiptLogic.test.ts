import { describe, expect, it } from 'vitest'
import { createKeyHolder } from './idempotency'
import { lineBaseQty, lineTotal, newLine, receiptTotal, toReceiptInput, validateReceipt, type ReceiptLine } from './receiptLogic'

const base = {
  productId: 1,
  productName: 'Sữa Meiji số 0 800g',
  trackExpiry: true,
  baseUnitName: 'Lon',
  units: [{ id: 101, name: 'Lon', factor: 1 }, { id: 102, name: 'Thùng', factor: 6 }],
}
const line = (over: Partial<ReceiptLine> = {}): ReceiptLine => ({ ...newLine(base, 102), qty: '2', unitCost: '2700000', ...over })

describe('phiếu nhập', () => {
  it('2 Thùng (×6) cộng 12 Lon vào tồn; tiền là số nguyên', () => {
    const l = line()
    expect(lineBaseQty(l)).toBe(12)
    expect(lineTotal(l)).toBe(5400000)
    expect(receiptTotal([l, line({ unitId: 101, qty: '3', unitCost: '450000' })])).toBe(6750000)
  })
  it('thiếu HSD khi theo dõi HSD → lỗi lúc Hoàn tất, không lỗi lúc lưu nháp', () => {
    expect(validateReceipt([line()], true)['items.0.expiry_date']).toMatch(/bắt buộc/)
    expect(validateReceipt([line()], false)).toEqual({})
  })
  it('SP không theo dõi HSD không cần HSD', () => {
    expect(validateReceipt([line({ trackExpiry: false })], true)).toEqual({})
  })
  it('phiếu trống, SL 0, thiếu giá nhập', () => {
    expect(validateReceipt([], false).items).toBeTruthy()
    const e = validateReceipt([line({ qty: '0', unitCost: '' })], false)
    expect(e['items.0.qty']).toBeTruthy()
    expect(e['items.0.unit_cost']).toBeTruthy()
  })
  it('toReceiptInput bỏ trường rỗng', () => {
    const input = toReceiptInput([line({ expiry: '2027-06-30', batchCode: ' L1 ' })], { supplierId: 2, paid: '' })
    expect(input).toEqual({
      supplier_id: 2,
      items: [{ unit_id: 102, qty: 2, unit_cost: 2700000, batch_code: 'L1', expiry_date: '2027-06-30' }],
    })
  })
})

describe('Idempotency-Key', () => {
  it('cùng payload dùng lại key, đổi payload hoặc reset thì key mới', () => {
    let n = 0
    const h = createKeyHolder(() => `k${++n}`)
    expect(h.keyFor({ a: 1 })).toBe('k1')
    expect(h.keyFor({ a: 1 })).toBe('k1')
    expect(h.keyFor({ a: 2 })).toBe('k2')
    h.reset()
    expect(h.keyFor({ a: 2 })).toBe('k3')
  })
})
