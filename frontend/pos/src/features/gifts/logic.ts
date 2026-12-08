import type { GiftChannel, GiftOnOut, GiftPromotion, GiftPromotionInput } from '@symai/api'

/** Logic thuần của màn quản lý "Khuyến mãi tặng quà" (chương trình C). */

export type PromoStatus = 'ACTIVE' | 'SCHEDULED' | 'ENDED' | 'PAUSED'

export const STATUS_LABEL: Record<PromoStatus, string> = { ACTIVE: 'Đang chạy', SCHEDULED: 'Sắp diễn ra', ENDED: 'Đã kết thúc', PAUSED: 'Tạm dừng' }

/** Trạng thái hiển thị: tạm dừng ưu tiên, rồi theo thời gian. */
export function promoStatus(p: Pick<GiftPromotion, 'is_active' | 'starts_at' | 'ends_at'>, now = Date.now()): PromoStatus {
  if (Date.parse(p.ends_at) <= now) return 'ENDED'
  if (!p.is_active) return 'PAUSED'
  if (Date.parse(p.starts_at) > now) return 'SCHEDULED'
  return 'ACTIVE'
}

/** Quà còn lại theo quota; null = không giới hạn. */
export const quotaLeft = (p: Pick<GiftPromotion, 'gift_quota' | 'gift_given'>) => (p.gift_quota == null ? null : Math.max(0, p.gift_quota - p.gift_given))

export const quotaText = (p: Pick<GiftPromotion, 'gift_quota' | 'gift_given'>) => (p.gift_quota == null ? `${p.gift_given} / không giới hạn` : `${p.gift_given} / ${p.gift_quota}`)

/** Tóm tắt điều kiện + quà cho cột danh sách. */
export function summaryOf(p: Pick<GiftPromotion, 'buy_conditions' | 'gifts' | 'min_order_amount'>): string {
  const buy = p.buy_conditions.map((c) => `${c.min_qty} ${c.unit_name ?? ''} ${c.product_name ?? ''}`.replace(/\s+/g, ' ').trim())
  if (p.min_order_amount > 0) buy.push(`đơn từ ${p.min_order_amount.toLocaleString('vi-VN')}đ`)
  const gifts = p.gifts.map((g) => `${g.qty} ${g.product_name ?? 'quà'}${g.unit_name ? ` (${g.unit_name})` : ''}`)
  return `Mua ${buy.join(' + ') || '—'} → tặng ${gifts.join(' + ') || '—'}`
}

// ---------- Form ----------
export interface Row {
  key: string
  unitId: string
  qty: string
}
export interface Draft {
  id?: number
  name: string
  description: string
  channels: GiftChannel[]
  startsAt: string
  endsAt: string
  priority: string
  minOrder: string
  repeatable: boolean
  maxRepeat: string
  quota: string
  onGiftOut: GiftOnOut
  stackable: boolean
  isActive: boolean
  conditions: Row[]
  gifts: Row[]
}

let seq = 0
export const newRow = (unitId = '', qty = '1'): Row => ({ key: `r${++seq}`, unitId, qty })

export function emptyDraft(now = Date.now()): Draft {
  return {
    name: '', description: '', channels: ['WEB', 'POS'], startsAt: new Date(now).toISOString(), endsAt: new Date(now + 30 * 86_400_000).toISOString(),
    priority: '10', minOrder: '', repeatable: false, maxRepeat: '1', quota: '', onGiftOut: 'SKIP', stackable: false, isActive: true,
    conditions: [newRow()], gifts: [newRow()],
  }
}

export function toDraft(p: GiftPromotion): Draft {
  return {
    id: p.id, name: p.name, description: p.description ?? '', channels: [...p.channels], startsAt: p.starts_at, endsAt: p.ends_at, priority: String(p.priority),
    minOrder: p.min_order_amount ? String(p.min_order_amount) : '', repeatable: p.repeatable, maxRepeat: String(p.max_repeat),
    quota: p.gift_quota == null ? '' : String(p.gift_quota), onGiftOut: p.on_gift_out, stackable: p.stackable, isActive: p.is_active,
    conditions: p.buy_conditions.map((c) => newRow(String(c.unit_id), String(c.min_qty))),
    gifts: p.gifts.map((g) => newRow(String(g.unit_id), String(g.qty))),
  }
}

const int = (s: string) => (/^\d+$/.test(s.trim()) ? Number(s.trim()) : NaN)

export function toInput(d: Draft): GiftPromotionInput {
  const minOrder = d.minOrder.trim() === '' ? 0 : int(d.minOrder)
  return {
    name: d.name.trim(),
    description: d.description.trim() || null,
    channels: d.channels,
    starts_at: d.startsAt,
    ends_at: d.endsAt,
    priority: int(d.priority) || 0,
    is_active: d.isActive,
    min_order_amount: minOrder,
    repeatable: d.repeatable,
    max_repeat: d.repeatable ? Math.max(1, int(d.maxRepeat) || 1) : 1,
    gift_quota: d.quota.trim() === '' ? null : int(d.quota),
    on_gift_out: d.onGiftOut,
    stackable: d.stackable,
    buy_conditions: d.conditions.filter((r) => r.unitId).map((r) => ({ unit_id: Number(r.unitId), min_qty: int(r.qty) })),
    gifts: d.gifts.filter((r) => r.unitId).map((r) => ({ unit_id: Number(r.unitId), qty: int(r.qty) })),
  }
}

export type Errors = Partial<Record<'name' | 'channels' | 'endsAt' | 'conditions' | 'gifts' | 'minOrder' | 'maxRepeat' | 'quota' | 'priority', string>>

/** `excluded`: unit_id của SP promo_excluded (không được làm điều kiện hay quà). */
export function validateDraft(d: Draft, excluded: ReadonlySet<number> = new Set()): Errors {
  const e: Errors = {}
  if (!d.name.trim()) e.name = 'Nhập tên chương trình'
  if (!d.channels.length) e.channels = 'Chọn ít nhất một kênh'
  if (!(Date.parse(d.endsAt) > Date.parse(d.startsAt))) e.endsAt = 'Phải sau thời điểm bắt đầu'
  if (d.minOrder.trim() !== '' && !(int(d.minOrder) >= 0)) e.minOrder = 'Nhập số tiền hợp lệ'
  const conds = d.conditions.filter((r) => r.unitId)
  if (conds.some((r) => !(int(r.qty) >= 1))) e.conditions = 'Số lượng mua tối thiểu phải ≥ 1'
  else if (new Set(conds.map((r) => r.unitId)).size !== conds.length) e.conditions = 'Một sản phẩm/đơn vị chỉ xuất hiện một lần trong điều kiện'
  else if (conds.some((r) => excluded.has(Number(r.unitId)))) e.conditions = 'Có sản phẩm bị loại khỏi khuyến mại (sữa thay thế sữa mẹ)'
  else if (!conds.length && !(int(d.minOrder) > 0)) e.conditions = 'Cần điều kiện mua sản phẩm hoặc ngưỡng đơn tối thiểu'
  const gifts = d.gifts.filter((r) => r.unitId)
  if (!gifts.length) e.gifts = 'Chọn ít nhất một quà tặng'
  else if (gifts.some((r) => !(int(r.qty) >= 1))) e.gifts = 'Số lượng quà phải ≥ 1'
  else if (new Set(gifts.map((r) => r.unitId)).size !== gifts.length) e.gifts = 'Một quà chỉ xuất hiện một lần'
  else if (gifts.some((r) => excluded.has(Number(r.unitId)))) e.gifts = 'Quà tặng không được là sản phẩm bị loại khỏi khuyến mại'
  if (d.repeatable && !(int(d.maxRepeat) >= 1)) e.maxRepeat = 'Số lần nhân bội tối đa phải ≥ 1'
  if (d.quota.trim() !== '' && !(int(d.quota) >= 1)) e.quota = 'Để trống nếu không giới hạn, hoặc nhập số ≥ 1'
  if (!(int(d.priority) >= 0)) e.priority = 'Độ ưu tiên là số ≥ 0'
  return e
}

/**
 * Cảnh báo giá trị quà > 50% giá hàng được khuyến mại (quy định cần xác nhận, mục 8.3 spec).
 * Trả tỉ lệ quà/hàng (0..) hoặc null khi chưa đủ dữ liệu giá.
 */
export function giftValueRatio(d: Draft, priceOf: (unitId: number) => number | undefined): number | null {
  const gifts = d.gifts.filter((r) => r.unitId)
  const conds = d.conditions.filter((r) => r.unitId)
  let giftValue = 0
  for (const r of gifts) {
    const p = priceOf(Number(r.unitId))
    if (p == null || !(int(r.qty) >= 1)) return null
    giftValue += p * int(r.qty)
  }
  let buyValue = 0
  for (const r of conds) {
    const p = priceOf(Number(r.unitId))
    if (p == null || !(int(r.qty) >= 1)) return null
    buyValue += p * int(r.qty)
  }
  if (!conds.length) buyValue = int(d.minOrder) || 0
  return buyValue > 0 && giftValue > 0 ? giftValue / buyValue : null
}

export const OVER_50 = 0.5
export const isOver50 = (ratio: number | null) => ratio !== null && ratio > OVER_50

export const WARNING_TEXT: Record<string, string> = {
  GIFT_VALUE_OVER_50PCT: 'Giá trị quà vượt 50% giá hàng được khuyến mại. Quy định pháp luật thường giới hạn mức này, cần xác nhận với Sở Công Thương trước khi chạy.',
}
