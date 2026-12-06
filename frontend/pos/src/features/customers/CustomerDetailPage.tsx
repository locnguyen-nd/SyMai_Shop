import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatDateTime, formatVND } from '../../lib/format'
import { Badge, Card, CardHeader, ErrorState, PageHeader, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { cx } from '../../components/cx'
import { Modal } from '../pos/Modal'
import { StatusBadge } from '../orders/StatusBadge'
import type { Order } from '../orders/api'
import { useCustomer, type DebtEntry } from './api'
import { CustomerForm } from './CustomerForm'
import { DebtPaymentDialog } from './DebtPaymentDialog'
import { LoyaltyTab } from './LoyaltyTab'

type Tab = 'history' | 'debt' | 'loyalty'
const TABS: [Tab, string][] = [['history', 'Lịch sử mua'], ['debt', 'Sổ công nợ'], ['loyalty', 'Điểm & hạng']]
const ENTRY_LABEL: Record<DebtEntry['type'], string> = {
  OPENING: 'Nợ đầu kỳ', SALE_ON_CREDIT: 'Mua ghi nợ', PAYMENT: 'Thu nợ', RETURN: 'Trả hàng', ADJUST: 'Điều chỉnh',
}

function History({ id }: { id: number }) {
  const nav = useNavigate()
  const q = useQuery({ queryKey: ['history', id], queryFn: () => unwrap(api.GET('/customers/{id}/history', { params: { path: { id } } })) })
  const cols: Column<Order>[] = [
    { key: 'code', header: 'Mã đơn', card: 'title', cell: (o) => <b>{o.code}</b> },
    { key: 'at', header: 'Thời gian', card: 'subtitle', cell: (o) => formatDateTime(o.created_at) },
    { key: 'st', header: 'Trạng thái', card: 'aside', cell: (o) => <StatusBadge status={o.status} /> },
    { key: 'total', header: 'Tổng', align: 'right', cell: (o) => formatVND(o.total, true) },
  ]
  return <DataTable label="Lịch sử mua" rows={q.data?.items} columns={cols} rowKey={(o) => o.id ?? 0} loading={q.isLoading} error={q.error} onRowClick={(o) => nav(`/orders/${o.id}`)} empty="Chưa có đơn" />
}

function Ledger({ id }: { id: number }) {
  const q = useQuery({ queryKey: ['debt', id], queryFn: () => unwrap(api.GET('/customers/{id}/debt', { params: { path: { id } } })) })
  const cols: Column<DebtEntry>[] = [
    { key: 'type', header: 'Loại', card: 'title', cell: (e) => ENTRY_LABEL[e.type] },
    { key: 'at', header: 'Thời gian', card: 'subtitle', cell: (e) => formatDateTime(e.created_at) },
    { key: 'amt', header: 'Số tiền', align: 'right', card: 'aside', cell: (e) => <b className={e.amount < 0 ? 'text-emerald-700' : 'text-red-700'}>{e.amount > 0 ? '+' : ''}{formatVND(e.amount, true)}</b> },
    { key: 'ord', header: 'Đơn', cell: (e) => e.order_code ?? '—' },
  ]
  return <DataTable label="Sổ công nợ" rows={q.data?.entries as DebtEntry[] | undefined} columns={cols} rowKey={(e) => e.id} loading={q.isLoading} error={q.error} empty="Chưa có phát sinh công nợ" />
}

export function CustomerDetailPage() {
  const id = Number(useParams().id)
  const c = useCustomer(id)
  const [tab, setTab] = useState<Tab>('history')
  const [paying, setPaying] = useState(false)
  const [editing, setEditing] = useState(false)
  if (c.isLoading) return <Spinner />
  if (c.error || !c.data) return <ErrorState error={c.error ?? new Error('Không tìm thấy khách')} onRetry={() => void c.refetch()} />
  const cu = c.data
  const debt = cu.debt_balance ?? 0
  return (
    <div>
      <Link to="/customers" className="mb-2 inline-flex min-h-11 items-center text-brand-700 no-underline">← Khách hàng</Link>
      <PageHeader
        title={cu.name}
        subtitle={`${cu.code} · ${cu.phone}${cu.address ? ' · ' + cu.address : ''}`}
        actions={<><Button variant="secondary" onClick={() => setEditing(true)}>Sửa</Button>{debt > 0 && <Button onClick={() => setPaying(true)}>Thu nợ</Button>}</>}
      />
      <div className="mb-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
        <Card><div className="text-sm text-muted">Công nợ</div><b className={cx('text-xl', debt > 0 && 'text-red-700')} data-testid="debt-balance">{formatVND(debt, true)}</b></Card>
        <Card><div className="text-sm text-muted">Hạn mức nợ</div><b className="text-xl">{formatVND(cu.debt_limit, true)}</b></Card>
        <Card><div className="text-sm text-muted">Tổng đã mua</div><b className="text-xl">{formatVND(cu.total_spent, true)}</b></Card>
      </div>
      <div role="tablist" aria-label="Hồ sơ khách" className="-mx-4 mb-4 flex gap-2 overflow-x-auto px-4">
        {TABS.map(([k, l]) => (
          <button key={k} role="tab" type="button" aria-selected={tab === k} onClick={() => setTab(k)}
            className={cx('min-h-11 shrink-0 rounded-full border px-5 text-[15px] font-semibold', tab === k ? 'border-brand-700 bg-brand-700 text-white' : 'border-line bg-white text-ink-2')}>{l}</button>
        ))}
      </div>
      {tab === 'history' && <History id={id} />}
      {tab === 'debt' && <Card><CardHeader title="Sổ công nợ" actions={debt > 0 ? <Badge tone="danger">Đang nợ {formatVND(debt, true)}</Badge> : <Badge tone="success">Không nợ</Badge>} /><Ledger id={id} /></Card>}
      {tab === 'loyalty' && <LoyaltyTab customerId={id} />}
      <Modal open={paying} title="Thu nợ" onClose={() => setPaying(false)}>
        {paying && <DebtPaymentDialog customerId={id} balance={debt} onCancel={() => setPaying(false)} onDone={() => { setPaying(false); void c.refetch() }} />}
      </Modal>
      <Modal open={editing} title="Sửa khách hàng" onClose={() => setEditing(false)}>
        {editing && <CustomerForm customer={cu} onCancel={() => setEditing(false)} onDone={() => { setEditing(false); void c.refetch() }} />}
      </Modal>
    </div>
  )
}
