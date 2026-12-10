import { useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatDateTime, formatVND } from '../../lib/format'
import { Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { Pagination } from '../../components/Pagination'
import { usePager } from '../../lib/usePager'
import { SelectField, TextField } from '../../components/Field'
import { cx } from '../../components/cx'
import { orderKeys, type Order, useNewWebOrderCount } from './api'
import { Kanban } from './Kanban'
import { CHANNEL_LABEL, PAYMENT_LABEL, STATUS_LABEL, type OrderStatus } from './logic'
import { StatusBadge } from './StatusBadge'
import { useConfirm } from '../../components/Confirm'

const COLS: Column<Order>[] = [
  { key: 'code', header: 'Mã đơn', card: 'title', cell: (o) => <b>{o.code}</b> },
  { key: 'cust', header: 'Khách', card: 'subtitle', cell: (o) => `${o.customer?.name ?? 'Khách lẻ'}${o.customer?.phone ? ' · ' + o.customer.phone : ''}` },
  { key: 'status', header: 'Trạng thái', card: 'aside', cell: (o) => <StatusBadge status={o.status} /> },
  { key: 'ch', header: 'Kênh', cell: (o) => (o.channel ? CHANNEL_LABEL[o.channel] : '') },
  { key: 'pay', header: 'Thanh toán', cell: (o) => (o.payment_status ? PAYMENT_LABEL[o.payment_status] : '') },
  { key: 'total', header: 'Tổng', align: 'right', cell: (o) => formatVND(o.total, true) },
  { key: 'at', header: 'Thời gian', cell: (o) => formatDateTime(o.created_at) },
]

function AllOrders() {
  const nav = useNavigate()
  const [channel, setChannel] = useState('')
  const [status, setStatus] = useState('')
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const [text, setText] = useState('')
  const pager = usePager(JSON.stringify([channel, status, from, to, text.trim()]))
  const q = useQuery({
    queryKey: [...orderKeys.all, 'list', channel, status, from, to, text, pager.cursor, pager.limit],
    queryFn: () =>
      unwrap(
        api.GET('/orders', {
          params: {
            query: {
              channel: (channel || undefined) as 'POS' | 'WEB' | undefined,
              status: (status || undefined) as OrderStatus | undefined,
              from: from || undefined, to: to || undefined, q: text.trim() || undefined, cursor: pager.cursor, limit: pager.limit,
            },
          },
        }),
      ),
  })
  return (
    <div className="flex flex-col gap-4">
      <Card>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
          <TextField label="Tìm" placeholder="Mã đơn / SĐT / tên" value={text} onChange={(e) => setText(e.target.value)} />
          <SelectField label="Kênh" value={channel} onChange={(e) => setChannel(e.target.value)}>
            <option value="">Tất cả</option>
            <option value="POS">Tại quầy</option>
            <option value="WEB">Web</option>
          </SelectField>
          <SelectField label="Trạng thái" value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="">Tất cả</option>
            {Object.entries(STATUS_LABEL).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
          </SelectField>
          <TextField label="Từ ngày" type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
          <TextField label="Đến ngày" type="date" value={to} onChange={(e) => setTo(e.target.value)} />
        </div>
      </Card>
      <DataTable
        label="Danh sách đơn hàng"
        rows={q.data?.items}
        columns={COLS}
        rowKey={(o) => o.id ?? 0}
        loading={q.isLoading}
        error={q.error}
        onRetry={() => void q.refetch()}
        onRowClick={(o) => nav(`/orders/${o.id}`)}
        empty="Không có đơn phù hợp"
      />
      <Pagination pager={pager} count={q.data?.items?.length ?? 0} nextCursor={q.data?.next_cursor} loading={q.isFetching} />
    </div>
  )
}

function ConfirmAll({ count }: { count: number }) {
  const confirm = useConfirm()
  const qc = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState<string | null>(null)
  async function run() {
    if (!(await confirm({ title: `Xác nhận ${count} đơn web mới?`, confirmLabel: 'Xác nhận hết' }))) return
    setBusy(true)
    setMsg(null)
    let ok = 0
    let fail = 0
    try {
      const r = await unwrap(api.GET('/orders', { params: { query: { channel: 'WEB', status: 'NEW', limit: 200 } } }))
      for (const o of r.items ?? []) {
        try {
          await unwrap(api.POST('/orders/{id}/transition', {
            params: { path: { id: o.id as number }, header: { 'If-Match': o.updated_at } as never },
            body: { to: 'CONFIRMED', notify_customer: true },
          }))
          ok++
        } catch { fail++ }
      }
    } catch { fail++ }
    setBusy(false)
    setMsg(`Đã xác nhận ${ok} đơn${fail ? `, ${fail} đơn lỗi (thiếu hàng hoặc vừa đổi)` : ''}`)
    void qc.invalidateQueries({ queryKey: orderKeys.all })
  }
  return (
    <div className="flex items-center gap-3">
      <Button loading={busy} disabled={count === 0} onClick={() => void run()}>Xác nhận tất cả ({count})</Button>
      {msg && <span role="status" className="text-sm text-ink-2">{msg}</span>}
    </div>
  )
}

export function OrdersPage() {
  const [sp, setSp] = useSearchParams()
  const tab = sp.get('tab') === 'all' ? 'all' : 'web'
  const count = useNewWebOrderCount()
  return (
    <div>
      <PageHeader title="Đơn hàng" subtitle={count.data ? `${count.data} đơn web mới chờ xác nhận` : 'Không có đơn web mới'} actions={tab === 'web' ? <ConfirmAll count={count.data ?? 0} /> : undefined} />
      <div role="tablist" aria-label="Chế độ xem" className="mb-4 flex gap-2">
        {([['web', 'Đơn web'], ['all', 'Tất cả']] as const).map(([k, label]) => (
          <button
            key={k}
            role="tab"
            type="button"
            aria-selected={tab === k}
            onClick={() => setSp(k === 'web' ? {} : { tab: k })}
            className={cx(
              'min-h-11 rounded-full border px-5 text-[15px] font-semibold',
              tab === k ? 'border-brand-700 bg-brand-700 text-white' : 'border-line bg-white text-ink-2',
            )}
          >
            {label}
          </button>
        ))}
      </div>
      {tab === 'web' ? <Kanban /> : <AllOrders />}
    </div>
  )
}
