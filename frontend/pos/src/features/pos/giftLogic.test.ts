import { describe, expect, it } from 'vitest'
import type { QuoteGift } from '@symai/api'
import { choicesFresh, displayGifts, giftQtyGiven, needsGiftApproval, pruneChoices, quoteKeyOf, swapQty, toOverrides, type GiftChoices } from './giftLogic'

const g = (o: Partial<QuoteGift> = {}): QuoteGift => ({
  promotion_id: 1, promotion_name: 'KM1', product_id: 8, product_name: 'Sữa nước Meiji', unit_id: 111, unit_name: 'Hộp', qty: 2, image_url: null, ...o,
})
const rm = (o = {}) => ({ promotion_id: 1, action: 'REMOVE' as const, approval_token: 'appr.GIFT_REMOVE.1', at: 1000, ...o })

describe('displayGifts', () => {
  it('quà bình thường giữ nguyên', () => {
    const d = displayGifts([g()], {})
    expect(d).toHaveLength(1)
    expect(d[0]).toMatchObject({ state: 'NORMAL', qty: 2, product_name: 'Sữa nước Meiji' })
  })
  it('bỏ quà: giữ dòng nhưng đánh dấu REMOVED và không tính vào số quà tặng', () => {
    const d = displayGifts([g()], { 1: rm() })
    expect(d[0].state).toBe('REMOVED')
    expect(giftQtyGiven(d)).toBe(0)
  })
  it('đổi quà: thay toàn bộ quà của KM bằng 1 dòng mới', () => {
    const choices: GiftChoices = { 1: { ...rm(), action: 'SWAP', unit_id: 9, product_name: 'Khăn ướt', unit_name: 'Gói', qty: 4 } }
    const d = displayGifts([g(), g({ unit_id: 5, product_name: 'Khác' })], choices)
    expect(d).toHaveLength(1)
    expect(d[0]).toMatchObject({ state: 'SWAPPED', product_name: 'Khăn ướt', qty: 4 })
    expect(d[0].original).toHaveLength(2)
  })
})

describe('overrides', () => {
  it('REMOVE và SWAP đúng hợp đồng, có thể ghi đè token mới', () => {
    const o = toOverrides({ 1: rm(), 2: { ...rm({ promotion_id: 2 }), action: 'SWAP', unit_id: 9 } }, 'NEWTOK')
    expect(o).toEqual([
      { promotion_id: 1, action: 'REMOVE', approval_token: 'NEWTOK' },
      { promotion_id: 2, action: 'SWAP', unit_id: 9, approval_token: 'NEWTOK' },
    ])
  })
  it('bỏ lựa chọn của KM không còn quà', () => {
    expect(Object.keys(pruneChoices({ 1: rm(), 2: rm({ promotion_id: 2 }) }, [g()]))).toEqual(['1'])
  })
  it('token hết hạn sau 100 giây', () => {
    expect(choicesFresh({ 1: rm() }, 1000 + 99_000)).toBe(true)
    expect(choicesFresh({ 1: rm() }, 1000 + 101_000)).toBe(false)
    expect(choicesFresh({})).toBe(true)
  })
})

describe('đổi quà cùng giá trị', () => {
  it('chỉ nhận khi chia hết giá trị gốc', () => {
    expect(swapQty(56000, 28000)).toBe(2)
    expect(swapQty(56000, 165000)).toBeNull()
    expect(swapQty(0, 1000)).toBeNull()
  })
})

describe('khác', () => {
  it('quoteKey ổn định theo thứ tự', () => {
    expect(quoteKeyOf([{ unit_id: 2, qty: 1 }, { unit_id: 1, qty: 2 }])).toBe('1:2,2:1')
  })
  it('nhận biết lỗi cần duyệt bỏ quà', () => {
    expect(needsGiftApproval({ action: 'GIFT_REMOVE' })).toBe(true)
    expect(needsGiftApproval({ actions: ['DISCOUNT_OVER_LIMIT', 'GIFT_REMOVE'] })).toBe(true)
    expect(needsGiftApproval({ actions: ['DEBT_OVER_LIMIT'] })).toBe(false)
    expect(needsGiftApproval(undefined)).toBe(false)
  })
})
