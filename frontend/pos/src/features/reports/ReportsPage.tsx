import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Badge, Card, CardHeader, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { SelectField, TextField } from '../../components/Field'
import { formatDate, formatVND } from '../../lib/format'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { call } from '../admin/http'
import { downloadText, toCsv, toExcelHtml } from '../admin/csv'
import { Tabs } from '../admin/ui'
import { BarChart, HBars } from './Charts'
import { GROUP_LABEL, isNegative, negativeCount, rowLabel, type GroupBy, type ProfitRow } from './profit'

type Tab = 'revenue' | 'profit' | 'top' | 'stock' | 'funnel' | 'gift'
const TABS = [
  { key: 'revenue', label: 'Doanh thu' },
  { key: 'profit', label: 'Lãi gộp theo lô' },
  { key: 'top', label: 'Top sản phẩm' },
  { key: 'stock', label: 'Giá trị tồn' },
  { key: 'funnel', label: 'Phễu website' },
  { key: 'gift', label: 'Chi phí quà tặng' },
] as const

interface SalesRow { key: string; orders: number; revenue: number; cogs?: number; gross_profit?: number }
const vnDate = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' })
const daysAgo = (n: number) => vnDate.format(new Date(Date.now() - n * 86_400_000))

const monthStart = () => daysAgo(0).slice(0, 8) + '01'
const PRESETS: { label: string; range: () => [string, string] }[] = [
  { label: 'Hôm nay', range: () => [daysAgo(0), daysAgo(0)] },
  { label: '7 ngày', range: () => [daysAgo(6), daysAgo(0)] },
  { label: '30 ngày', range: () => [daysAgo(29), daysAgo(0)] },
  { label: 'Tháng này', range: () => [monthStart(), daysAgo(0)] },
]

/** Kỳ liền trước có cùng độ dài, để so sánh. */
function prevRange(from: string, to: string): [string, string] {
  const len = Math.round((Date.parse(to) - Date.parse(from)) / 86_400_000) + 1
  const end = new Date(Date.parse(from) - 86_400_000)
  const start = new Date(end.getTime() - (len - 1) * 86_400_000)
  return [vnDate.format(start), vnDate.format(end)]
}

function Kpi({ label, value, delta, sub }: { label: string; value: string; delta?: number | null; sub?: string }) {
  return (
    <div className="rounded-card border border-line bg-white p-4">
      <div className="text-sm text-muted">{label}</div>
      <div className="mt-1 text-2xl font-bold text-ink">{value}</div>
      <div className="mt-1 flex items-center gap-2 text-sm">
        {delta != null && Number.isFinite(delta) && (
          <span className={delta >= 0 ? 'font-semibold text-emerald-700' : 'font-semibold text-red-700'}>{delta >= 0 ? '▲' : '▼'} {Math.abs(Math.round(delta))}%</span>
        )}
        {sub && <span className="text-muted">{sub}</span>}
      </div>
    </div>
  )
}

const change = (cur: number, prev: number): number | null => (prev > 0 ? ((cur - prev) / prev) * 100 : null)

function ExportButtons({ name, headers, rows }: { name: string; headers: string[]; rows: (string | number | null)[][] }) {
  return (
    <div className="flex gap-2">
      <Button variant="secondary" onClick={() => downloadText(`${name}.csv`, toCsv(headers, rows))}>Xuất CSV</Button>
      <Button variant="secondary" onClick={() => downloadText(`${name}.xls`, toExcelHtml(headers, rows), 'application/vnd.ms-excel')}>Xuất Excel</Button>
    </div>
  )
}

export function ReportsPage() {
  const [tab, setTab] = useState<Tab>('revenue')
  const [from, setFrom] = useState(daysAgo(29))
  const [to, setTo] = useState(daysAgo(0))
  return (
    <div>
      <PageHeader title="Báo cáo" />
      <Tabs tabs={[...TABS]} value={tab} onChange={setTab} label="Loại báo cáo" />
      {tab !== 'stock' && (
        <div className="mb-4 flex flex-col gap-3">
          <div className="flex flex-wrap gap-2" role="group" aria-label="Khoảng nhanh">
            {PRESETS.map((p) => {
              const [f, t] = p.range()
              const on = f === from && t === to
              return (
                <button key={p.label} type="button" aria-pressed={on} onClick={() => { setFrom(f); setTo(t) }} className={`min-h-11 rounded-full border px-4 text-[15px] font-semibold ${on ? 'border-brand-700 bg-brand-700 text-white' : 'border-line bg-white text-ink-2'}`}>{p.label}</button>
              )
            })}
          </div>
          <div className="grid grid-cols-2 gap-3 sm:max-w-md">
            <TextField label="Từ ngày" type="date" value={from} max={to} onChange={(e) => setFrom(e.target.value)} />
            <TextField label="Đến ngày" type="date" value={to} min={from} onChange={(e) => setTo(e.target.value)} />
          </div>
        </div>
      )}
      {tab === 'revenue' && <RevenueTab from={from} to={to} />}
      {tab === 'profit' && <ProfitTab from={from} to={to} />}
      {tab === 'top' && <TopTab from={from} to={to} />}
      {tab === 'stock' && <StockTab />}
      {tab === 'funnel' && <FunnelTab from={from} to={to} />}
      {tab === 'gift' && <GiftCostTab from={from} to={to} />}
    </div>
  )
}

const salesCols = (label: string): Column<SalesRow>[] => [
  { key: 'k', header: label, cell: (r) => r.key, card: 'title' },
  { key: 'o', header: 'Số đơn', align: 'right', cell: (r) => r.orders },
  { key: 'r', header: 'Doanh thu', align: 'right', card: 'aside', cell: (r) => <b>{formatVND(r.revenue, true)}</b> },
  { key: 'c', header: 'Giá vốn', align: 'right', cell: (r) => formatVND(r.cogs) },
  { key: 'g', header: 'Lãi gộp', align: 'right', cell: (r) => formatVND(r.gross_profit) },
]

function useSales(group: string, from: string, to: string) {
  return useQuery({
    queryKey: ['reports', 'sales', group, from, to],
    queryFn: () => call<{ rows: SalesRow[] }>('GET', `/reports/sales?from=${from}&to=${to}&group_by=${group}`),
  })
}

function RevenueTab({ from, to }: { from: string; to: string }) {
  const day = useSales('day', from, to)
  const ch = useSales('channel', from, to)
  const [pf, pt] = prevRange(from, to)
  const prev = useSales('day', pf, pt)
  const rows = day.data?.rows ?? []
  const total = rows.reduce((s, r) => s + r.revenue, 0)
  const orders = rows.reduce((s, r) => s + r.orders, 0)
  const profit = rows.reduce((s, r) => s + (r.gross_profit ?? 0), 0)
  const pRows = prev.data?.rows ?? []
  const pTotal = pRows.reduce((s, r) => s + r.revenue, 0)
  const pOrders = pRows.reduce((s, r) => s + r.orders, 0)
  const pProfit = pRows.reduce((s, r) => s + (r.gross_profit ?? 0), 0)
  const best = rows.length ? rows.reduce((a, b) => (b.revenue > a.revenue ? b : a)) : null
  const chRows = ch.data?.rows ?? []
  return (
    <div className="flex flex-col gap-4">
      {rows.length > 0 && (
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <Kpi label="Doanh thu" value={formatVND(total, true)} delta={change(total, pTotal)} sub="so với kỳ trước" />
          <Kpi label="Số đơn" value={String(orders)} delta={change(orders, pOrders)} sub={orders ? `TB ${formatVND(Math.round(total / orders), true)}/đơn` : undefined} />
          <Kpi label="Lãi gộp" value={formatVND(profit, true)} delta={change(profit, pProfit)} sub={total ? `biên ${Math.round((profit / total) * 100)}%` : undefined} />
          <Kpi label="Ngày bán tốt nhất" value={best ? formatVND(best.revenue, true) : '—'} sub={best?.key} />
        </div>
      )}
      {chRows.length > 0 && (
        <Card>
          <CardHeader title="Tỉ trọng doanh thu theo kênh" />
          <HBars rows={chRows.map((r) => ({ label: r.key, value: r.revenue, text: `${formatVND(r.revenue, true)} · ${total ? Math.round((r.revenue / total) * 100) : 0}%` }))} />
        </Card>
      )}
      <Card>
        <CardHeader title={`Doanh thu theo ngày${rows.length ? ` · ${formatVND(total, true)}` : ''}`} actions={rows.length > 0 && <ExportButtons name={`doanh-thu-${from}_${to}`} headers={['Ngày', 'Số đơn', 'Doanh thu', 'Giá vốn', 'Lãi gộp']} rows={rows.map((r) => [r.key, r.orders, r.revenue, r.cogs ?? 0, r.gross_profit ?? 0])} />} />
        {rows.length > 0 && <BarChart label="Doanh thu và lãi gộp theo ngày" data={rows.map((r) => ({ label: r.key, value: r.revenue, value2: r.gross_profit }))} />}
        <DataTable label="Doanh thu theo ngày" rows={day.data?.rows} columns={salesCols('Ngày')} rowKey={(r) => r.key} loading={day.isLoading} error={day.error} />
      </Card>
      <Card>
        <CardHeader title="Doanh thu theo kênh" />
        <DataTable label="Doanh thu theo kênh" rows={ch.data?.rows} columns={salesCols('Kênh')} rowKey={(r) => r.key} loading={ch.isLoading} error={ch.error} />
      </Card>
    </div>
  )
}

function ProfitTab({ from, to }: { from: string; to: string }) {
  const [groupBy, setGroupBy] = useState<GroupBy>('batch')
  const [negOnly, setNegOnly] = useState(false)
  const q = useQuery({
    queryKey: ['reports', 'batch-profit', from, to, groupBy],
    queryFn: () =>
      call<{ totals: { revenue: number; cogs: number; gross_profit: number; margin_pct: number }; rows: ProfitRow[] }>(
        'GET',
        `/reports/batch-profit?from=${from}&to=${to}&group_by=${groupBy}`,
      ),
  })
  const all = q.data?.rows ?? []
  const rows = negOnly ? all.filter(isNegative) : all
  const neg = negativeCount(all)
  const t = q.data?.totals
  const cols: Column<ProfitRow>[] = [
    { key: 'k', header: GROUP_LABEL[groupBy], card: 'title', cell: (r) => rowLabel(r) },
    ...(groupBy === 'batch'
      ? [
          { key: 'b', header: 'Lô', card: 'subtitle' as const, cell: (r: ProfitRow) => r.batch_code ?? '—' },
          { key: 'e', header: 'HSD', cell: (r: ProfitRow) => formatDate(r.expiry_date) },
        ]
      : []),
    { key: 'q', header: 'SL bán (gốc)', align: 'right', cell: (r) => r.qty_sold_base },
    { key: 'r', header: 'Doanh thu', align: 'right', cell: (r) => formatVND(r.revenue) },
    { key: 'c', header: 'Giá vốn', align: 'right', cell: (r) => formatVND(r.cogs) },
    { key: 'g', header: 'Lãi gộp', align: 'right', card: 'aside', cell: (r) => <b className={isNegative(r) ? 'text-red-700' : 'text-emerald-700'}>{formatVND(r.gross_profit)}</b> },
    { key: 'm', header: 'Biên', align: 'right', cell: (r) => (isNegative(r) ? <Badge tone="danger">{r.margin_pct}% — âm</Badge> : `${r.margin_pct}%`) },
  ]
  const csvRows = rows.map((r) => [rowLabel(r), r.batch_code ?? '', r.expiry_date ?? '', r.qty_sold_base, r.revenue, r.cogs, r.gross_profit, r.margin_pct])
  return (
    <Card>
      <CardHeader title="Lãi gộp theo lô" actions={rows.length > 0 && <ExportButtons name={`lai-gop-${groupBy}-${from}_${to}`} headers={[GROUP_LABEL[groupBy], 'Lô', 'HSD', 'SL bán (gốc)', 'Doanh thu', 'Giá vốn', 'Lãi gộp', 'Biên %']} rows={csvRows} />} />
      <div className="mb-4 grid grid-cols-1 items-end gap-3 sm:grid-cols-[minmax(0,260px)_auto]">
        <SelectField label="Nhóm theo" value={groupBy} onChange={(e) => setGroupBy(e.target.value as GroupBy)}>
          {(Object.keys(GROUP_LABEL) as GroupBy[]).map((g) => <option key={g} value={g}>{GROUP_LABEL[g]}</option>)}
        </SelectField>
        <label className="flex min-h-11 items-center gap-2 text-[15px]">
          <input type="checkbox" className="size-5" checked={negOnly} onChange={(e) => setNegOnly(e.target.checked)} />
          Chỉ dòng bán dưới giá vốn
        </label>
      </div>
      {t && (
        <div className="mb-4 grid grid-cols-2 gap-3 md:grid-cols-4" aria-label="Tổng hợp">
          <Stat label="Doanh thu" value={formatVND(t.revenue, true)} />
          <Stat label="Giá vốn (theo lô)" value={formatVND(t.cogs, true)} />
          <Stat label="Lãi gộp" value={formatVND(t.gross_profit, true)} />
          <Stat label="Biên lãi" value={`${t.margin_pct}%`} />
        </div>
      )}
      {neg > 0 && (
        <p role="alert" className="mb-3 rounded-lg bg-red-50 px-3 py-2 text-[15px] text-red-800" data-testid="neg-warning">
          Cảnh báo: {neg} dòng bán dưới giá vốn (biên âm). <button type="button" className="min-h-11 font-semibold underline" onClick={() => setNegOnly(true)}>Lọc</button>
        </p>
      )}
      <DataTable label="Lãi gộp" rows={q.data ? rows : undefined} columns={cols} rowKey={(r) => `${r.key}|${r.batch_code}`} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty="Không có dữ liệu trong kỳ" />
      <p className="mt-3 text-sm text-muted">Doanh thu dòng đơn được phân bổ cho từng lô theo số lượng gốc đã xuất (FEFO). Đã trừ hàng trả lại.</p>
    </Card>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0 rounded-card border border-line bg-white p-3">
      <p className="m-0 text-sm text-muted">{label}</p>
      <p className="m-0 mt-1 text-lg font-bold break-words">{value}</p>
    </div>
  )
}

function TopTab({ from, to }: { from: string; to: string }) {
  const q = useSales('product', from, to)
  const rows = (q.data?.rows ?? []).slice(0, 10)
  return (
    <Card>
      <CardHeader title="Top sản phẩm theo doanh thu" actions={rows.length > 0 && <ExportButtons name={`top-san-pham-${from}_${to}`} headers={['Sản phẩm', 'SL bán', 'Doanh thu', 'Lãi gộp']} rows={rows.map((r) => [r.key, r.orders, r.revenue, r.gross_profit ?? 0])} />} />
      {q.isLoading ? <p className="text-muted">Đang tải…</p> : <HBars rows={rows.map((r) => ({ label: r.key, value: r.revenue, text: formatVND(r.revenue, true) }))} />}
    </Card>
  )
}

type StockGroup = 'category' | 'brand' | 'supplier' | 'expiry_bucket'
const STOCK_GROUP: Record<StockGroup, string> = { category: 'Ngành hàng', brand: 'Thương hiệu', supplier: 'Nhà cung cấp', expiry_bucket: 'Nhóm hạn dùng' }

/** Spec 0.7.0 chưa khai slow_items (backend có) — plan bổ sung. */
interface SlowItem { product_id: number; product_name: string; qty_base: number; value: number; days_idle: number }
const slowCols: Column<SlowItem>[] = [
  { key: 'n', header: 'Sản phẩm', card: 'title', cell: (r) => r.product_name },
  { key: 'q', header: 'Tồn (gốc)', align: 'right', cell: (r) => r.qty_base },
  { key: 'v', header: 'Giá trị tồn', align: 'right', card: 'aside', cell: (r) => formatVND(r.value) },
  { key: 'd', header: 'Số ngày chưa bán', align: 'right', cell: (r) => r.days_idle },
]

function StockTab() {
  const [groupBy, setGroupBy] = useState<StockGroup>('category')
  const q = useQuery({ queryKey: ['reports', 'stock-value', groupBy], queryFn: () => unwrap(api.GET('/reports/stock-value', { params: { query: { group_by: groupBy } } })) })
  const slow = ((q.data as { slow_items?: SlowItem[] } | undefined)?.slow_items) ?? []
  const rows = (q.data?.rows ?? []).map((r) => ({ label: r.label ?? r.key ?? '—', qty: r.qty_base ?? 0, value: r.value ?? 0 }))
  return (
    <Card>
      <CardHeader title={`Giá trị tồn theo giá vốn lô${q.data ? ` · ${formatVND(q.data.total_value ?? 0, true)}` : ''}`} actions={rows.length > 0 && <ExportButtons name="gia-tri-ton" headers={['Nhóm', 'Số lượng (gốc)', 'Giá trị']} rows={rows.map((r) => [r.label, r.qty, r.value])} />} />
      <div className="mb-3 max-w-xs"><SelectField label="Nhóm theo" value={groupBy} onChange={(e) => setGroupBy(e.target.value as StockGroup)}>
        {(Object.keys(STOCK_GROUP) as StockGroup[]).map((g) => <option key={g} value={g}>{STOCK_GROUP[g]}</option>)}
      </SelectField></div>
      {q.isLoading ? <p className="text-muted">Đang tải…</p> : <HBars rows={rows.map((r) => ({ label: `${r.label} (${formatVND(r.qty)} sp)`, value: r.value, text: formatVND(r.value, true) }))} />}
      {slow.length > 0 && (
        <div className="mt-4">
          <h3 className="mb-2 mt-0 text-base font-semibold">Hàng tồn lâu chưa bán</h3>
          <DataTable
            label="Hàng tồn lâu"
            rows={slow}
            columns={slowCols}
            rowKey={(r) => String(r.product_id)}
          />
        </div>
      )}
      <p className="mt-3 text-sm text-muted">Không tính lô bị chặn (hết hạn / hỏng).</p>
    </Card>
  )
}

interface FunnelRow { key: string; view_item: number; add_to_cart: number; begin_checkout: number; purchase: number }
const pct = (a: number, b: number) => (b > 0 ? `${((a / b) * 100).toFixed(1)}%` : '—')

/** GET /reports/store-funnel (B-30): đếm phiên duy nhất theo bước; cần cờ `store_events` bật để có số liệu. */
function FunnelTab({ from, to }: { from: string; to: string }) {
  const [group, setGroup] = useState<'day' | 'source'>('source')
  const q = useQuery({
    queryKey: ['reports', 'funnel', group, from, to],
    queryFn: () => call<{ rows: FunnelRow[]; totals: FunnelRow }>('GET', `/reports/store-funnel?from=${from}&to=${to}&group_by=${group}`),
  })
  const cols: Column<FunnelRow>[] = [
    { key: 'k', header: group === 'day' ? 'Ngày' : 'Nguồn', card: 'title', cell: (r) => r.key },
    { key: 'v', header: 'Xem SP', align: 'right', cell: (r) => r.view_item },
    { key: 'a', header: 'Thêm giỏ', align: 'right', cell: (r) => r.add_to_cart },
    { key: 'b', header: 'Vào thanh toán', align: 'right', cell: (r) => r.begin_checkout },
    { key: 'p', header: 'Đặt hàng', align: 'right', cell: (r) => <b>{r.purchase}</b> },
    { key: 'r', header: 'Tỉ lệ chốt', align: 'right', card: 'aside', cell: (r) => pct(r.purchase, r.view_item) },
  ]
  const t = q.data?.totals
  return (
    <Card>
      <CardHeader title="Phễu website: xem → giỏ → thanh toán → đặt" actions={
        <SelectField label="Nhóm theo" value={group} onChange={(e) => setGroup(e.target.value as 'day' | 'source')}>
          <option value="source">Nguồn</option><option value="day">Ngày</option>
        </SelectField>} />
      {t && <p className="mt-0 text-muted">Cả kỳ: {t.view_item} lượt xem, {t.add_to_cart} thêm giỏ, {t.begin_checkout} vào thanh toán, {t.purchase} đặt hàng (chốt {pct(t.purchase, t.view_item)}).</p>}
      <DataTable label="Phễu website" rows={q.data?.rows} columns={cols} rowKey={(r) => r.key} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty="Chưa có sự kiện. Bật cờ store_events trong Cài đặt để thu số liệu." />
    </Card>
  )
}

interface GiftCostRow { promotion_id: number; promotion_name: string; orders: number; cost_vnd: number }

/** GET /reports/gift-cost: giá vốn FEFO của quà đã tặng (đơn COMPLETED, trừ phần khách trả lại). */
function GiftCostTab({ from, to }: { from: string; to: string }) {
  const q = useQuery({ queryKey: ['reports', 'gift-cost', from, to], queryFn: () => call<{ rows: GiftCostRow[] }>('GET', `/reports/gift-cost?from=${from}&to=${to}`) })
  const rows = q.data?.rows ?? []
  const total = rows.reduce((s, r) => s + r.cost_vnd, 0)
  const cols: Column<GiftCostRow>[] = [
    { key: 'n', header: 'Chương trình', card: 'title', cell: (r) => r.promotion_name },
    { key: 'o', header: 'Số đơn', align: 'right', cell: (r) => r.orders },
    { key: 'c', header: 'Chi phí quà (giá vốn)', align: 'right', card: 'aside', cell: (r) => <b>{formatVND(r.cost_vnd, true)}</b> },
  ]
  return (
    <Card>
      <CardHeader title="Chi phí quà tặng theo chương trình" actions={rows.length > 0 && <ExportButtons name={`chi-phi-qua-${from}_${to}`} headers={['Chương trình', 'Số đơn', 'Chi phí']} rows={rows.map((r) => [r.promotion_name, r.orders, r.cost_vnd])} />} />
      {rows.length > 0 && <p className="mt-0 text-muted">Tổng chi phí quà trong kỳ: <b>{formatVND(total, true)}</b></p>}
      <DataTable label="Chi phí quà tặng" rows={q.data?.rows} columns={cols} rowKey={(r) => r.promotion_id} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty="Chưa tặng quà nào trong kỳ" />
    </Card>
  )
}
