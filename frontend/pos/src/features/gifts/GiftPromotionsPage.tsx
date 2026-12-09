import { useState } from 'react'
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import type { GiftPromotion } from '@symai/api'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { TextField } from '../../components/Field'
import { formatDateTime, formatVND } from '../../lib/format'
import { Notice, Tabs } from '../admin/ui'
import { Modal } from '../pos/Modal'
import { giftApi, giftKeys, useUnitChoices } from './api'
import { GiftPromotionForm } from './GiftPromotionForm'
import { STATUS_LABEL, WARNING_TEXT, emptyDraft, promoStatus, quotaText, summaryOf, toDraft, toInput, type Draft, type PromoStatus } from './logic'

type Filter = 'ALL' | PromoStatus
const TABS: { key: Filter; label: string }[] = [
  { key: 'ALL', label: 'Tất cả' },
  { key: 'ACTIVE', label: 'Đang chạy' },
  { key: 'SCHEDULED', label: 'Sắp diễn ra' },
  { key: 'PAUSED', label: 'Tạm dừng' },
  { key: 'ENDED', label: 'Đã kết thúc' },
]
const TONE = { ACTIVE: 'success', SCHEDULED: 'brand', PAUSED: 'warning', ENDED: 'neutral' } as const

function StatsBox({ id }: { id: number }) {
  const q = useQuery({ queryKey: giftKeys.stats(id), queryFn: () => giftApi.stats(id), staleTime: 15_000 })
  if (q.isLoading) return <p className="m-0 text-sm text-muted">Đang tải thống kê…</p>
  if (!q.data) return null
  return (
    <dl data-testid="gift-stats" className="m-0 grid grid-cols-3 gap-3 rounded-card bg-surface p-3 text-center">
      <div><dd className="m-0 text-xl font-bold">{q.data.gift_given}</dd><dt className="text-sm text-muted">Quà đã tặng</dt></div>
      <div><dd className="m-0 text-xl font-bold">{formatVND(q.data.cost_vnd, true)}</dd><dt className="text-sm text-muted">Chi phí (giá vốn)</dt></div>
      <div><dd className="m-0 text-xl font-bold">{q.data.orders_count}</dd><dt className="text-sm text-muted">Đơn có quà</dt></div>
    </dl>
  )
}

/** Quản lý khuyến mãi tặng quà khi mua (chương trình C): danh sách, tạo/sửa, tạm dừng/tiếp tục, thống kê. */
export function GiftPromotionsPage() {
  const qc = useQueryClient()
  const [filter, setFilter] = useState<Filter>('ALL')
  const [search, setSearch] = useState('')
  const [editing, setEditing] = useState<{ draft: Draft; saved?: GiftPromotion } | null>(null)
  const [notice, setNotice] = useState<{ tone: 'ok' | 'error'; text: string }>()
  const choices = useUnitChoices()
  const list = useQuery({ queryKey: giftKeys.all, queryFn: () => giftApi.list({ limit: 200 }) })
  const rows = (list.data?.items ?? []).filter((p) => (filter === 'ALL' || promoStatus(p) === filter) && (!search.trim() || p.name.toLowerCase().includes(search.trim().toLowerCase())))

  // Thống kê tổng hợp: gọi /stats từng KM đang hiển thị (số KM ít).
  const stats = useQueries({ queries: (list.data?.items ?? []).map((p) => ({ queryKey: giftKeys.stats(p.id), queryFn: () => giftApi.stats(p.id), staleTime: 15_000 })) })
  const totalGiven = stats.reduce((n, s) => n + (s.data?.gift_given ?? 0), 0)
  const totalCost = stats.reduce((n, s) => n + (s.data?.cost_vnd ?? 0), 0)

  const refresh = () => void qc.invalidateQueries({ queryKey: giftKeys.all })
  const save = useMutation({
    mutationFn: (d: Draft) => (d.id ? giftApi.update(d.id, toInput(d)) : giftApi.create(toInput(d))),
    onSuccess: (saved) => {
      refresh()
      if (saved.warnings?.length) {
        setEditing((e) => (e ? { ...e, saved } : e))
        setNotice({ tone: 'ok', text: 'Đã lưu. Có cảnh báo, xem trong biểu mẫu.' })
      } else {
        setEditing(null)
        setNotice({ tone: 'ok', text: 'Đã lưu khuyến mãi tặng quà' })
      }
    },
  })
  const toggle = useMutation({
    mutationFn: (p: GiftPromotion) => (p.is_active ? giftApi.pause(p.id) : giftApi.resume(p.id)),
    onSuccess: (p) => {
      refresh()
      setNotice({ tone: 'ok', text: p.is_active ? `Đã tiếp tục "${p.name}"` : `Đã tạm dừng "${p.name}"` })
    },
    onError: (e) => setNotice({ tone: 'error', text: e instanceof Error ? e.message : 'Không đổi được trạng thái' }),
  })
  const del = useMutation({
    mutationFn: (id: number) => giftApi.remove(id),
    onSuccess: () => {
      refresh()
      setEditing(null)
      setNotice({ tone: 'ok', text: 'Đã xóa chương trình' })
    },
    onError: (e) => setNotice({ tone: 'error', text: e instanceof Error ? e.message : 'Không xóa được (PROMOTION_IN_USE: chỉ tạm dừng)' }),
  })

  const columns: Column<GiftPromotion>[] = [
    { key: 'n', header: 'Chương trình', card: 'title', cell: (r) => r.name },
    { key: 's', header: 'Trạng thái', card: 'aside', cell: (r) => <Badge tone={TONE[promoStatus(r)]}>{STATUS_LABEL[promoStatus(r)]}</Badge> },
    { key: 'sum', header: 'Nội dung', card: 'subtitle', cell: (r) => summaryOf(r) },
    { key: 'c', header: 'Kênh', cell: (r) => r.channels.map((c) => (c === 'WEB' ? 'Web' : 'POS')).join(' + ') },
    { key: 'w', header: 'Thời gian', cell: (r) => `${formatDateTime(r.starts_at)} → ${formatDateTime(r.ends_at)}` },
    { key: 'q', header: 'Đã tặng / quota', align: 'right', cell: (r) => quotaText(r) },
    {
      key: 'warn',
      header: 'Cảnh báo',
      cell: (r) => (r.warnings?.length ? <span title={r.warnings.map((w) => WARNING_TEXT[w] ?? w).join(' ')}><Badge tone="warning">Quà &gt; 50%</Badge></span> : '—'),
    },
  ]

  return (
    <>
      <PageHeader
        title="Khuyến mãi tặng quà"
        subtitle="Mua sản phẩm hoặc đủ giá trị đơn thì tự tặng quà ở web và POS"
        actions={<Button onClick={() => { save.reset(); setEditing({ draft: emptyDraft() }) }}>Thêm khuyến mãi</Button>}
      />
      <div className="mb-4 grid grid-cols-2 gap-3 md:grid-cols-3" data-testid="gift-totals">
        <Card className="!p-3"><div className="text-sm text-muted">Quà đã tặng (tất cả KM)</div><b className="text-2xl">{totalGiven}</b></Card>
        <Card className="!p-3"><div className="text-sm text-muted">Chi phí quà (giá vốn)</div><b className="text-2xl">{formatVND(totalCost, true)}</b></Card>
      </div>
      {notice && <div className="mb-3"><Notice tone={notice.tone}>{notice.text}</Notice></div>}
      <Card>
        <Tabs tabs={TABS} value={filter} onChange={setFilter} label="Lọc theo trạng thái" />
        <div className="mb-3 max-w-sm"><TextField label="Tìm theo tên" value={search} onChange={(e) => setSearch(e.target.value)} /></div>
        <DataTable
          label="Khuyến mãi tặng quà"
          rows={list.data ? rows : undefined}
          columns={columns}
          rowKey={(r) => r.id}
          loading={list.isLoading}
          error={list.error}
          onRetry={() => void list.refetch()}
          onRowClick={(r) => { save.reset(); setEditing({ draft: toDraft(r), saved: r }) }}
          empty="Chưa có chương trình nào phù hợp"
          actions={(r) =>
            promoStatus(r) === 'ENDED' ? null : (
              <Button variant="secondary" loading={toggle.isPending && toggle.variables?.id === r.id} onClick={() => toggle.mutate(r)}>
                {r.is_active ? 'Tạm dừng' : 'Tiếp tục'}
              </Button>
            )
          }
        />
      </Card>
      <Modal open={editing !== null} title="Khuyến mãi tặng quà" onClose={() => setEditing(null)} wide>
        {editing && (
          <GiftPromotionForm
            key={editing.draft.id ?? 'new'}
            initial={editing.draft}
            choices={choices.data ?? []}
            saving={save.isPending}
            error={save.error}
            serverWarnings={editing.saved?.warnings}
            onSave={(d) => save.mutate(d)}
            onCancel={() => setEditing(null)}
            stats={editing.draft.id ? <><StatsBox id={editing.draft.id} /><div><Button variant="danger" loading={del.isPending} onClick={() => del.mutate(editing.draft.id!)}>Xóa chương trình</Button></div></> : undefined}
          />
        )}
      </Modal>
    </>
  )
}
