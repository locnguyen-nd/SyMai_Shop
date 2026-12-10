import { useDeferredValue, useState } from 'react'
import { useNavigate } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatVND } from '../../lib/format'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { TextField } from '../../components/Field'
import { Pagination } from '../../components/Pagination'
import { usePager } from '../../lib/usePager'
import { Modal } from '../pos/Modal'
import { useAuth } from '../../auth/store'
import { call, errMsg } from '../admin/http'
import { custKeys, type Customer } from './api'
import { CustomerForm } from './CustomerForm'
import { useConfirm } from '../../components/Confirm'

export function CustomerListPage() {
  const confirm = useConfirm()
  const nav = useNavigate()
  const [text, setText] = useState('')
  const [debtOnly, setDebtOnly] = useState(false)
  const [adding, setAdding] = useState(false)
  const dq = useDeferredValue(text.trim())
  const isOwner = useAuth((s) => s.user?.role === 'OWNER')
  const qc = useQueryClient()
  const del = useMutation({
    mutationFn: (c: Customer) => call('DELETE', `/customers/${c.id}`),
    onSuccess: () => void qc.invalidateQueries({ queryKey: custKeys.all }),
  })
  const pager = usePager(JSON.stringify([dq, debtOnly]))
  const q = useQuery({
    queryKey: [...custKeys.all, 'list', dq, debtOnly, pager.cursor ?? '', pager.limit],
    queryFn: () => unwrap(api.GET('/customers', { params: { query: { q: dq || undefined, has_debt: debtOnly || undefined, cursor: pager.cursor, limit: pager.limit } } })),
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
      {del.error && <p role="alert" className="mb-3 mt-0 text-red-800">{errMsg(del.error)}</p>}
      <DataTable
        label="Danh sách khách hàng" rows={q.data?.items} columns={cols} rowKey={(c) => c.id ?? 0}
        actions={isOwner ? (c) => (
          <Button variant="ghost" loading={del.isPending && del.variables?.id === c.id} onClick={() => { void confirm({ title: `Xóa khách "${c.name}"?`, message: 'Lịch sử mua hàng vẫn được giữ.', confirmLabel: 'Xóa', tone: 'danger' }).then((ok) => { if (ok) del.mutate(c) }) }}>Xóa</Button>
        ) : undefined}
        loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} onRowClick={(c) => nav(`/customers/${c.id}`)}
        empty="Không có khách phù hợp"
      />
      <Pagination pager={pager} count={q.data?.items?.length ?? 0} nextCursor={q.data?.next_cursor} loading={q.isFetching} />
      <Modal open={adding} title="Thêm khách hàng" onClose={() => setAdding(false)}>
        {adding && <CustomerForm onCancel={() => setAdding(false)} onDone={(c) => { setAdding(false); nav(`/customers/${c.id}`) }} />}
      </Modal>
    </div>
  )
}
