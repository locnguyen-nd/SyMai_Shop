import { describe, expect, it } from 'vitest'
import { clampQty, daysSince, isOverWindow, refundFor, refundTotal, returnableQty, selectedItems } from './logic'

const NOW = new Date('2026-12-06T00:00:00Z').getTime()
const ago = (d: number) => new Date(NOW - d * 86_400_000).toISOString()

describe('hạn đổi trả', () => {
  it('đúng 30 ngày vẫn trong hạn, 31 ngày quá hạn', () => {
    expect(daysSince(ago(30), NOW)).toBe(30)
    expect(isOverWindow(ago(30), NOW)).toBe(false)
    expect(isOverWindow(ago(31), NOW)).toBe(true)
  })
  it('cấu hình số ngày', () => {
    expect(isOverWindow(ago(8), NOW, 7)).toBe(true)
  })
})

describe('số lượng & tiền hoàn', () => {
  const l = { id: 1, qty: 3, line_total: 1_000_000, returned_qty: 1 }
  it('còn trả được = mua - đã trả', () => {
    expect(returnableQty(l)).toBe(2)
    expect(clampQty(l, 5)).toBe(2)
    expect(clampQty(l, -1)).toBe(0)
  })
  it('tiền hoàn theo tỉ lệ thành tiền dòng (làm tròn VND)', () => {
    expect(refundFor(l, 1)).toBe(333_333)
    expect(refundFor(l, 3)).toBe(1_000_000)
    expect(refundFor(l, 0)).toBe(0)
  })
  it('tổng hoàn + danh sách gửi API chỉ gồm dòng có chọn', () => {
    const lines = [l, { id: 2, qty: 2, line_total: 104_000 }]
    expect(refundTotal(lines, { 1: 2, 2: 1 })).toBe(666_667 + 52_000)
    expect(selectedItems(lines, { 2: 1 })).toEqual([{ order_item_id: 2, qty: 1 }])
  })
})
