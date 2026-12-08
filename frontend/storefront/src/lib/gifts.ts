import type { CartQuote, GiftPromoPublic, QuoteGift, QuoteHint, QuoteWarning } from '@symai/api'

/** Logic thuần cho chương trình "Tặng quà khi mua" ở storefront (server là nguồn đúng, client chỉ hiển thị). */

export const QUOTE_DEBOUNCE_MS = 350

/** Dòng gửi lên /store/cart/quote (chỉ unit_id + qty, bỏ dòng qty ≤ 0). */
export function quoteItems(lines: { unit_id: number; qty: number }[]) {
  return lines.filter((l) => l.qty > 0).map((l) => ({ unit_id: l.unit_id, qty: l.qty }))
}

/** Khóa so sánh giỏ: cùng khóa thì không cần gọi lại quote. Không phụ thuộc thứ tự dòng. */
export function quoteKey(lines: { unit_id: number; qty: number }[]): string {
  return quoteItems(lines)
    .sort((a, b) => a.unit_id - b.unit_id)
    .map((l) => `${l.unit_id}:${l.qty}`)
    .join(',')
}

/** Gộp các dòng quà cùng sản phẩm + đơn vị (nhiều KM có thể tặng cùng một món). */
export function mergeGifts(gifts: QuoteGift[]): QuoteGift[] {
  const m = new Map<string, QuoteGift>()
  for (const g of gifts) {
    const k = `${g.unit_id}`
    const cur = m.get(k)
    m.set(k, cur ? { ...cur, qty: cur.qty + g.qty } : { ...g })
  }
  return [...m.values()]
}

export const giftCount = (gifts: QuoteGift[]) => gifts.reduce((n, g) => n + g.qty, 0)

/** Câu gợi ý "Mua thêm …": ưu tiên message của server; thiếu thì tự dựng từ missing_qty / missing_amount. */
export function hintText(h: QuoteHint): string {
  if (h.message?.trim()) return h.message.trim()
  if (h.missing_amount) return `Mua thêm ${h.missing_amount.toLocaleString('vi-VN')}đ để nhận quà (${h.promotion_name})`
  if (h.missing_qty) return `Mua thêm ${h.missing_qty} để nhận quà (${h.promotion_name})`
  return h.promotion_name
}

/** Gợi ý hiển thị: mỗi KM một gợi ý, gần đạt nhất trước (thiếu ít nhất), tối đa `max`. */
export function visibleHints(hints: QuoteHint[], max = 2): QuoteHint[] {
  const seen = new Set<number>()
  const uniq = hints.filter((h) => (seen.has(h.promotion_id) ? false : (seen.add(h.promotion_id), true)))
  const score = (h: QuoteHint) => (h.missing_qty ?? Number.MAX_SAFE_INTEGER / 2) * 1_000_000 + (h.missing_amount ?? 0) / 1000
  return uniq.sort((a, b) => score(a) - score(b)).slice(0, max)
}

/** Cảnh báo "Quà đã hết" (mỗi KM một dòng). */
export function giftOutWarnings(warnings: QuoteWarning[]): QuoteWarning[] {
  const seen = new Set<number>()
  return warnings.filter((w) => w.code === 'GIFT_OUT' && (seen.has(w.promotion_id) ? false : (seen.add(w.promotion_id), true)))
}

/** Dòng tóm tắt dưới card: câu đầu tiên của KM, thêm "+N" nếu còn KM khác. */
export function cardGiftText(promos: GiftPromoPublic[]): { text: string; more: number } | null {
  if (!promos.length) return null
  return { text: promos[0].summary || promos[0].name, more: promos.length - 1 }
}

/** Ảnh quà đầu tiên có ảnh trong các KM (để làm thumbnail trên card). */
export function firstGiftImage(promos: GiftPromoPublic[]): string | null {
  for (const p of promos) for (const g of p.gifts) if (g.image_url) return g.image_url
  return null
}

/** Quà của một đơn: từ items[].is_gift nếu BE trả, ngược lại dùng quà đã báo ở giỏ. */
export function orderGifts(
  order: { items?: { product_name: string; unit_name?: string; qty: number; is_gift?: boolean }[]; quoted_gifts?: QuoteGift[] } | null,
): { name: string; unit?: string; qty: number }[] {
  if (!order) return []
  const fromItems = (order.items ?? []).filter((i) => i.is_gift).map((i) => ({ name: i.product_name, unit: i.unit_name, qty: i.qty }))
  if (fromItems.length) return fromItems
  return (order.quoted_gifts ?? []).map((g) => ({ name: g.product_name, unit: g.unit_name, qty: g.qty }))
}

/** Tách dòng đơn thường và quà (hiển thị riêng, quà giá 0). */
export function splitItems<T extends { is_gift?: boolean }>(items: T[]): { paid: T[]; gifts: T[] } {
  return { paid: items.filter((i) => !i.is_gift), gifts: items.filter((i) => i.is_gift) }
}

export const emptyQuote: CartQuote = { lines: [], gifts: [], hints: [], warnings: [], subtotal: 0, discount_amount: 0, total: 0 }
