export const RETURN_WINDOW_DAYS = 30

interface Line { id?: number; qty?: number; line_total?: number; returned_qty?: number }

/** Số ngày từ lúc bán đến `now` (làm tròn xuống). */
export function daysSince(iso: string | undefined, now: number = Date.now()): number {
  if (!iso) return 0
  return Math.floor((now - new Date(iso).getTime()) / 86_400_000)
}

/** Quá hạn đổi trả (mặc định 30 ngày) → cần PIN OWNER. */
export function isOverWindow(iso: string | undefined, now: number = Date.now(), days: number = RETURN_WINDOW_DAYS): boolean {
  return daysSince(iso, now) > days
}

/** Số lượng còn có thể trả của dòng. */
export function returnableQty(l: Line): number {
  return Math.max((l.qty ?? 0) - (l.returned_qty ?? 0), 0)
}

export function clampQty(l: Line, want: number): number {
  return Math.min(Math.max(Math.trunc(want) || 0, 0), returnableQty(l))
}

/** Tiền hoàn của `qty` đơn vị: theo thành tiền thực của dòng (đã trừ giảm giá), làm tròn VND. */
export function refundFor(l: Line, qty: number): number {
  if (!l.qty || qty <= 0) return 0
  return Math.round(((l.line_total ?? 0) * qty) / l.qty)
}

export function refundTotal(lines: Line[], sel: Record<number, number>): number {
  return lines.reduce((s, l) => s + refundFor(l, sel[l.id ?? 0] ?? 0), 0)
}

export function selectedItems(lines: Line[], sel: Record<number, number>) {
  return lines.filter((l) => (sel[l.id ?? 0] ?? 0) > 0).map((l) => ({ order_item_id: l.id!, qty: sel[l.id!] }))
}

/** Đơn còn có thể trả: đã hoàn tất (đơn NEW/PACKING/CANCELLED/RETURNED không trả được) và còn dòng chưa trả hết. */
export function filterReturnable<T extends { status?: string; items?: Line[] }>(orders: T[]): T[] {
  return orders.filter((o) => o.status === 'COMPLETED' && (o.items ?? []).some((l) => returnableQty(l) > 0))
}
