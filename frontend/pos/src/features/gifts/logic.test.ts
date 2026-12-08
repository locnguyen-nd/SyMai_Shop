import { describe, expect, it } from 'vitest'
import type { GiftPromotion } from '@symai/api'
import { emptyDraft, giftValueRatio, isOver50, newRow, promoStatus, quotaLeft, quotaText, summaryOf, toDraft, toInput, validateDraft } from './logic'

const NOW = Date.parse('2026-12-10T05:00:00Z')
const promo = (o: Partial<GiftPromotion> = {}): GiftPromotion => ({
  id: 1, name: 'KM', description: null, channels: ['WEB', 'POS'], starts_at: '2026-12-01T00:00:00Z', ends_at: '2027-01-01T00:00:00Z', priority: 10, is_active: true,
  min_order_amount: 0, repeatable: true, max_repeat: 3, gift_quota: 100, gift_given: 37, on_gift_out: 'SKIP', stackable: false,
  buy_conditions: [{ unit_id: 101, min_qty: 2, product_name: 'Sữa Meiji 0', unit_name: 'Lon' }],
  gifts: [{ unit_id: 111, qty: 1, product_name: 'Sữa nước', unit_name: 'Hộp', available_qty: 96 }], ...o,
})
const price = (id: number) => ({ 101: 520000, 111: 28000, 110: 165000 })[id as 101]

describe('trạng thái & quota', () => {
  it('xác định trạng thái theo thời gian và tạm dừng', () => {
    expect(promoStatus(promo(), NOW)).toBe('ACTIVE')
    expect(promoStatus(promo({ is_active: false }), NOW)).toBe('PAUSED')
    expect(promoStatus(promo({ starts_at: '2026-12-20T00:00:00Z' }), NOW)).toBe('SCHEDULED')
    expect(promoStatus(promo({ ends_at: '2026-12-09T00:00:00Z', is_active: false }), NOW)).toBe('ENDED')
  })
  it('quota còn lại và null = không giới hạn', () => {
    expect(quotaLeft(promo())).toBe(63)
    expect(quotaLeft(promo({ gift_quota: null }))).toBeNull()
    expect(quotaText(promo())).toBe('37 / 100')
    expect(quotaText(promo({ gift_quota: null }))).toContain('không giới hạn')
  })
  it('tóm tắt điều kiện → quà, kể cả ngưỡng đơn', () => {
    expect(summaryOf(promo())).toBe('Mua 2 Lon Sữa Meiji 0 → tặng 1 Sữa nước (Hộp)')
    expect(summaryOf(promo({ buy_conditions: [], min_order_amount: 1000000 }))).toContain('đơn từ 1.000.000đ')
  })
})

describe('form ↔ API', () => {
  it('toDraft rồi toInput giữ nguyên dữ liệu', () => {
    const p = promo()
    const input = toInput(toDraft(p))
    expect(input).toMatchObject({
      name: 'KM', repeatable: true, max_repeat: 3, gift_quota: 100, on_gift_out: 'SKIP', min_order_amount: 0,
      buy_conditions: [{ unit_id: 101, min_qty: 2 }], gifts: [{ unit_id: 111, qty: 1 }],
    })
  })
  it('không nhân bội thì max_repeat = 1; quota trống = null', () => {
    const d = { ...toDraft(promo()), repeatable: false, maxRepeat: '5', quota: '' }
    const i = toInput(d)
    expect(i.max_repeat).toBe(1)
    expect(i.gift_quota).toBeNull()
  })
})

describe('validateDraft', () => {
  const ok = () => ({ ...emptyDraft(NOW), name: 'A', conditions: [newRow('101', '2')], gifts: [newRow('111', '1')] })
  it('hợp lệ', () => expect(validateDraft(ok())).toEqual({}))
  it('thiếu tên, kênh, quà, điều kiện', () => {
    const e = validateDraft({ ...emptyDraft(NOW), channels: [] })
    expect(Object.keys(e).sort()).toEqual(['channels', 'conditions', 'gifts', 'name'])
  })
  it('chỉ ngưỡng đơn (không có SP điều kiện) vẫn hợp lệ', () => {
    expect(validateDraft({ ...ok(), conditions: [newRow()], minOrder: '1000000' })).toEqual({})
  })
  it('chặn SP promo_excluded ở điều kiện và quà', () => {
    expect(validateDraft(ok(), new Set([101])).conditions).toBeTruthy()
    expect(validateDraft(ok(), new Set([111])).gifts).toBeTruthy()
  })
  it('thời gian kết thúc phải sau bắt đầu; trùng đơn vị bị chặn', () => {
    expect(validateDraft({ ...ok(), endsAt: ok().startsAt }).endsAt).toBeTruthy()
    expect(validateDraft({ ...ok(), gifts: [newRow('111', '1'), newRow('111', '2')] }).gifts).toBeTruthy()
  })
  it('nhân bội cần max_repeat ≥ 1, quota ≥ 1', () => {
    expect(validateDraft({ ...ok(), repeatable: true, maxRepeat: '0' }).maxRepeat).toBeTruthy()
    expect(validateDraft({ ...ok(), quota: '0' }).quota).toBeTruthy()
  })
})

describe('cảnh báo quà > 50%', () => {
  it('tính tỉ lệ giá trị quà / hàng điều kiện', () => {
    const d = { ...emptyDraft(NOW), conditions: [newRow('101', '2')], gifts: [newRow('111', '1')] }
    const r = giftValueRatio(d, price)
    expect(r).toBeCloseTo(28000 / 1040000)
    expect(isOver50(r)).toBe(false)
    const big = { ...d, gifts: [newRow('110', '4')] }
    expect(isOver50(giftValueRatio(big, price))).toBe(true)
  })
  it('theo ngưỡng đơn khi không có SP điều kiện; thiếu giá → null', () => {
    const d = { ...emptyDraft(NOW), conditions: [newRow()], minOrder: '200000', gifts: [newRow('110', '1')] }
    expect(isOver50(giftValueRatio(d, price))).toBe(true)
    expect(giftValueRatio({ ...d, gifts: [newRow('999', '1')] }, price)).toBeNull()
  })
})
