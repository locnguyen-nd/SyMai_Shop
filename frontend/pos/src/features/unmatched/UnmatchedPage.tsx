import { useDeferredValue, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { formatDateTime, formatVND } from '../../lib/format'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { TextField } from '../../components/Field'
import { cx } from '../../components/cx'
import { Modal } from '../pos/Modal'
import { orderKeys } from '../orders/api'
import { unmatchedKey, useUnmatched } from './api'

type Txn = Schemas['BankTransaction']
type Mode = 'order' | 'customer'

function AssignDialog({ txn, onClose }: { txn: Txn; onClose: () => void }) {
  const qc = useQueryClient()
  const [mode, setMode] = useState<Mode>('order')
  const [text, setText] = useState('')
  const dq = useDeferredValue(text.trim())
  const [pick, setPick] = useState<number | null>(null)
  const [error, setError] = useState<string | null>(null)

  const orders = useQuery({
    queryKey: ['assign-orders', dq],
    enabled: mode === 'order',
    queryFn: () => unwrap(api.GET('/orders', { params: { query: { q: dq || undefined, limit: 20 } } })),
  })
  const custs = useQuery({
    queryKey: ['assign-customers', dq],
    enabled: mode === 'customer',
    queryFn: () => unwrap(api.GET('/customers', { params: { query: { q: dq || undefined, has_debt: true } } })),
  })

  const assign = useMutation({
    mutationFn: () =>
      unwrap(api.POST('/bank-transactions/{id}/assign', { params: { path: { id: txn.id! } }, body: mode === 'order' ? { order_id: pick! } : { customer_id: pick! } })),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: unmatchedKey })
      void qc.invalidateQueries({ queryKey: orderKeys.all })
      void qc.invalidateQueries({ queryKey: ['customers'] })
      onClose()
    },
    onError: (e) => {
      if (e instanceof ApiError && e.status === 409) {
        setError('Giao dịch này đã được gán trước đó (có thể do máy khác). Danh sách đã được làm mới.')
        void qc.invalidateQueries({ queryKey: unmatchedKey })
      } else setError(e instanceof Error ? e.message : 'Không gán được')
    },
  })

  const rows =
    mode === 'order'
      ? (orders.data?.items ?? []).filter((o) => o.status !== 'CANCELLED').map((o) => ({
          id: o.id!, title: o.code ?? '', sub: `${o.customer?.name ?? 'Khách lẻ'} · còn thiếu ${formatVND(Math.max((o.total ?? 0) - (o.paid_amount ?? 0), 0), true)}`,
        }))
      : (custs.data?.items ?? []).map((c) => ({ id: c.id!, title: c.name ?? '', sub: `${c.phone} · nợ ${formatVND(c.debt_balance, true)}` }))

  return (
    <div className="flex flex-col gap-3">
      <h2 className="m-0 text-xl font-bold">Gán giao dịch {formatVND(txn.amount, true)}</h2>
      <p className="m-0 text-ink-2">Nội dung CK: <b>{txn.content}</b></p>
      <div role="tablist" aria-label="Gán vào" className="flex gap-2">
        {([['order', 'Vào đơn hàng'], ['customer', 'Trừ nợ khách']] as const).map(([k, l]) => (
          <button
            key={k} role="tab" type="button" aria-selected={mode === k}
            onClick={() => { setMode(k); setPick(null); setError(null) }}
            className={cx('min-h-11 flex-1 rounded-full border px-3 font-semibold', mode === k ? 'border-brand-700 bg-brand-700 text-white' : 'border-line bg-white')}
          >{l}</button>
        ))}
      </div>
      <TextField label={mode === 'order' ? 'Tìm đơn' : 'Tìm khách'} placeholder={mode === 'order' ? 'Mã đơn / SĐT / tên' : 'Tên / SĐT'} value={text} onChange={(e) => setText(e.target.value)} />
      <ul className="m-0 flex max-h-64 list-none flex-col gap-2 overflow-y-auto p-0" aria-label="Kết quả">
        {rows.length === 0 && <li className="p-3 text-center text-muted">Không có kết quả</li>}
        {rows.map((r) => (
          <li key={r.id}>
            <button
              type="button" aria-pressed={pick === r.id} onClick={() => setPick(r.id)}
              className={cx('block min-h-11 w-full rounded-card border p-3 text-left', pick === r.id ? 'border-brand-700 bg-brand-50' : 'border-line bg-white')}
            >
              <b className="block">{r.title}</b><span className="text-sm text-ink-2">{r.sub}</span>
            </button>
          </li>
        ))}
      </ul>
      {error && <p role="alert" className="m-0 rounded-card bg-red-50 p-3 text-red-900">{error}</p>}
      <div className="flex gap-3">
        <Button variant="secondary" size="lg" className="flex-1" onClick={onClose}>Đóng</Button>
        <Button size="lg" className="flex-[2]" disabled={pick == null} loading={assign.isPending} onClick={() => assign.mutate()}>Xác nhận gán</Button>
      </div>
    </div>
  )
}

/** F-05b: hàng đợi giao dịch ngân hàng chưa khớp đơn → thu ngân gán tay (O-02). */
export function UnmatchedPage() {
  const q = useUnmatched()
  const [sel, setSel] = useState<Txn | null>(null)
  const cols: Column<Txn>[] = [
    { key: 'amount', header: 'Số tiền', align: 'right', card: 'title', cell: (t) => <b>{formatVND(t.amount, true)}</b> },
    { key: 'content', header: 'Nội dung CK', card: 'subtitle', cell: (t) => t.content },
    { key: 'prov', header: 'Cổng', card: 'aside', cell: (t) => <Badge>{t.provider}</Badge> },
    { key: 'time', header: 'Thời gian', cell: (t) => formatDateTime(t.txn_time) },
  ]
  return (
    <div>
      <PageHeader title="CK chưa gán" subtitle={q.data ? `${q.data.length} giao dịch chờ gán` : undefined} />
      <Card className="p-0 md:p-0">
        <div className="p-3 md:p-4">
          <DataTable
            label="Giao dịch chưa gán" rows={q.data} columns={cols} rowKey={(t) => t.id ?? 0}
            loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()}
            empty="Không còn giao dịch nào chờ gán."
            actions={(t) => <Button onClick={() => setSel(t)}>Gán</Button>}
          />
        </div>
      </Card>
      <Modal open={!!sel} title="Gán giao dịch" onClose={() => setSel(null)}>
        {sel && <AssignDialog key={sel.id} txn={sel} onClose={() => setSel(null)} />}
      </Modal>
    </div>
  )
}
