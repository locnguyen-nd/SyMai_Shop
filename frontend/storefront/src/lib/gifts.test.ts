import { describe, expect, it } from 'vitest'
import type { QuoteGift, QuoteHint, QuoteWarning } from '@symai/api'
import { cardGiftText, firstGiftImage, giftCount, giftOutWarnings, hintText, mergeGifts, orderGifts, quoteItems, quoteKey, splitItems, visibleHints } from './gifts'
import { normalizeLookup } from './problem'

const gift = (o: Partial<QuoteGift> = {}): QuoteGift => ({
  promotion_id: 1, promotion_name: 'KM', product_id: 8, product_name: 'Sữa nước', unit_id: 111, unit_name: 'Hộp', qty: 1, image_url: null, ...o,
})
const hint = (o: Partial<QuoteHint> = {}): QuoteHint => ({
  promotion_id: 1, promotion_name: 'KM', message: '', missing_qty: null, missing_amount: null, unit_id: null, ...o,
})

describe('quoteKey / quoteItems', () => {
  it('không phụ thuộc thứ tự dòng, bỏ dòng qty 0', () => {
    const a = quoteKey([{ unit_id: 2, qty: 1 }, { unit_id: 1, qty: 3 }, { unit_id: 9, qty: 0 }])
    const b = quoteKey([{ unit_id: 1, qty: 3 }, { unit_id: 2, qty: 1 }])
    expect(a).toBe('1:3,2:1')
    expect(a).toBe(b)
    expect(quoteItems([{ unit_id: 9, qty: 0 }])).toEqual([])
  })
})

describe('quà trong giỏ', () => {
  it('gộp quà cùng đơn vị từ nhiều KM và đếm tổng', () => {
    const m = mergeGifts([gift({ qty: 1 }), gift({ promotion_id: 2, qty: 2 }), gift({ unit_id: 5, qty: 1 })])
    expect(m).toHaveLength(2)
    expect(m.find((g) => g.unit_id === 111)?.qty).toBe(3)
    expect(giftCount(m)).toBe(4)
  })
  it('splitItems tách dòng quà khỏi dòng đã trả tiền', () => {
    const r = splitItems([{ n: 1 }, { n: 2, is_gift: true }])
    expect(r.paid).toHaveLength(1)
    expect(r.gifts).toHaveLength(1)
  })
})

describe('gợi ý "Mua thêm để nhận quà"', () => {
  it('ưu tiên message của server, thiếu thì tự dựng', () => {
    expect(hintText(hint({ message: 'Mua thêm 1 Lon để nhận quà' }))).toBe('Mua thêm 1 Lon để nhận quà')
    expect(hintText(hint({ missing_amount: 250000 }))).toContain('250.000')
    expect(hintText(hint({ missing_qty: 2, promotion_name: 'KM A' }))).toBe('Mua thêm 2 để nhận quà (KM A)')
  })
  it('mỗi KM một gợi ý, thiếu ít nhất lên đầu, tối đa 2', () => {
    const r = visibleHints([
      hint({ promotion_id: 1, missing_qty: 3 }),
      hint({ promotion_id: 1, missing_qty: 1 }),
      hint({ promotion_id: 2, missing_qty: 1 }),
      hint({ promotion_id: 3, missing_amount: 500000 }),
    ])
    expect(r.map((h) => h.promotion_id)).toEqual([2, 1])
  })
  it('chỉ lấy cảnh báo GIFT_OUT, mỗi KM một lần', () => {
    const ws: QuoteWarning[] = [
      { code: 'GIFT_OUT', promotion_id: 2, message: 'a' },
      { code: 'GIFT_OUT', promotion_id: 2, message: 'b' },
      { code: 'OTHER', promotion_id: 3, message: 'c' },
    ]
    expect(giftOutWarnings(ws)).toHaveLength(1)
  })
})

describe('card sản phẩm', () => {
  const promos = [
    { promotion_id: 1, name: 'KM1', summary: 'Mua 2 lon tặng 1 hộp', gifts: [{ name: 'Sữa', qty: 1, image_url: null }], ends_at: null },
    { promotion_id: 2, name: 'KM2', summary: '', gifts: [{ name: 'Khăn', qty: 1, image_url: '/img/gift.svg' }], ends_at: null },
  ]
  it('hiện KM đầu tiên và +N KM', () => {
    expect(cardGiftText(promos)).toEqual({ text: 'Mua 2 lon tặng 1 hộp', more: 1 })
    expect(cardGiftText([])).toBeNull()
  })
  it('lấy ảnh quà đầu tiên có ảnh', () => {
    expect(firstGiftImage(promos)).toBe('/img/gift.svg')
    expect(firstGiftImage([])).toBeNull()
  })
})

describe('đơn đã đặt', () => {
  it('lấy quà từ items[].is_gift, thiếu thì dùng quà đã báo ở giỏ', () => {
    expect(orderGifts({ items: [{ product_name: 'A', qty: 1 }, { product_name: 'Quà', unit_name: 'Hộp', qty: 2, is_gift: true }] })).toEqual([{ name: 'Quà', unit: 'Hộp', qty: 2 }])
    expect(orderGifts({ items: [{ product_name: 'A', qty: 1 }], quoted_gifts: [gift({ qty: 3 })] })).toEqual([{ name: 'Sữa nước', unit: 'Hộp', qty: 3 }])
    expect(orderGifts(null)).toEqual([])
  })
  it('tra cứu đơn giữ cờ is_gift', () => {
    const r = normalizeLookup({ code: 'SM1', status: 'NEW', items: [{ product_name: 'Quà', qty: 1, unit_price: 0, line_total: 0, is_gift: true }] })
    expect(r.items[0].is_gift).toBe(true)
  })
})
