import { describe, expect, it } from 'vitest'
import { addLine, canEditPo, canReceivePo, canSendPo, poTotal, receiptDraftPath, suggestQty, toLines, toPoInput, validatePo, type PoLine } from './poLogic'

const l = (over: Partial<PoLine> = {}): PoLine => ({ product_id: 1, product_name: 'Sữa', unit_id: 10, unit_name: 'Thùng', qty: '2', cost: '', ...over })

describe('đặt hàng NCC', () => {
  it('gợi ý SL = bán 30 ngày × cover − tồn − đang đặt, không âm, làm tròn lên', () => {
    expect(suggestQty(30, 14, 5, 0)).toBe(9) // 14 − 5
    expect(suggestQty(10, 14, 0, 0)).toBe(5) // ceil(4.67)
    expect(suggestQty(10, 14, 3, 2)).toBe(0) // 5 − 5
    expect(suggestQty(10, 14, 20, 0)).toBe(0)
    expect(suggestQty(0, 14, 0, 0)).toBe(0)
  })
  it('quyền thao tác theo trạng thái', () => {
    expect(canEditPo('DRAFT') && canSendPo('DRAFT')).toBe(true)
    expect(canEditPo('SENT')).toBe(false)
    expect(canReceivePo('SENT') && canReceivePo('PARTIAL')).toBe(true)
    expect(canReceivePo('DRAFT') || canReceivePo('RECEIVED') || canReceivePo('CANCELLED')).toBe(false)
  })
  it('thêm dòng trùng đơn vị thì cộng dồn', () => {
    const a = addLine([], { product_id: 1, product_name: 'Sữa', unit_id: 10, unit_name: 'Thùng' }, 2)
    const b = addLine(a, { product_id: 1, product_name: 'Sữa', unit_id: 10, unit_name: 'Thùng' }, 3)
    expect(b).toHaveLength(1)
    expect(b[0].qty).toBe('5')
    expect(addLine(b, { product_id: 1, product_name: 'Sữa', unit_id: 11, unit_name: 'Lon' })).toHaveLength(2)
  })
  it('validate: thiếu NCC, đơn trống, SL không nguyên', () => {
    expect(validatePo({ supplierId: '', lines: [] })).toEqual({ supplier_id: 'Chọn nhà cung cấp', items: 'Thêm ít nhất 1 sản phẩm' })
    expect(validatePo({ supplierId: '1', lines: [l({ qty: '0' }), l({ unit_id: 11, qty: '1.5' }), l({ unit_id: 12 })] })).toEqual({ 'items.0.qty': 'SL nguyên ≥ 1', 'items.1.qty': 'SL nguyên ≥ 1' })
  })
  it('toPoInput bỏ trường rỗng, giá ước tính là số nguyên', () => {
    expect(toPoInput({ supplierId: '3', expected: '', note: ' ', lines: [l({ cost: '2.700.000' }), l({ unit_id: 11 })] })).toEqual({
      supplier_id: 3,
      items: [{ product_id: 1, unit_id: 10, qty: 2, est_unit_cost: 2700000 }, { product_id: 1, unit_id: 11, qty: 2 }],
    })
  })
  it('tổng tiền ước tính và chuyển dòng ↔ form', () => {
    const items = [{ qty: 4, est_unit_cost: 2_700_000 }, { qty: 2, est_unit_cost: null }]
    expect(poTotal(items)).toBe(10_800_000)
    const lines = toLines([{ product_id: 1, product_name: 'Sữa', unit_id: 10, unit_name: 'Thùng', qty: 4, est_unit_cost: 2_700_000 }])
    expect(lines[0]).toMatchObject({ qty: '4', cost: '2700000' })
  })
  it('đường dẫn phiếu nhập nháp', () => {
    expect(receiptDraftPath(901)).toBe('/receipts?draft=901')
  })
})
