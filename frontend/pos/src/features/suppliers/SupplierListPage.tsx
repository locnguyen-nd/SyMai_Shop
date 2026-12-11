import { useState } from 'react'
import { useNavigate } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, PageHeader } from '../../components/Card'
import { DataTable, type Column } from '../../components/DataTable'
import { Pagination } from '../../components/Pagination'
import { usePager } from '../../lib/usePager'
import { TextField } from '../../components/Field'
import { formatVND } from '../../lib/format'
import { Button } from '../../components/Button'
import { call, errMsg } from '../admin/http'
import type { SupplierRow } from './types'
import { useConfirm } from '../../components/Confirm'

const columns: Column<SupplierRow>[] = [
  { key: 'name', header: 'Nhà cung cấp', cell: (r) => r.name, card: 'title' },
  { key: 'code', header: 'Mã', cell: (r) => r.code, card: 'subtitle' },
  { key: 'debt', header: 'Đang nợ', align: 'right', card: 'aside', cell: (r) => (r.debt_balance > 0 ? <b className="text-red-700">{formatVND(r.debt_balance, true)}</b> : <Badge tone="success">Hết nợ</Badge>) },
  { key: 'a1', header: 'Nợ 0–30 ngày', align: 'right', cell: (r) => formatVND(r.aging?.d0_30 ?? 0) },
  { key: 'a2', header: '31–60 ngày', align: 'right', cell: (r) => formatVND(r.aging?.d31_60 ?? 0) },
  { key: 'a3', header: 'Quá 60 ngày', align: 'right', cell: (r) => ((r.aging?.over_60 ?? 0) > 0 ? <b className="text-red-700">{formatVND(r.aging?.over_60)}</b> : '0') },
  { key: 'phone', header: 'Điện thoại', cell: (r) => r.phone ?? '—' },
]

export function SupplierListPage() {
  const confirm = useConfirm()
  const nav = useNavigate()
  const [q, setQ] = useState('')
  const [onlyDebt, setOnlyDebt] = useState(true)
  const pager = usePager(JSON.stringify([q.trim(), onlyDebt]))
  const list = useQuery({
    queryKey: ['suppliers', 'admin', q, onlyDebt, pager.cursor ?? '', pager.limit],
    queryFn: () => call<{ items: SupplierRow[]; next_cursor?: string | null }>('GET', `/suppliers?has_debt=${onlyDebt}&q=${encodeURIComponent(q)}&limit=${pager.limit}${pager.cursor ? `&cursor=${pager.cursor}` : ''}`),
  })
  const qc = useQueryClient()
  const del = useMutation({
    mutationFn: (r: SupplierRow) => call('DELETE', `/suppliers/${r.id}`),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['suppliers'] }),
  })
  const total = (list.data?.items ?? []).reduce((s, r) => s + r.debt_balance, 0)
  return (
    <div>
      <PageHeader title="Nhà cung cấp" subtitle={list.data ? `Tổng nợ: ${formatVND(total, true)}` : undefined} />
      <div className="mb-3 grid grid-cols-1 items-end gap-3 sm:grid-cols-[1fr_auto]">
        <TextField label="Tìm NCC" type="search" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Tên hoặc mã" />
        <label className="flex min-h-11 items-center gap-2 text-[15px]">
          <input type="checkbox" className="size-5" checked={onlyDebt} onChange={(e) => setOnlyDebt(e.target.checked)} />
          Chỉ NCC đang nợ
        </label>
      </div>
      {del.error && <p role="alert" className="mb-3 mt-0 text-red-800">{errMsg(del.error)}</p>}
      <DataTable
        label="Danh sách nhà cung cấp"
        rows={list.data?.items}
        columns={columns}
        actions={(r) => (
          <Button variant="ghost" loading={del.isPending && del.variables?.id === r.id} onClick={() => { void confirm({ title: `Xóa nhà cung cấp "${r.name}"?`, message: 'Phiếu nhập và công nợ cũ vẫn được giữ.', confirmLabel: 'Xóa', tone: 'danger' }).then((ok) => { if (ok) del.mutate(r) }) }}>Xóa</Button>
        )}
        rowKey={(r) => r.id}
        loading={list.isLoading}
        error={list.error}
        onRetry={() => void list.refetch()}
        onRowClick={(r) => nav(`/suppliers/${r.id}`)}
        empty="Không có nhà cung cấp phù hợp"
      />
      <Pagination pager={pager} count={list.data?.items.length ?? 0} nextCursor={list.data?.next_cursor} loading={list.isFetching} />
    </div>
  )
}
