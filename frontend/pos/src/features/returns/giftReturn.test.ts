import { describe, expect, it } from 'vitest'
import { giftDeduction, giftNotReturnedIds, parseGiftReturnMeta, withGiftsReturned } from './giftReturn'

const meta = { gifts: [{ order_item_id: 1173, product_name: 'Sữa nước', unit_name: 'Hộp', qty: 1, retail_price: 28000 }, { bad: true }] }

describe('GIFT_RETURN_REQUIRED', () => {
  it('đọc meta.gifts, bỏ phần tử sai', () => {
    const g = parseGiftReturnMeta(meta)
    expect(g).toHaveLength(1)
    expect(g[0]).toMatchObject({ order_item_id: 1173, qty: 1 })
    expect(parseGiftReturnMeta(undefined)).toEqual([])
    expect(parseGiftReturnMeta({ gifts: 'x' })).toEqual([])
  })
  it('trả cả quà: thêm dòng quà, không trùng', () => {
    const g = parseGiftReturnMeta(meta)
    expect(withGiftsReturned([{ order_item_id: 1171, qty: 1 }], g)).toEqual([{ order_item_id: 1171, qty: 1 }, { order_item_id: 1173, qty: 1 }])
    expect(withGiftsReturned([{ order_item_id: 1173, qty: 1 }], g)).toHaveLength(1)
  })
  it('không trả quà: gift_not_returned và số tiền bị trừ', () => {
    const g = parseGiftReturnMeta(meta)
    expect(giftNotReturnedIds(g)).toEqual([1173])
    expect(giftDeduction(g)).toBe(28000)
    expect(giftDeduction([{ order_item_id: 1, product_name: 'x', qty: 1 }])).toBeNull()
  })
})
