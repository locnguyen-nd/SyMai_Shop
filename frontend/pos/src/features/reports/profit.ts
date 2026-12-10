export interface ProfitRow {
  key: string
  /** Tên hiển thị (backend trả key là id; mock có thể bỏ trống). */
  label?: string
  batch_code?: string | null
  expiry_date?: string | null
  qty_sold_base: number
  revenue: number
  cogs: number
  gross_profit: number
  margin_pct: number
}
export type GroupBy = 'batch' | 'product' | 'brand' | 'supplier' | 'channel' | 'promotion'

export const GROUP_LABEL: Record<GroupBy, string> = {
  batch: 'Lô',
  product: 'Sản phẩm',
  brand: 'Hãng',
  supplier: 'Nhà cung cấp',
  channel: 'Kênh',
  promotion: 'Chương trình KM',
}

/** Biên lãi gộp % làm tròn 1 chữ số; doanh thu ≤ 0 → 0 (tránh chia 0). Tiền là số nguyên VND. */
export function marginPct(grossProfit: number, revenue: number): number {
  return revenue > 0 ? Math.round((grossProfit / revenue) * 1000) / 10 : 0
}

/** Bán dưới giá vốn (L-02): lãi gộp âm. */
export const isNegative = (r: Pick<ProfitRow, 'gross_profit'>) => r.gross_profit < 0

export function summarize(rows: Pick<ProfitRow, 'revenue' | 'cogs'>[]) {
  const revenue = rows.reduce((s, r) => s + r.revenue, 0)
  const cogs = rows.reduce((s, r) => s + r.cogs, 0)
  return { revenue, cogs, gross_profit: revenue - cogs, margin_pct: marginPct(revenue - cogs, revenue) }
}

export const negativeCount = (rows: ProfitRow[]) => rows.filter(isNegative).length

/** Nhãn dòng: theo lô hiện "Sản phẩm · Lô". */
export const rowLabel = (r: Pick<ProfitRow, 'key' | 'label'>) => r.label || r.key
