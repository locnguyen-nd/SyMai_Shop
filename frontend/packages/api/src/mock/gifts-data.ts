import type { CartQuote, GiftChannel, GiftPromoPublic, GiftPromotion, GiftWarningCode, QuoteGift, QuoteHint, QuoteWarning } from '../gifts'
import { products } from './data'

/**
 * Dữ liệu + engine mock chương trình C (tặng quà khi mua), thuần (không phụ thuộc msw) để Astro SSG đọc được.
 * Quy tắc theo docs/01-requirements/promo-gifts-lucky-draw.md mục 4.2 và 12.
 * Id đơn vị theo mock/data.ts: 101 Meiji0 Lon · 102 Meiji0 Thùng · 105 Morinaga Lon · 107 Merries Bịch · 110 Bobby NB70 · 111 Sữa nước Meiji Hộp.
 */

export const GIFT_ADMIN_NOW = Date.now()
const day = 86_400_000
const iso = (t: number) => new Date(t).toISOString()

function mk(p: Partial<GiftPromotion> & Pick<GiftPromotion, 'id' | 'name'>): GiftPromotion {
  return {
    description: null,
    channels: ['WEB', 'POS'],
    starts_at: iso(GIFT_ADMIN_NOW - 7 * day),
    ends_at: iso(GIFT_ADMIN_NOW + 30 * day),
    priority: 10,
    is_active: true,
    min_order_amount: 0,
    repeatable: false,
    max_repeat: 1,
    gift_quota: null,
    gift_given: 0,
    on_gift_out: 'SKIP',
    stackable: false,
    buy_conditions: [],
    gifts: [],
    ...p,
  }
}

/** Danh sách KM tặng quà mock (đổi được qua handler admin trong phiên). */
export const giftPromotions: GiftPromotion[] = [
  mk({
    id: 1, name: 'Mua 2 lon Meiji số 0 tặng 1 hộp sữa nước Meiji', description: 'Mua càng nhiều tặng càng nhiều, tối đa 3 lần.',
    repeatable: true, max_repeat: 3, gift_quota: 100, gift_given: 37,
    buy_conditions: [{ unit_id: 101, min_qty: 2 }], gifts: [{ unit_id: 111, qty: 1 }],
  }),
  mk({
    id: 2, name: 'Hóa đơn từ 1.000.000đ tặng 1 bịch bỉm Bobby', channels: ['WEB', 'POS'],
    min_order_amount: 1_000_000, repeatable: true, max_repeat: 3, gift_quota: 5, gift_given: 4, on_gift_out: 'SKIP',
    gifts: [{ unit_id: 110, qty: 1 }],
  }),
  mk({
    id: 3, name: 'Mua Morinaga Hagukumi 1 tặng 2 hộp sữa nước (POS)', channels: ['POS'],
    gift_quota: null, gift_given: 12, on_gift_out: 'BLOCK',
    buy_conditions: [{ unit_id: 105, min_qty: 1 }], gifts: [{ unit_id: 111, qty: 2 }],
    ends_at: iso(GIFT_ADMIN_NOW + 3 * day),
  }),
  mk({
    id: 4, name: 'Mua 1 Combo 2 Bịch Merries tặng 1 bịch Bobby (đã tạm dừng)', is_active: false,
    gift_given: 3, buy_conditions: [{ unit_id: 108, min_qty: 1 }], gifts: [{ unit_id: 110, qty: 1 }],
    ends_at: iso(GIFT_ADMIN_NOW - 2 * day),
  }),
]
let nextId = 5
export const nextGiftPromoId = () => nextId++

export interface UnitInfo {
  product_id: number
  product_name: string
  unit_name: string
  factor: number
  price: number
  excluded: boolean
  available_qty: number
}

/** Cờ sản phẩm do PATCH /products/{id} (mock) cập nhật. */
export const productFlags = new Map<number, { promo_excluded: boolean; is_gift_only: boolean }>()
export const flagsOf = (productId: number) => productFlags.get(productId) ?? { promo_excluded: false, is_gift_only: false }

export function unitInfo(unitId: number): UnitInfo | null {
  for (const p of products) {
    const u = p.units?.find((x) => x.id === unitId)
    if (u) {
      const factor = u.factor ?? 1
      return {
        product_id: p.id!, product_name: p.name!, unit_name: u.name!, factor, price: u.price ?? 0,
        excluded: flagsOf(p.id!).promo_excluded, available_qty: Math.floor((p.stock?.on_hand ?? 0) / factor),
      }
    }
  }
  return null
}

/** Làm giàu theo hợp đồng admin: tên SP/đơn vị, tồn quà, cảnh báo giá trị quà > 50%. */
export function enrich(p: GiftPromotion): GiftPromotion {
  const buy_conditions = p.buy_conditions.map((c) => ({ ...c, product_name: unitInfo(c.unit_id)?.product_name, unit_name: unitInfo(c.unit_id)?.unit_name }))
  const gifts = p.gifts.map((g) => ({ ...g, product_name: unitInfo(g.unit_id)?.product_name, unit_name: unitInfo(g.unit_id)?.unit_name, available_qty: unitInfo(g.unit_id)?.available_qty ?? 0 }))
  const giftValue = p.gifts.reduce((s, g) => s + (unitInfo(g.unit_id)?.price ?? 0) * g.qty, 0)
  const buyValue = p.buy_conditions.reduce((s, c) => s + (unitInfo(c.unit_id)?.price ?? 0) * c.min_qty, 0) || p.min_order_amount
  const warnings: GiftWarningCode[] = buyValue > 0 && giftValue * 2 > buyValue ? ['GIFT_VALUE_OVER_50PCT'] : []
  return { ...p, slug: p.slug ?? `qua-tang-${p.id}`, buy_conditions, gifts, warnings }
}

export const isLive = (p: GiftPromotion, channel: GiftChannel, now = Date.now()) =>
  p.is_active && p.channels.includes(channel) && Date.parse(p.starts_at) <= now && now < Date.parse(p.ends_at)

export interface CartLineIn {
  unit_id: number
  qty: number
  unit_price: number
}

export interface ApplyResult {
  gifts: QuoteGift[]
  hints: QuoteHint[]
  warnings: QuoteWarning[]
  /** KM BLOCK hết quà (đặt đơn phải 409 GIFT_OUT_OF_STOCK). */
  blocked: GiftPromotion[]
  /** Số lần áp theo KM (để ghi gift_given). */
  applied: { promotion_id: number; gift_qty: number }[]
}

const vnd = (n: number) => `${n.toLocaleString('vi-VN')}đ`

function giftsText(p: GiftPromotion) {
  return p.gifts.map((g) => `${g.qty} ${unitInfo(g.unit_id)?.product_name ?? 'quà'}`).join(' + ')
}

/** Engine tính quà — mô phỏng promo.Apply của backend. */
export function applyPromotions(channel: GiftChannel, cart: CartLineIn[], promos: GiftPromotion[] = giftPromotions, now = Date.now()): ApplyResult {
  const out: ApplyResult = { gifts: [], hints: [], warnings: [], blocked: [], applied: [] }
  const eligible = cart.filter((l) => !(unitInfo(l.unit_id)?.excluded))
  const total = eligible.reduce((s, l) => s + l.unit_price * l.qty, 0)
  const qtyOf = (unitId: number) => eligible.filter((l) => l.unit_id === unitId).reduce((s, l) => s + l.qty, 0)
  const usedUnits = new Set<number>()
  const live = promos.filter((p) => isLive(p, channel, now)).sort((a, b) => b.priority - a.priority || a.id - b.id)
  for (const p of live) {
    // cùng unit_id điều kiện: chỉ KM priority cao nhất
    if (p.buy_conditions.some((c) => usedUnits.has(c.unit_id))) continue
    const perCond = p.buy_conditions.map((c) => Math.floor(qtyOf(c.unit_id) / c.min_qty))
    const perAmount = p.min_order_amount > 0 ? Math.floor(total / p.min_order_amount) : Infinity
    const cap = p.repeatable ? p.max_repeat : 1
    const k = Math.min(...perCond, perAmount, cap)
    if (!Number.isFinite(k) || k < 1) {
      const started = p.buy_conditions.some((c) => qtyOf(c.unit_id) > 0) || (p.buy_conditions.length === 0 && total > 0)
      if (!started) continue
      const unmet = p.buy_conditions.find((c) => qtyOf(c.unit_id) < c.min_qty)
      if (unmet) {
        const info = unitInfo(unmet.unit_id)
        const missing = unmet.min_qty - qtyOf(unmet.unit_id)
        out.hints.push({
          promotion_id: p.id, promotion_name: p.name, missing_qty: missing, missing_amount: null, unit_id: unmet.unit_id,
          message: `Mua thêm ${missing} ${info?.unit_name ?? ''} ${info?.product_name ?? ''} để nhận ${giftsText(p)}`.replace(/\s+/g, ' '),
        })
      } else if (p.min_order_amount > 0 && total < p.min_order_amount) {
        const missing = p.min_order_amount - total
        out.hints.push({ promotion_id: p.id, promotion_name: p.name, missing_qty: null, missing_amount: missing, unit_id: null, message: `Mua thêm ${vnd(missing)} để nhận ${giftsText(p)}` })
      }
      continue
    }
    for (const c of p.buy_conditions) usedUnits.add(c.unit_id)
    const need = p.gifts.reduce((s, g) => s + g.qty * k, 0)
    const quotaLeft = p.gift_quota == null ? Infinity : p.gift_quota - p.gift_given
    const stockShort = p.gifts.some((g) => (unitInfo(g.unit_id)?.available_qty ?? 0) < g.qty * k || unitInfo(g.unit_id)?.excluded)
    if (quotaLeft < need || stockShort) {
      out.warnings.push({ code: 'GIFT_OUT', promotion_id: p.id, message: `Quà "${giftsText(p)}" của chương trình "${p.name}" đã hết` })
      if (p.on_gift_out === 'BLOCK') out.blocked.push(p)
      continue
    }
    for (const g of p.gifts) {
      const info = unitInfo(g.unit_id)!
      out.gifts.push({
        promotion_id: p.id, promotion_name: p.name, product_id: info.product_id, product_name: info.product_name,
        unit_id: g.unit_id, unit_name: info.unit_name, qty: g.qty * k, image_url: null,
      })
    }
    out.applied.push({ promotion_id: p.id, gift_qty: need })
  }
  return out
}

/** Dựng CartQuote từ giỏ và giá từng đơn vị. */
export function buildQuote(channel: GiftChannel, cart: CartLineIn[]): CartQuote {
  const r = applyPromotions(channel, cart)
  const giftedBy = new Map<number, number>()
  for (const g of r.applied) giftedBy.set(g.promotion_id, g.gift_qty)
  const subtotal = cart.reduce((s, l) => s + l.unit_price * l.qty, 0)
  return {
    lines: cart.map((l) => ({ unit_id: l.unit_id, qty: l.qty, unit_price: l.unit_price, line_total: l.unit_price * l.qty, promotion_id: null })),
    gifts: r.gifts, hints: r.hints, warnings: r.warnings, subtotal, discount_amount: 0, total: subtotal,
  }
}

/** Ghi nhận quà đã tặng (gọi khi đơn tạo xong). */
export function commitGifts(r: ApplyResult) {
  for (const a of r.applied) {
    const p = giftPromotions.find((x) => x.id === a.promotion_id)
    if (p) p.gift_given += a.gift_qty
    ordersByPromo.set(a.promotion_id, (ordersByPromo.get(a.promotion_id) ?? 0) + 1)
  }
}
export const ordersByPromo = new Map<number, number>([[1, 21], [2, 4], [3, 12], [4, 3]])

/** StoreProduct.gift_promos cho 1 SP: KM WEB đang chạy có điều kiện mua đơn vị của SP đó. */
export function giftPromosForProduct(productId: number, now = Date.now()): GiftPromoPublic[] {
  if (flagsOf(productId).promo_excluded) return []
  const unitIds = new Set((products.find((p) => p.id === productId)?.units ?? []).map((u) => u.id))
  return giftPromotions
    .filter((p) => isLive(p, 'WEB', now) && p.buy_conditions.some((c) => unitIds.has(c.unit_id)))
    .map((p) => {
      const c = p.buy_conditions.find((x) => unitIds.has(x.unit_id))!
      const info = unitInfo(c.unit_id)
      return {
        promotion_id: p.id,
        name: p.name,
        summary: `Mua ${c.min_qty} ${info?.unit_name.toLowerCase()} tặng ${p.gifts.map((g) => `${g.qty} ${unitInfo(g.unit_id)?.product_name}`).join(' + ')}`,
        gifts: p.gifts.map((g) => ({ name: unitInfo(g.unit_id)?.product_name ?? '', qty: g.qty, image_url: '/img/gift.svg' })),
        ends_at: p.ends_at,
      }
    })
}
