import { useQuery } from '@tanstack/react-query'
import { useNavigate, useSearchParams } from 'react-router'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { Pagination } from '../../components/Pagination'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { usePager } from '../../lib/usePager'
import { formatDate, formatVND } from '../../lib/format'
import { Tabs } from '../admin/ui'
import { CampaignsPage } from '../campaigns/CampaignsPage'
import { GiftPromotionsPage } from '../gifts/GiftPromotionsPage'
import { PromotionsTab } from '../marketing/PromotionsTab'
import { VouchersTab } from '../marketing/VouchersTab'
import { KIND_LABEL, STATUS_LABEL, metricText, remainingText, rowHref, type HubKind, type HubRow, type HubStatus } from './logic'

type Tab = 'overview' | HubKind
const KIND_TONE = { wheel: 'brand', gift: 'success', promo: 'warning', flash: 'danger', voucher: 'neutral' } as const
const STATUS_TONE = { running: 'success', upcoming: 'brand', paused: 'warning', draft: 'neutral', ended: 'neutral' } as const
type Chip = 'all' | HubStatus
const CHIPS: { key: Chip; label: string }[] = [
  { key: 'all', label: 'Tất cả' }, { key: 'running', label: 'Đang chạy' }, { key: 'upcoming', label: 'Sắp chạy' }, { key: 'paused', label: 'Tạm dừng' }, { key: 'draft', label: 'Nháp' }, { key: 'ended', label: 'Đã kết thúc' },
]
const hubKeys = { overview: ['admin', 'campaign-hub', 'overview'] as const, unified: ['admin', 'campaign-hub', 'unified'] as const }

function Kpi({ label, value, hint, tone }: { label: string; value: string; hint?: string; tone?: string }) {
  return (
    <div className="rounded-card border border-line bg-white p-4">
      <div className="text-sm text-muted">{label}</div>
      <div className={`text-3xl font-bold ${tone ?? ''}`}>{value}</div>
      {hint && <div className="text-sm text-muted">{hint}</div>}
    </div>
  )
}

/** Tổng quan: KPI + số lượng theo trạng thái từ GET /admin/campaigns/overview; danh sách từ GET /admin/campaigns/unified (phân trang server). */
function Overview({ onOpen }: { onOpen: (r: HubRow) => void }) {
  const [sp, setSp] = useSearchParams()
  const chip = (sp.get('status') as Chip | null) ?? 'all'
  const kind = (sp.get('kind') as HubKind | null) ?? null
  const pager = usePager(JSON.stringify([chip, kind]), 25)
  const ov = useQuery({ queryKey: hubKeys.overview, queryFn: () => unwrap(api.GET('/admin/campaigns/overview')) })
  const list = useQuery({
    queryKey: [...hubKeys.unified, chip, kind, pager.cursor ?? '', pager.limit],
    queryFn: () => unwrap(api.GET('/admin/campaigns/unified', { params: { query: { status: chip === 'all' ? undefined : chip, kind: kind ?? undefined, cursor: pager.cursor, limit: pager.limit } } })),
    placeholderData: (prev) => prev,
  })
  const counts = ov.data?.counts ?? {}
  const total = Object.values(counts).reduce((a, b) => a + b, 0)
  const countOf = (k: Chip) => (ov.data ? (k === 'all' ? total : counts[k] ?? 0) : '')
  const k = ov.data?.kpis
  const set = (key: string, v: string | null) => { const n = new URLSearchParams(sp); if (v) n.set(key, v); else n.delete(key); setSp(n, { replace: true }) }

  const columns: Column<HubRow>[] = [
    { key: 'n', header: 'Chiến dịch', card: 'title', cell: (r) => r.name },
    { key: 'k', header: 'Loại', card: 'subtitle', cell: (r) => <Badge tone={KIND_TONE[r.kind]}>{KIND_LABEL[r.kind]}</Badge> },
    { key: 's', header: 'Trạng thái', card: 'aside', cell: (r) => <Badge tone={STATUS_TONE[r.status]}>{STATUS_LABEL[r.status]}</Badge> },
    { key: 'w', header: 'Thời gian', cell: (r) => <span>{formatDate(r.starts_at)} → {formatDate(r.ends_at)}{remainingText(r.ends_at) && <span className="block text-sm text-muted">{remainingText(r.ends_at)}</span>}</span> },
    { key: 'm', header: 'Chỉ số chính', cell: (r) => (
      <span className="block min-w-40">{metricText(r.headline_metric)}
        {r.progress_pct != null && <span className="mt-1 block h-1.5 overflow-hidden rounded-full bg-line-soft" role="progressbar" aria-valuenow={r.progress_pct} aria-valuemin={0} aria-valuemax={100}><i className="block h-full bg-brand-700" style={{ width: `${r.progress_pct}%` }} /></span>}
      </span>
    ) },
  ]
  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4" data-testid="hub-kpis">
        <Kpi label="Lượt tham gia" value={k ? String(k.participations) : '…'} hint="30 ngày qua" />
        <Kpi label="Doanh thu từ chiến dịch" value={k ? formatVND(k.revenue_30d, true) : '…'} hint="30 ngày qua" tone="text-emerald-800" />
        <Kpi label="Ngân sách còn lại" value={k ? formatVND(k.budget_remaining, true) : '…'} hint="vòng quay đang chạy" />
        <Kpi label="Sắp hết hạn" value={k ? String(k.expiring_soon) : '…'} hint="còn ≤ 3 ngày" tone="text-amber-800" />
      </div>
      <Card>
        <div className="mb-3 flex flex-wrap items-center gap-2" role="group" aria-label="Lọc theo trạng thái">
          {CHIPS.map((c) => (
            <button key={c.key} type="button" aria-pressed={chip === c.key} onClick={() => set('status', c.key === 'all' ? null : c.key)}
              className={`min-h-11 rounded-full border px-3 text-[15px] ${chip === c.key ? 'border-brand-700 bg-brand-50 font-semibold text-brand-800' : 'border-line bg-white text-ink-2'}`}>
              {c.label} <span className="text-muted">{countOf(c.key)}</span>
            </button>
          ))}
        </div>
        <div className="mb-3 flex flex-wrap items-center gap-2" role="group" aria-label="Lọc theo loại">
          {(Object.keys(KIND_LABEL) as HubKind[]).map((key) => (
            <button key={key} type="button" aria-pressed={kind === key} onClick={() => set('kind', kind === key ? null : key)}
              className={`min-h-9 rounded-full border px-3 text-sm ${kind === key ? 'border-brand-700 bg-brand-50 font-semibold text-brand-800' : 'border-line bg-white text-ink-2'}`}>{KIND_LABEL[key]}</button>
          ))}
        </div>
        {ov.isError && <p role="alert" className="mb-3 mt-0 text-red-800">Không tải được số liệu tổng quan. <button type="button" className="underline" onClick={() => void ov.refetch()}>Thử lại</button></p>}
        <DataTable
          label="Danh sách chiến dịch"
          rows={list.data?.items}
          columns={columns}
          rowKey={(r) => `${r.kind}-${r.id}`}
          onRowClick={onOpen}
          loading={list.isLoading}
          error={list.error}
          onRetry={() => void list.refetch()}
          empty={total === 0 ? 'Chưa có chiến dịch nào. Bấm “Tạo chiến dịch” để bắt đầu.' : 'Không có chiến dịch khớp bộ lọc. Thử đổi trạng thái hoặc loại.'}
        />
        <Pagination pager={pager} count={list.data?.items.length ?? 0} nextCursor={list.data?.next_cursor} loading={list.isFetching} />
      </Card>
    </div>
  )
}

const TABS: { key: Tab; label: string }[] = [
  { key: 'overview', label: 'Tổng quan' }, { key: 'wheel', label: 'Vòng quay' }, { key: 'gift', label: 'Tặng quà' }, { key: 'promo', label: 'Khuyến mãi' }, { key: 'flash', label: 'Flash sale' }, { key: 'voucher', label: 'Voucher' },
]

/** /campaign-hub — Chiến dịch: tổng quan + 5 loại (vòng quay, tặng quà, khuyến mãi, flash sale, voucher) trong một trang. */
export function CampaignHubPage() {
  const user = useAuth((s) => s.user)
  const nav = useNavigate()
  const [sp, setSp] = useSearchParams()
  const raw = sp.get('tab') as Tab | null
  const tab: Tab = TABS.some((t) => t.key === raw) ? (raw as Tab) : 'overview'
  const setTab = (t: Tab) => setSp(t === 'overview' ? {} : { tab: t })
  const open = (r: HubRow) => { const href = rowHref(r); if (href) void nav(href); else setTab(r.kind) }
  const canEdit = can(user, 'campaignsEdit')
  return (
    <div>
      <PageHeader
        title="Chiến dịch"
        subtitle="Vòng quay, tặng quà, khuyến mãi, flash sale và voucher ở một nơi"
        actions={canEdit && (tab === 'wheel' || tab === 'overview') && <Button onClick={() => void nav('/campaigns/new')}>+ Tạo vòng quay / quay số</Button>}
      />
      <Tabs tabs={TABS} value={tab} onChange={setTab} label="Loại chiến dịch" />
      {tab === 'overview' && <Overview onOpen={open} />}
      {tab === 'wheel' && <CampaignsPage />}
      {tab === 'gift' && <GiftPromotionsPage />}
      {tab === 'promo' && <PromotionsTab flash={false} />}
      {tab === 'flash' && <PromotionsTab flash />}
      {tab === 'voucher' && <VouchersTab />}
    </div>
  )
}
