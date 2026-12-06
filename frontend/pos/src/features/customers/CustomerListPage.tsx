import { useDeferredValue, useState } from 'react'
import { useNavigate } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatVND } from '../../lib/format'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { TextField } from '../../components/Field'
import { Modal } from '../pos/Modal'
import { custKeys, type Customer } from './api'
import { CustomerForm } from './CustomerForm'

export function CustomerListPage() {
  const nav = useNavigate()
  const [text, setText] = useState('')
  const [debtOnly, setDebtOnly] = useState(false)
  const [adding, setAdding] = useState(false)
  const dq = useDeferredValue(text.trim())
  const q = useQuery({
    queryKey: [...custKeys.all, 'list', dq, debtOnly],
    queryFn: () => unwrap(api.GET('/customers', { params: { query: { q: dq || undefined, has_debt: debtOnly || undefined } } })),
  })
  const cols: Column<Customer>[] = [
    { key: 'name', header: 'Khách', card: 'title', cell: (c) => <b>{c.name}</b> },
    { key: 'phone', header: 'SĐT', card: 'subtitle', cell: (c) => c.phone },
    {
      key: 'debt', header: 'Công nợ', align: 'right', card: 'aside',
      cell: (c) => ((c.debt_balance ?? 0) > 0 ? <Badge tone="danger">Nợ {formatVND(c.debt_balance, true)}</Badge> : <span className="text-muted">Không nợ</span>),
    },
    { key: 'limit', header: 'Hạn mức', align: 'right', cell: (c) => formatVND(c.debt_limit, true) },
    { key: 'spent', header: 'Tổng mua', align: 'right', cell: (c) => formatVND(c.total_spent, true) },
    { key: 'code', header: 'Mã', cell: (c) => c.code },
  ]
  return (
    <div>
      <PageHeader title="Khách hàng & công nợ" actions={<Button onClick={() => setAdding(true)}>+ Thêm khách</Button>} />
      <Card className="mb-4">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <div className="flex-1"><TextField label="Tìm khách" type="search" placeholder="Tên / SĐT / mã" value={text} onChange={(e) => setText(e.target.value)} /></div>
          <label className="flex min-h-11 items-center gap-2 text-[15px]">
            <input type="checkbox" className="size-5" checked={debtOnly} onChange={(e) => setDebtOnly(e.target.checked)} />
            Chỉ khách đang nợ
          </label>
        </div>
      </Card>
      <DataTable
        label="Danh sách khách hàng" rows={q.data?.items} columns={cols} rowKey={(c) => c.id ?? 0}
        loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} onRowClick={(c) => nav(`/customers/${c.id}`)}
        empty="Không có khách phù hợp"
      />
      <Modal open={adding} title="Thêm khách hàng" onClose={() => setAdding(false)}>
        {adding && <CustomerForm onCancel={() => setAdding(false)} onDone={(c) => { setAdding(false); nav(`/customers/${c.id}`) }} />}
      </Modal>
    </div>
  )
}
