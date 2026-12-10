import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useNavigate, useSearchParams } from 'react-router'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { formatDate, formatVND } from '../../lib/format'
import { Tabs } from '../admin/ui'
import { call } from '../admin/http'
import { campaignApi, campaignKeys } from '../campaigns/api'
import { CampaignsPage } from '../campaigns/CampaignsPage'
import { giftApi, giftKeys } from '../gifts/api'
import { GiftPromotionsPage } from '../gifts/GiftPromotionsPage'
import { promoStatus as giftPromoStatus } from '../gifts/logic'
import { PromotionsTab } from '../marketing/PromotionsTab'
import { VouchersTab } from '../marketing/VouchersTab'
import { KIND_LABEL, STATUS_LABEL, campaignStatus, countBy, expiringSoon, pct, promoStatusOf, remainingText, sortRows, timeStatus, type HubKind, type HubRow, type HubStatus } from './logic'

type Tab = 'overview' | HubKind
const KIND_TONE = { wheel: 'brand', gift: 'success', promo: 'warning', flash: 'danger', voucher: 'neutral' } as const
const STATUS_TONE = { running: 'success', upcoming: 'brand', paused: 'warning', draft: 'neutral', ended: 'neutral' } as const
type Chip = 'all' | HubStatus
const CHIPS: { key: Chip; label: string }[] = [
  { key: 'all', label: 'Tất cả' }, { key: 'running', label: 'Đang chạy' }, { key: 'upcoming', label: 'Sắp chạy' }, { key: 'paused', label: 'Tạm dừng' }, { key: 'draft', label: 'Nháp' }, { key: 'ended', label: 'Đã kết thúc' },
]

interface PromoRaw { id: number; name: string; type: string; status?: 'SCHEDULED' | 'ACTIVE' | 'ENDED' | 'DISABLED'; starts_at: string; ends_at: string; items: { sold_qty?: number; qty_limit?: number | null }[] }
interface VoucherRaw { id: number; code: string; name: string; is_active?: boolean; starts_at: string; ends_at: string; total_limit: number | null; used_count?: number }
const listOf = <T,>(d: { items: T[] } | T[] | undefined): T[] => (d ? (Array.isArray(d) ? d : d.items) : [])

/** Gộp 5 loại chiến dịch từ các API hiện có thành một danh sách (client-side; endpoint tổng hợp phía server là bước sau). */
function useHubRows() {
  const wheel = useQuery({ queryKey: campaignKeys.all, queryFn: () => campaignApi.list() })
  const gift = useQuery({ queryKey: giftKeys.all, queryFn: () => giftApi.list({ limit: 200 }) })
  const promos = useQuery({ queryKey: ['admin', 'promotions'], queryFn: () => call<{ items: PromoRaw[] } | PromoRaw[]>('GET', '/admin/promotions?limit=500') })
  const flash = useQuery({ queryKey: ['admin', 'flash-sales'], queryFn: () => call<{ items: PromoRaw[] } | PromoRaw[]>('GET', '/admin/flash-sales?limit=500') })
  const vouchers = useQuery({ queryKey: ['admin', 'vouchers'], queryFn: () => call<{ items: VoucherRaw[] } | VoucherRaw[]>('GET', '/admin/vouchers?limit=500') })
  const rows = useMemo<HubRow[]>(() => {
    const out: HubRow[] = []
    for (const c of wheel.data?.items ?? []) {
      out.push({ key: `wheel-${c.id}`, kind: 'wheel', id: c.id, name: c.name, status: campaignStatus(c.status, c.starts_at, c.ends_at), starts_at: c.starts_at, ends_at: c.ends_at, href: `/campaigns/${c.id}`,
        metric: c.kind === 'WHEEL' ? `Ngân sách ${formatVND(c.spent_budget, true)} / ${formatVND(c.total_budget, true)}` : `Quay lấy số ${c.number_min ?? '?'}–${c.number_max ?? '?'}`,
        progress: c.kind === 'WHEEL' ? pct(c.spent_budget, c.total_budget) : null })
    }
    for (const g of gift.data?.items ?? []) {
      const st = giftPromoStatus(g)
      out.push({ key: `gift-${g.id}`, kind: 'gift', id: g.id, name: g.name, starts_at: g.starts_at, ends_at: g.ends_at, metric: `Đã tặng ${g.gift_given}${g.gift_quota != null ? ` / ${g.gift_quota}` : ''} quà`, progress: pct(g.gift_given, g.gift_quota),
        status: st === 'ACTIVE' ? 'running' : st === 'SCHEDULED' ? 'upcoming' : st === 'PAUSED' ? 'paused' : 'ended' })
    }
    for (const p of listOf(promos.data)) {
      if (p.type === 'FLASH_SALE') continue
      out.push({ key: `promo-${p.id}`, kind: 'promo', id: p.id, name: p.name, status: promoStatusOf(p.status, p.starts_at, p.ends_at), starts_at: p.starts_at, ends_at: p.ends_at, metric: `${p.items.length} mục`, progress: null })
    }
    for (const p of listOf(flash.data)) {
      const it = p.items[0]
      out.push({ key: `flash-${p.id}`, kind: 'flash', id: p.id, name: p.name, status: promoStatusOf(p.status, p.starts_at, p.ends_at), starts_at: p.starts_at, ends_at: p.ends_at, metric: `Đã bán ${it?.sold_qty ?? 0} / ${it?.qty_limit ?? '∞'} suất`, progress: pct(it?.sold_qty ?? 0, it?.qty_limit) })
    }
    for (const v of listOf(vouchers.data)) {
      out.push({ key: `voucher-${v.id}`, kind: 'voucher', id: v.id, name: `${v.code} · ${v.name}`, status: timeStatus(v.is_active !== false, v.starts_at, v.ends_at), starts_at: v.starts_at, ends_at: v.ends_at, metric: `Đã dùng ${v.used_count ?? 0}${v.total_limit != null ? ` / ${v.total_limit}` : ''} lượt`, progress: pct(v.used_count ?? 0, v.total_limit) })
    }
    return sortRows(out)
  }, [wheel.data, gift.data, promos.data, flash.data, vouchers.data])
  const loading = wheel.isLoading || gift.isLoading || promos.isLoading || flash.isLoading || vouchers.isLoading
  const failed = [wheel, gift, promos, flash, vouchers].filter((q) => q.isError).length
  return { rows, loading, failed, refetch: () => void Promise.all([wheel, gift, promos, flash, vouchers].map((q) => q.refetch())) }
}

function Kpi({ label, value, hint, tone }: { label: string; value: number; hint?: string; tone?: string }) {
  return (
    <div className="rounded-card border border-line bg-white p-4">
      <div className="text-sm text-muted">{label}</div>
      <div className={`text-3xl font-bold ${tone ?? ''}`}>{value}</div>
      {hint && <div className="text-sm text-muted">{hint}</div>}
    </div>
  )
}

function Overview({ onOpen }: { onOpen: (r: HubRow) => void }) {
  const [sp, setSp] = useSearchParams()
  const chip = (sp.get('status') as Chip | null) ?? 'all'
  const kind = (sp.get('kind') as HubKind | null) ?? null
  const { rows, loading, failed, refetch } = useHubRows()
  const counts = countBy(rows)
  const shown = rows.filter((r) => (chip === 'all' || r.status === chip) && (!kind || r.kind === kind))
  const set = (k: string, v: string | null) => { const n = new URLSearchParams(sp); if (v) n.set(k, v); else n.delete(k); setSp(n, { replace: true }) }

  const columns: Column<HubRow>[] = [
    { key: 'n', header: 'Chiến dịch', card: 'title', cell: (r) => r.name },
    { key: 'k', header: 'Loại', card: 'subtitle', cell: (r) => <Badge tone={KIND_TONE[r.kind]}>{KIND_LABEL[r.kind]}</Badge> },
    { key: 's', header: 'Trạng thái', card: 'aside', cell: (r) => <Badge tone={STATUS_TONE[r.status]}>{STATUS_LABEL[r.status]}</Badge> },
    { key: 'w', header: 'Thời gian', cell: (r) => <span>{formatDate(r.starts_at)} → {formatDate(r.ends_at)}{remainingText(r.ends_at) && <span className="block text-sm text-muted">{remainingText(r.ends_at)}</span>}</span> },
    { key: 'm', header: 'Chỉ số chính', cell: (r) => (
      <span className="block min-w-40">{r.metric}
        {r.progress != null && <span className="mt-1 block h-1.5 overflow-hidden rounded-full bg-line-soft" role="progressbar" aria-valuenow={r.progress} aria-valuemin={0} aria-valuemax={100}><i className="block h-full bg-brand-700" style={{ width: `${r.progress}%` }} /></span>}
      </span>
    ) },
  ]
  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4" data-testid="hub-kpis">
        <Kpi label="Đang chạy" value={counts.running} tone="text-emerald-800" />
        <Kpi label="Sắp chạy" value={counts.upcoming} />
        <Kpi label="Sắp hết hạn" value={rows.filter((r) => expiringSoon(r)).length} hint="còn ≤ 3 ngày" tone="text-amber-800" />
        <Kpi label="Đã kết thúc" value={counts.ended} />
      </div>
      <Card>
        <div className="mb-3 flex flex-wrap items-center gap-2" role="group" aria-label="Lọc theo trạng thái">
          {CHIPS.map((c) => (
            <button key={c.key} type="button" aria-pressed={chip === c.key} onClick={() => set('status', c.key === 'all' ? null : c.key)}
              className={`min-h-11 rounded-full border px-3 text-[15px] ${chip === c.key ? 'border-brand-700 bg-brand-50 font-semibold text-brand-800' : 'border-line bg-white text-ink-2'}`}>
              {c.label} <span className="text-muted">{counts[c.key]}</span>
            </button>
          ))}
        </div>
        <div className="mb-3 flex flex-wrap items-center gap-2" role="group" aria-label="Lọc theo loại">
          {(Object.keys(KIND_LABEL) as HubKind[]).map((k) => (
            <button key={k} type="button" aria-pressed={kind === k} onClick={() => set('kind', kind === k ? null : k)}
              className={`min-h-9 rounded-full border px-3 text-sm ${kind === k ? 'border-brand-700 bg-brand-50 font-semibold text-brand-800' : 'border-line bg-white text-ink-2'}`}>{KIND_LABEL[k]}</button>
          ))}
        </div>
        {failed > 0 && <p role="alert" className="mb-3 mt-0 text-red-800">Không tải được {failed} nhóm chiến dịch. <button type="button" className="underline" onClick={refetch}>Thử lại</button></p>}
        <DataTable
          label="Danh sách chiến dịch"
          rows={loading ? undefined : shown}
          columns={columns}
          rowKey={(r) => r.key}
          onRowClick={onOpen}
          loading={loading}
          empty={rows.length === 0 ? 'Chưa có chiến dịch nào. Bấm “Tạo chiến dịch” để bắt đầu.' : 'Không có chiến dịch khớp bộ lọc. Thử đổi trạng thái hoặc loại.'}
        />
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
  const open = (r: HubRow) => (r.href ? nav(r.href) : setTab(r.kind))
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
