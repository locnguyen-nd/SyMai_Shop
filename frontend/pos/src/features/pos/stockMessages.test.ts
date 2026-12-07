import { describe, expect, it } from 'vitest'
import { stockMessages } from './stockMessages'

const lines = [
  { product_id: 1, product_name: 'Sữa A', unit_name: 'Lon' },
  { product_id: 2, product_name: 'Bỉm B', unit_name: 'Bịch' },
]

describe('stockMessages (meta.lines theo spec 0.6.1)', () => {
  it('liệt kê MỌI dòng lỗi', () => {
    const msgs = stockMessages(
      { lines: [
        { line_index: 0, unit_id: 10, reason: 'INSUFFICIENT_STOCK', requested_qty: 5, available_qty: 2 },
        { line_index: 1, unit_id: 11, reason: 'OUT_OF_STOCK' },
        { line_index: 1, unit_id: 11, reason: 'PRICE_CHANGED' },
      ] },
      lines,
      'x',
    )
    expect(msgs).toEqual(['Sữa A (Lon): cần 5, chỉ còn 2', 'Bỉm B (Bịch): hết hàng'])
  })
  it('backend cũ: meta {product_id, requested, available}', () => {
    expect(stockMessages({ product_id: 2, requested: 9, available: 1 }, lines, 'x')).toEqual(['Bỉm B: cần 9, chỉ còn 1 (đơn vị cơ sở)'])
  })
  it('không có meta → dùng thông điệp lỗi', () => {
    expect(stockMessages(undefined, lines, 'Không đủ tồn kho')).toEqual(['Không đủ tồn kho'])
  })
})
