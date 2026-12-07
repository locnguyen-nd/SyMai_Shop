import type { Schemas } from '@symai/api'

export type StockLine = { product_id?: number; product_name: string; unit_name?: string }
/** Thông điệp thiếu hàng cho từng dòng lỗi (meta.lines) — rơi về dạng cũ nếu backend chưa trả lines. */
export function stockMessages(meta: Schemas['Problem']['meta'], lines: StockLine[], fallback: string): string[] {
  const out: string[] = []
  for (const pl of meta?.lines ?? []) {
    if (pl.reason !== 'INSUFFICIENT_STOCK' && pl.reason !== 'OUT_OF_STOCK') continue
    const l = lines[pl.line_index]
    const name = l ? `${l.product_name}${l.unit_name ? ` (${l.unit_name})` : ''}` : `Dòng ${pl.line_index + 1}`
    out.push(pl.reason === 'OUT_OF_STOCK' ? `${name}: hết hàng` : `${name}: cần ${pl.requested_qty ?? '?'}, chỉ còn ${pl.available_qty ?? 0}`)
  }
  if (out.length) return out
  const m = meta as { product_id?: number; requested?: number; available?: number } | undefined
  if (m?.requested !== undefined && m.available !== undefined) {
    const line = lines.find((l) => l.product_id === m.product_id)
    return [`${line?.product_name ?? `SP #${m.product_id}`}: cần ${m.requested}, chỉ còn ${m.available} (đơn vị cơ sở)`]
  }
  return [fallback]
}
