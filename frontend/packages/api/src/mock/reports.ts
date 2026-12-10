import { http, HttpResponse } from 'msw'
import { batches, products } from './data'
import { API, requireAuth } from './util'

/** F-06 báo cáo (OWNER). Ghi đè /reports/sales sơ sài ở catalog.ts: vẫn giữ group_by=channel cho KPI dashboard. */

interface Fact {
  batch_code: string | null
  expiry_date: string | null
  product: string
  brand: string
  supplier: string
  channel: 'POS' | 'WEB'
  promotion: string
  qty: number
  revenue: number
  cogs: number
}
const day = 86_400_000
const dateIn = (d: number) => new Date(Date.now() + d * day).toISOString().slice(0, 10)

const facts: Fact[] = [
  { batch_code: 'MJ2409C', expiry_date: dateIn(90), product: 'Sữa Meiji số 0 800g', brand: 'Meiji', supplier: 'Công ty Sữa Việt Nhật', channel: 'POS', promotion: 'Không KM', qty: 24, revenue: 11_520_000, cogs: 10_920_000 },
  { batch_code: 'MJ2409C', expiry_date: dateIn(90), product: 'Sữa Meiji số 0 800g', brand: 'Meiji', supplier: 'Công ty Sữa Việt Nhật', channel: 'WEB', promotion: 'Không KM', qty: 6, revenue: 2_940_000, cogs: 2_730_000 },
  { batch_code: 'MJ2405A', expiry_date: dateIn(14), product: 'Sữa Meiji số 0 800g', brand: 'Meiji', supplier: 'Công ty Sữa Việt Nhật', channel: 'POS', promotion: 'Flash sale 12.12', qty: 9, revenue: 3_600_000, cogs: 4_095_000 },
  { batch_code: 'MN0912', expiry_date: dateIn(60), product: 'Sữa nước Morinaga 180ml', brand: 'Morinaga', supplier: 'Nhập khẩu Mẹ & Bé', channel: 'POS', promotion: 'Không KM', qty: 32, revenue: 704_000, cogs: 736_000 },
  { batch_code: 'NOLOT', expiry_date: null, product: 'Bỉm Merries quần M58', brand: 'Merries', supplier: 'Đại lý Bỉm Bé Yêu', channel: 'POS', promotion: 'Không KM', qty: 18, revenue: 4_860_000, cogs: 3_960_000 },
  { batch_code: 'NOLOT', expiry_date: null, product: 'Bỉm Merries quần M58', brand: 'Merries', supplier: 'Đại lý Bỉm Bé Yêu', channel: 'WEB', promotion: 'Không KM', qty: 7, revenue: 1_995_000, cogs: 1_540_000 },
  { batch_code: 'AP2311', expiry_date: dateIn(40), product: 'Sữa Aptamil Profutura 1 800g', brand: 'Aptamil', supplier: 'Công ty Sữa Việt Nhật', channel: 'WEB', promotion: 'Không KM', qty: 5, revenue: 3_650_000, cogs: 3_000_000 },
  { batch_code: 'AP2311', expiry_date: dateIn(40), product: 'Sữa Aptamil Profutura 1 800g', brand: 'Aptamil', supplier: 'Công ty Sữa Việt Nhật', channel: 'POS', promotion: 'Combo bỉm + sữa', qty: 3, revenue: 2_100_000, cogs: 1_800_000 },
  { batch_code: 'BB2603', expiry_date: dateIn(400), product: 'Bỉm Bobby L44', brand: 'Bobby', supplier: 'Đại lý Bỉm Bé Yêu', channel: 'POS', promotion: 'Không KM', qty: 20, revenue: 3_600_000, cogs: 3_200_000 },
]

export const GROUPS = ['batch', 'product', 'brand', 'supplier', 'channel', 'promotion'] as const

const pct = (gp: number, rev: number) => (rev > 0 ? Math.round((gp / rev) * 1000) / 10 : 0)

export function batchProfit(groupBy: string, negativeOnly: boolean, productQ?: string) {
  const keyOf = (f: Fact) =>
    groupBy === 'batch' ? `${f.product}|${f.batch_code}` : ({ product: f.product, brand: f.brand, supplier: f.supplier, channel: f.channel, promotion: f.promotion } as Record<string, string>)[groupBy] ?? f.product
  const map = new Map<string, { key: string; batch_code: string | null; expiry_date: string | null; qty_sold_base: number; revenue: number; cogs: number }>()
  for (const f of facts) {
    if (productQ && !f.product.toLowerCase().includes(productQ.toLowerCase())) continue
    const k = keyOf(f)
    const r = map.get(k) ?? { key: groupBy === 'batch' ? f.product : k, batch_code: groupBy === 'batch' ? f.batch_code : null, expiry_date: groupBy === 'batch' ? f.expiry_date : null, qty_sold_base: 0, revenue: 0, cogs: 0 }
    r.qty_sold_base += f.qty
    r.revenue += f.revenue
    r.cogs += f.cogs
    map.set(k, r)
  }
  let rows = [...map.values()].map((r) => ({ ...r, gross_profit: r.revenue - r.cogs, margin_pct: pct(r.revenue - r.cogs, r.revenue) }))
  if (negativeOnly) rows = rows.filter((r) => r.gross_profit < 0)
  rows.sort((a, b) => a.gross_profit - b.gross_profit)
  const revenue = rows.reduce((s, r) => s + r.revenue, 0)
  const cogs = rows.reduce((s, r) => s + r.cogs, 0)
  return { totals: { revenue, cogs, gross_profit: revenue - cogs, margin_pct: pct(revenue - cogs, revenue) }, rows }
}

function dayRows(from: string, to: string) {
  const start = new Date(from + 'T00:00:00Z').getTime()
  const end = new Date(to + 'T00:00:00Z').getTime()
  const out: { key: string; orders: number; revenue: number; cogs: number; gross_profit: number }[] = []
  for (let t = start, i = 0; t <= end && i < 62; t += day, i++) {
    const revenue = 2_000_000 + ((i * 7919) % 13) * 350_000
    const cogs = Math.round(revenue * (0.78 + ((i * 31) % 7) / 100))
    out.push({ key: new Date(t).toISOString().slice(0, 10), orders: 8 + (i % 9), revenue, cogs, gross_profit: revenue - cogs })
  }
  return out
}

export const reportsHandlers = [
  http.get(`${API}/reports/store-funnel`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const by = new URL(request.url).searchParams.get('group_by') ?? 'day'
    const rows = (by === 'source' ? ['(direct)', 'facebook', 'zalo'] : [dateIn(-2), dateIn(-1), dateIn(0)]).map((key, i) => ({ key, view_item: 120 - i * 30, add_to_cart: 40 - i * 10, begin_checkout: 18 - i * 4, purchase: 9 - i * 2 }))
    const totals = { key: 'total', view_item: 300, add_to_cart: 100, begin_checkout: 42, purchase: 21 }
    return HttpResponse.json({ rows, totals })
  }),
  http.get(`${API}/reports/gift-cost`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json({ rows: [{ promotion_id: 1, promotion_name: 'Mua 2 thùng tặng khăn', orders: 14, cost_vnd: 420000 }] })
  }),
  http.get(`${API}/reports/sales`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const url = new URL(request.url)
    const gb = url.searchParams.get('group_by') ?? 'channel'
    const from = url.searchParams.get('from') ?? dateIn(-29)
    const to = url.searchParams.get('to') ?? dateIn(0)
    let rows: { key: string; orders: number; revenue: number; cogs: number; gross_profit: number }[]
    if (gb === 'day') rows = dayRows(from, to)
    else if (gb === 'product') {
      const m = new Map<string, { key: string; orders: number; revenue: number; cogs: number; gross_profit: number }>()
      for (const f of facts) {
        const r = m.get(f.product) ?? { key: f.product, orders: 0, revenue: 0, cogs: 0, gross_profit: 0 }
        r.orders += f.qty
        r.revenue += f.revenue
        r.cogs += f.cogs
        r.gross_profit = r.revenue - r.cogs
        m.set(f.product, r)
      }
      rows = [...m.values()].sort((x, y) => y.revenue - x.revenue)
    } else if (gb === 'method')
      rows = [
        { key: 'CASH', orders: 20, revenue: 15_200_000, cogs: 12_100_000, gross_profit: 3_100_000 },
        { key: 'BANK_TRANSFER', orders: 6, revenue: 5_400_000, cogs: 4_400_000, gross_profit: 1_000_000 },
        { key: 'DEBT', orders: 1, revenue: 1_130_000, cogs: 880_000, gross_profit: 250_000 },
      ]
    else
      rows = [
        { key: 'POS', orders: 23, revenue: 18_450_000, cogs: 14_760_000, gross_profit: 3_690_000 },
        { key: 'WEB', orders: 4, revenue: 3_280_000, cogs: 2_620_000, gross_profit: 660_000 },
      ]
    return HttpResponse.json({ rows })
  }),
  http.get(`${API}/reports/batch-profit`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const url = new URL(request.url)
    return HttpResponse.json(
      batchProfit(url.searchParams.get('group_by') ?? 'batch', url.searchParams.get('negative_only') === 'true', url.searchParams.get('q') ?? undefined),
    )
  }),
  // Spec 0.6.1 /reports/stock-value: group_by category|brand|supplier|expiry_bucket.
  http.get(`${API}/reports/stock-value`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const groupBy = new URL(request.url).searchParams.get('group_by') ?? 'category'
    const m = new Map<string, { key: string; label: string; qty_base: number; value: number }>()
    for (const b of batches) {
      if (b.is_blocked) continue
      const p = products.find((x) => x.id === b.product_id)
      let key = 'other'
      let label = 'Khác'
      if (groupBy === 'category') [key, label] = [String(p?.category?.id ?? 'other'), p?.category?.name ?? 'Khác']
      else if (groupBy === 'brand') [key, label] = [String(p?.brand?.id ?? 'other'), p?.brand?.name ?? 'Khác']
      else if (groupBy === 'supplier') [key, label] = ['mock', 'Nhà cung cấp mẫu']
      else {
        const d = b.expiry_date ? Math.floor((new Date(b.expiry_date).getTime() - Date.now()) / 86_400_000) : 9999
        ;[key, label] = d < 0 ? ['EXPIRED', 'Đã hết hạn'] : d < 90 ? ['LT_90', 'Dưới 90 ngày'] : d < 180 ? ['LT_180', 'Dưới 180 ngày'] : ['GT_180', 'Trên 180 ngày']
      }
      const r = m.get(key) ?? { key, label, qty_base: 0, value: 0 }
      r.qty_base += b.qty_on_hand ?? 0
      r.value += (b.qty_on_hand ?? 0) * (b.unit_cost ?? 0)
      m.set(key, r)
    }
    const rows = [...m.values()].sort((x, y) => y.value - x.value)
    return HttpResponse.json({ as_of: new Date().toISOString().slice(0, 10), total_value: rows.reduce((s, r) => s + r.value, 0), rows, slow_items: [] })
  }),
]
