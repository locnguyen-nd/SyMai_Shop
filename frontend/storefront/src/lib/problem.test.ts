import { describe, expect, it } from 'vitest'
import { normalizeLookup, shortagesOf } from './problem'

describe('shortagesOf', () => {
  it('đọc meta.lines (mọi dòng thiếu), gộp theo unit_id', () => {
    const e = {
      code: 'OUT_OF_STOCK',
      problem: { meta: { lines: [
        { line_index: 0, unit_id: 5, reason: 'OUT_OF_STOCK', available_qty: 0 },
        { line_index: 2, unit_id: 9, reason: 'INSUFFICIENT_STOCK', requested_qty: 4, available_qty: 3 },
      ] } },
    }
    expect(shortagesOf(e)).toEqual([{ unit_id: 5, available: 0 }, { unit_id: 9, available: 3 }])
  })
  it('nhận INSUFFICIENT_STOCK và meta.shortages cũ', () => {
    expect(shortagesOf({ code: 'INSUFFICIENT_STOCK', problem: { meta: { shortages: [{ unit_id: 1, available: 2 }] } } })).toEqual([{ unit_id: 1, available: 2 }])
  })
  it('bỏ dòng PRICE_CHANGED và lỗi khác', () => {
    expect(shortagesOf({ code: 'OUT_OF_STOCK', problem: { meta: { lines: [{ unit_id: 1, reason: 'PRICE_CHANGED' }] } } })).toEqual([])
    expect(shortagesOf({ code: 'CONFLICT' })).toEqual([])
    expect(shortagesOf(null)).toEqual([])
  })
})

describe('normalizeLookup', () => {
  it('map dòng hàng theo BE', () => {
    const r = normalizeLookup({ code: 'SM1', status: 'PACKING', total: 100, items: [{ product_name: 'Sữa', unit_name: 'Hộp', qty: 2, unit_price: 50, line_total: 100 }] })
    expect(r.items[0]).toEqual({ product_name: 'Sữa', unit_name: 'Hộp', qty: 2, unit_price: 50, line_total: 100 })
    expect(r.status).toBe('PACKING')
  })
  it('chấp nhận dạng cũ name/price và thiếu items', () => {
    expect(normalizeLookup({ code: 'A', status: 'NEW', items: [{ name: 'X', qty: 1, price: 7 }] }).items[0].product_name).toBe('X')
    expect(normalizeLookup({ code: 'A', status: 'NEW' }).items).toEqual([])
  })
})

describe('normalizeLookup — hóa đơn điện tử', () => {
  it('giữ einvoice_requested và einvoice; thiếu thì null', () => {
    const a = normalizeLookup({ code: 'X', status: 'NEW', items: [], einvoice_requested: true, einvoice: { status: 'ISSUED', series: 'C27TYY', invoice_no: '5', lookup_url: 'https://t/x' } })
    expect(a.einvoice_requested).toBe(true)
    expect(a.einvoice?.invoice_no).toBe('5')
    expect(normalizeLookup({ code: 'X', status: 'NEW', items: [] }).einvoice).toBeNull()
  })
})
