import type { Flash, Label, Product, StoreUnit } from './types'

/** Tối đa số icon nhãn hiện trên card; phần còn lại gom thành "+N". */
export const MAX_CARD_LABELS = 3
/** Ngưỡng tem % (phần 6.2 spec): giảm < 5% không hiện tem. */
export const MIN_PCT = 5

/** pct = round((compare − price) / compare × 100); 0 nếu không giảm. */
export function salePct(compare: number | null | undefined, price: number): number {
  if (!compare || compare <= price) return 0
  return Math.round(((compare - price) / compare) * 100)
}

/** Tiết kiệm làm tròn nghìn: 55000 -> "55K"; < 1.000đ -> null (ẩn chip). */
export function savingsLabel(compare: number | null | undefined, price: number): string | null {
  if (!compare || compare <= price) return null
  const diff = compare - price
  return diff >= 1000 ? `${Math.round(diff / 1000)}K` : null
}

/** 3 icon đầu (đã theo sort_order từ server) + số nhãn còn lại. */
export function splitLabels(labels: Label[], max = MAX_CARD_LABELS) {
  return { shown: labels.slice(0, max), rest: labels.slice(max) }
}

export function isSoldOut(p: Product) {
  return p.units.every((u) => !u.in_stock)
}

/** Đơn vị hiển thị: đơn vị còn hàng đầu tiên. */
export function displayUnit(p: Product): StoreUnit | undefined {
  return p.units.find((u) => u.in_stock) ?? p.units[0]
}

/** Chênh giữa đồng hồ server và máy khách (ms), tính 1 lần khi tải. */
export function clockOffset(f: Flash, clientNow = Date.now()): number {
  const s = Date.parse(f.server_now)
  return Number.isNaN(s) ? 0 : s - clientNow
}

/** ms còn lại của flash theo giờ server; <= 0 là hết giờ. */
export function flashRemainingMs(f: Flash, offset: number, clientNow = Date.now()): number {
  return Date.parse(f.ends_at) - (clientNow + offset)
}

/** Flash còn hiệu lực: chưa hết giờ và còn suất (qty_limit = 0 nghĩa là không giới hạn). */
export function flashLive(f: Flash | null, remainingMs: number, sold = f?.sold_qty ?? 0): boolean {
  if (!f) return false
  return remainingMs > 0 && (f.qty_limit <= 0 || sold < f.qty_limit)
}

export function formatClock(ms: number): string {
  const t = Math.max(0, Math.floor(ms / 1000))
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(Math.floor(t / 3600))}:${pad(Math.floor((t % 3600) / 60))}:${pad(t % 60)}`
}
