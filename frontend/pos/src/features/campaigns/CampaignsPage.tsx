import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate } from 'react-router'
import type { Campaign, CampaignKind, CampaignStatus } from '@symai/api'
import { Badge, Card, PageHeader } from '../../components/Card'
import { DataTable, type Column } from '../../components/DataTable'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { formatDateTime, formatVND } from '../../lib/format'
import { Tabs } from '../admin/ui'
import { campaignApi, campaignKeys } from './api'
import { KIND_LABEL, STATUS_LABEL, STATUS_TONE } from './logic'

type Filter = 'ALL' | CampaignStatus
const TABS: { key: Filter; label: string }[] = [
  { key: 'ALL', label: 'Tất cả' }, { key: 'ACTIVE', label: 'Đang chạy' }, { key: 'DRAFT', label: 'Nháp' }, { key: 'PAUSED', label: 'Tạm dừng' }, { key: 'ENDED', label: 'Đã kết thúc' },
]
const KINDS: { key: 'ALL' | CampaignKind; label: string }[] = [{ key: 'ALL', label: 'Mọi loại' }, { key: 'WHEEL', label: 'Vòng quay' }, { key: 'NUMBER', label: 'Quay lấy số' }]

/** Danh sách chương trình A (vòng quay) và B (quay lấy số). OWNER tạo/sửa; STAFF xem và vào Trao giải. */
export function CampaignsPage() {
  const user = useAuth((s) => s.user)
  const nav = useNavigate()
  const canEdit = can(user, 'campaignsEdit')
  const [status, setStatus] = useState<Filter>('ALL')
  const [kind, setKind] = useState<'ALL' | CampaignKind>('ALL')
  const q = useQuery({ queryKey: campaignKeys.all, queryFn: () => campaignApi.list() })
  const rows = (q.data?.items ?? []).filter((c) => (status === 'ALL' || c.status === status) && (kind === 'ALL' || c.kind === kind))

  const columns: Column<Campaign>[] = [
    { key: 'n', header: 'Chương trình', card: 'title', cell: (r) => r.name },
    { key: 's', header: 'Trạng thái', card: 'aside', cell: (r) => <Badge tone={STATUS_TONE[r.status]}>{STATUS_LABEL[r.status]}</Badge> },
    { key: 'k', header: 'Loại', card: 'subtitle', cell: (r) => KIND_LABEL[r.kind] },
    { key: 'w', header: 'Thời gian', cell: (r) => `${formatDateTime(r.starts_at)} → ${formatDateTime(r.ends_at)}` },
    {
      key: 'x', header: 'Ngân sách / dải số', align: 'right',
      cell: (r) => (r.kind === 'WHEEL' ? `${formatVND(r.spent_budget, true)} / ${formatVND(r.total_budget, true)}` : `${r.number_min ?? '?'}–${r.number_max ?? '?'}`),
    },
  ]

  return (
    <>
      <PageHeader
        title="Vòng quay & Quay số"
        subtitle="Chương trình khuyến mại may rủi: vòng quay cho khách có đơn mới, quay lấy số công bố tại shop"
        actions={
          <>
            <Link to="/campaigns/award" className="inline-flex min-h-11 items-center rounded-[10px] border border-line bg-white px-4 font-semibold text-ink-2 hover:bg-brand-50">Trao giải</Link>
            {canEdit && <Link to="/campaigns/new" className="inline-flex min-h-11 items-center rounded-[10px] bg-brand-700 px-4 font-semibold text-white hover:bg-brand-800">Tạo chương trình</Link>}
          </>
        }
      />
      <Card>
        <Tabs tabs={TABS} value={status} onChange={setStatus} label="Lọc theo trạng thái" />
        <div className="mb-3 flex flex-wrap gap-2" role="group" aria-label="Lọc theo loại">
          {KINDS.map((k) => (
            <button key={k.key} type="button" aria-pressed={kind === k.key} onClick={() => setKind(k.key)} className={`min-h-11 rounded-full border px-4 text-sm ${kind === k.key ? 'border-brand-700 bg-brand-700 font-semibold text-white' : 'border-line bg-white text-ink-2'}`}>
              {k.label}
            </button>
          ))}
        </div>
        <DataTable
          label="Chương trình"
          rows={q.data ? rows : undefined}
          columns={columns}
          rowKey={(r) => r.id}
          loading={q.isLoading}
          error={q.error}
          onRetry={() => void q.refetch()}
          onRowClick={(r) => nav(`/campaigns/${r.id}`)}
          empty="Chưa có chương trình nào phù hợp"
        />
      </Card>
    </>
  )
}
