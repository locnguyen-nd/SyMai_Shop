import type { GiftOverride, QuoteGift, QuoteHint, QuoteWarning } from '@symai/api'

/** Logic thuần cho quà tặng ở POS (server là nguồn đúng; client chỉ hiển thị + gửi gift_overrides). */

/** Token duyệt PIN dùng 1 lần, TTL 2 phút → coi là còn dùng được trong 100 giây (như PaymentModal). */
export const GIFT_TOKEN_TTL_MS = 100_000

/** Lựa chọn của thu ngân với quà của 1 chương trình. */
export interface GiftChoice {
  promotion_id: number
  action: 'REMOVE' | 'SWAP'
  /** SWAP: đơn vị quà mới. */
  unit_id?: number
  /** SWAP: để hiển thị. */
  product_name?: string
  unit_name?: string
  qty?: number
  approval_token: string
  at: number
}

export type GiftChoices = Record<number, GiftChoice>

export interface DisplayGift {
  key: string
  promotion_id: number
  promotion_name: string
  product_name: string
  unit_name: string
  qty: number
  state: 'NORMAL' | 'REMOVED' | 'SWAPPED'
  /** Quà gốc của KM (để đổi lại / hiện "thay cho …"). */
  original: QuoteGift[]
}

/** Dòng giỏ gửi lên /pos/quote. */
export const quoteLinesOf = (lines: { unit_id: number; qty: number }[]) => lines.filter((l) => l.qty > 0).map((l) => ({ unit_id: l.unit_id, qty: l.qty }))

export function quoteKeyOf(lines: { unit_id: number; qty: number }[]): string {
  return quoteLinesOf(lines)
    .sort((a, b) => a.unit_id - b.unit_id)
    .map((l) => `${l.unit_id}:${l.qty}`)
    .join(',')
}

/** Áp lựa chọn bỏ/đổi lên quà server báo. Chỉ xét KM còn có quà trong quote hiện tại. */
export function displayGifts(gifts: QuoteGift[], choices: GiftChoices): DisplayGift[] {
  const byPromo = new Map<number, QuoteGift[]>()
  for (const g of gifts) byPromo.set(g.promotion_id, [...(byPromo.get(g.promotion_id) ?? []), g])
  const out: DisplayGift[] = []
  for (const [pid, list] of byPromo) {
    const c = choices[pid]
    if (c?.action === 'SWAP' && c.unit_id) {
      out.push({
        key: `swap-${pid}`, promotion_id: pid, promotion_name: list[0].promotion_name, product_name: c.product_name ?? '', unit_name: c.unit_name ?? '',
        qty: c.qty ?? 1, state: 'SWAPPED', original: list,
      })
      continue
    }
    for (const g of list) {
      out.push({
        key: `${pid}-${g.unit_id}`, promotion_id: pid, promotion_name: g.promotion_name, product_name: g.product_name, unit_name: g.unit_name,
        qty: g.qty, state: c?.action === 'REMOVE' ? 'REMOVED' : 'NORMAL', original: list,
      })
    }
  }
  return out
}

/** Bỏ lựa chọn của KM không còn quà (giỏ đổi làm mất điều kiện). */
export function pruneChoices(choices: GiftChoices, gifts: QuoteGift[]): GiftChoices {
  const live = new Set(gifts.map((g) => g.promotion_id))
  const out: GiftChoices = {}
  for (const [k, v] of Object.entries(choices)) if (live.has(Number(k))) out[Number(k)] = v
  return out
}

export const choicesFresh = (choices: GiftChoices, now = Date.now()) => Object.values(choices).every((c) => now - c.at < GIFT_TOKEN_TTL_MS)

/** gift_overrides gửi lúc checkout. `token` ghi đè (token mới sau khi duyệt lại PIN). */
export function toOverrides(choices: GiftChoices, token?: string): GiftOverride[] {
  return Object.values(choices).map((c) =>
    c.action === 'SWAP'
      ? { promotion_id: c.promotion_id, action: 'SWAP' as const, unit_id: c.unit_id!, approval_token: token ?? c.approval_token }
      : { promotion_id: c.promotion_id, action: 'REMOVE' as const, approval_token: token ?? c.approval_token },
  )
}

/** Số món quà thực tế tặng (không tính quà đã bỏ). */
export const giftQtyGiven = (d: DisplayGift[]) => d.filter((g) => g.state !== 'REMOVED').reduce((n, g) => n + g.qty, 0)

/** Quà đổi phải cùng giá trị bán lẻ: qty mới = giá trị gốc / giá quà mới, phải chia hết. */
export function swapQty(oldValue: number, newPrice: number): number | null {
  if (newPrice <= 0 || oldValue <= 0 || oldValue % newPrice !== 0) return null
  return oldValue / newPrice
}

export const hintMessage = (h: QuoteHint) => h.message?.trim() || `Mua thêm để nhận quà (${h.promotion_name})`
export const outWarnings = (ws: QuoteWarning[]) => ws.filter((w) => w.code === 'GIFT_OUT')

/** Thông báo bỏ/đổi quà cho thu ngân khi server trả APPROVAL_REQUIRED (meta.action hoặc meta.actions). */
export function needsGiftApproval(meta: unknown): boolean {
  const m = meta as { action?: string; actions?: string[] } | undefined
  return m?.action === 'GIFT_REMOVE' || !!m?.actions?.includes('GIFT_REMOVE')
}
