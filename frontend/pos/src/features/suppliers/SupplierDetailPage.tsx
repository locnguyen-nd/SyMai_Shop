import { useRef, useState } from 'react'
import { Link, useParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, Card, CardHeader, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatDateTime, formatVND } from '../../lib/format'
import { Modal } from '../pos/Modal'
import { call, errMsg } from '../admin/http'
import { isMissingEndpoint } from '../../lib/apiState'
import { Notice, toNum } from '../admin/ui'
import { createKeyHolder } from '../receipts/idempotency'
import { ENTRY_LABEL, type DebtDetail, type SupplierRow, type LedgerEntry } from './types'

interface BatchRow {
  id: number
  product_name: string
  batch_code: string
  expiry_date: string | null
  qty_on_hand: number
  unit_cost?: number
}

const cols: Column<LedgerEntry>[] = [
  { key: 'at', header: 'Thời gian', cell: (e) => formatDateTime(e.created_at), card: 'subtitle' },
  { key: 'type', header: 'Loại', cell: (e) => ENTRY_LABEL[e.type], card: 'title' },
  { key: 'ref', header: 'Chứng từ', cell: (e) => e.ref_code ?? '—' },
  { key: 'amt', header: 'Phát sinh', align: 'right', card: 'aside', cell: (e) => <b className={e.amount > 0 ? 'text-red-700' : 'text-emerald-700'}>{e.amount > 0 ? '+' : ''}{formatVND(e.amount)}</b> },
]

export function SupplierDetailPage() {
  const id = Number(useParams().id)
  const qc = useQueryClient()
  const [mode, setMode] = useState<'pay' | 'return' | null>(null)
  const [msg, setMsg] = useState<string>()
  const q = useQuery({ queryKey: ['supplier-debt', id], queryFn: () => call<DebtDetail>('GET', `/suppliers/${id}/debt`) })
  // Response /suppliers/{id}/debt không kèm thông tin NCC → lấy từ danh sách.
  const info = useQuery({
    queryKey: ['suppliers', 'info'],
    queryFn: () => call<{ items: SupplierRow[] } | SupplierRow[]>('GET', '/suppliers').then((r) => (Array.isArray(r) ? r : r.items)),
  })
  const sup = info.data?.find((x) => x.id === id) ?? q.data?.supplier
  const d = q.data
  const done = (text: string) => {
    setMode(null)
    setMsg(text)
    void qc.invalidateQueries({ queryKey: ['supplier-debt', id] })
    void qc.invalidateQueries({ queryKey: ['suppliers'] })
    void qc.invalidateQueries({ queryKey: ['inventory'] })
  }
  return (
    <div>
      <Link to="/suppliers" className="mb-2 inline-flex min-h-11 items-center text-brand-700 no-underline">← Nhà cung cấp</Link>
      <PageHeader
        title={sup?.name ?? 'Nhà cung cấp'}
        subtitle={sup ? `${sup.code}${sup.phone ? ' · ' + sup.phone : ''}` : undefined}
        actions={d && <>
          <Button variant="secondary" onClick={() => setMode('return')}>Trả hàng NCC</Button>
          <Button onClick={() => setMode('pay')} disabled={d.balance <= 0}>Trả nợ</Button>
        </>}
      />
      {msg && <div className="mb-3"><Notice tone="ok">{msg}</Notice></div>}
      <div className="mb-4 grid grid-cols-2 gap-3 md:grid-cols-4">
        <Card><p className="m-0 text-sm text-muted">Đang nợ</p><p className="m-0 text-xl font-bold" data-testid="supplier-balance">{d ? formatVND(d.balance, true) : '…'}</p></Card>
        <Card><p className="m-0 text-sm text-muted">0–30 ngày</p><p className="m-0 text-lg font-semibold">{formatVND(d?.aging.d0_30)}</p></Card>
        <Card><p className="m-0 text-sm text-muted">31–60 ngày</p><p className="m-0 text-lg font-semibold">{formatVND(d?.aging.d31_60)}</p></Card>
        <Card><p className="m-0 text-sm text-muted">Quá 60 ngày</p><p className="m-0 text-lg font-semibold">{d && d.aging.over_60 > 0 ? <Badge tone="danger">{formatVND(d.aging.over_60)}</Badge> : '0'}</p></Card>
      </div>
      <Card>
        <CardHeader title="Sổ công nợ" />
        <DataTable label="Sổ công nợ NCC" rows={d?.entries} columns={cols} rowKey={(e) => `${e.created_at}${e.ref_code}${e.type}`} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty="Chưa có phát sinh" />
      </Card>
      {d && <PayDialog open={mode === 'pay'} id={id} balance={d.balance} onClose={() => setMode(null)} onDone={done} />}
      <ReturnDialog open={mode === 'return'} id={id} onClose={() => setMode(null)} onDone={done} />
    </div>
  )
}

function PayDialog({ open, id, balance, onClose, onDone }: { open: boolean; id: number; balance: number; onClose: () => void; onDone: (m: string) => void }) {
  const [amount, setAmount] = useState('')
  const [method, setMethod] = useState('CASH')
  const [note, setNote] = useState('')
  const keys = useRef(createKeyHolder())
  const m = useMutation({
    mutationFn: () => {
      const body = { method, amount: toNum(amount), note }
      return call('POST', `/suppliers/${id}/payments`, { body, idempotencyKey: keys.current.keyFor(body) })
    },
    onSuccess: () => {
      keys.current.reset()
      onDone(`Đã ghi nhận trả nợ ${formatVND(toNum(amount), true)}`)
      setAmount('')
    },
  })
  const n = toNum(amount)
  const bad = n < 1 ? 'Nhập số tiền' : n > balance ? `Vượt công nợ (${formatVND(balance)})` : undefined
  return (
    <Modal open={open} title="Trả nợ NCC" onClose={onClose}>
      <form className="flex flex-col gap-3 p-4" onSubmit={(e) => { e.preventDefault(); if (!bad) m.mutate() }}>
        <FormGrid>
          <TextField label="Số tiền (VND)" inputMode="numeric" required value={amount} onChange={(e) => setAmount(e.target.value.replace(/\D/g, ''))} error={amount && bad ? bad : undefined} hint={`Còn nợ ${formatVND(balance, true)}`} />
          <SelectField label="Hình thức" value={method} onChange={(e) => setMethod(e.target.value)}>
            <option value="CASH">Tiền mặt</option>
            <option value="BANK_TRANSFER">Chuyển khoản</option>
          </SelectField>
          <TextField label="Ghi chú" full value={note} onChange={(e) => setNote(e.target.value)} />
        </FormGrid>
        {m.error && <Notice tone="error">{errMsg(m.error)}</Notice>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Hủy</Button>
          <Button type="submit" loading={m.isPending} disabled={!!bad}>Xác nhận trả nợ</Button>
        </div>
      </form>
    </Modal>
  )
}

function ReturnDialog({ open, id, onClose, onDone }: { open: boolean; id: number; onClose: () => void; onDone: (m: string) => void }) {
  const [batchId, setBatchId] = useState('')
  const [qty, setQty] = useState('1')
  const [reason, setReason] = useState('')
  const keys = useRef(createKeyHolder())
  const batches = useQuery({ queryKey: ['inventory', 'batches', 'all'], enabled: open, queryFn: () => call<{ items: BatchRow[] }>('GET', '/inventory/batches') })
  const batch = batches.data?.items.find((b) => String(b.id) === batchId)
  const m = useMutation({
    mutationFn: () => {
      const body = { supplier_id: id, reason, items: [{ batch_id: Number(batchId), base_qty: toNum(qty), unit_cost: batch?.unit_cost ?? 0 }] }
      return call<{ total: number }>('POST', '/suppliers/returns', { body, idempotencyKey: keys.current.keyFor(body) })
    },
    onSuccess: (r) => {
      keys.current.reset()
      onDone(`Đã trả hàng NCC, giảm nợ ${formatVND(r.total, true)}`)
    },
  })
  const n = toNum(qty)
  const bad = !batch ? 'Chọn lô' : n < 1 || n > batch.qty_on_hand ? `Số lượng 1–${batch.qty_on_hand}` : undefined
  return (
    <Modal open={open} title="Trả hàng NCC theo lô" onClose={onClose}>
      <form className="flex flex-col gap-3 p-4" onSubmit={(e) => { e.preventDefault(); if (!bad) m.mutate() }}>
        <FormGrid>
          <SelectField label="Lô hàng" full required value={batchId} onChange={(e) => setBatchId(e.target.value)}>
            <option value="">— Chọn lô —</option>
            {(batches.data?.items ?? []).filter((b) => b.qty_on_hand > 0).map((b) => (
              <option key={b.id} value={b.id}>{b.product_name} · {b.batch_code} · còn {b.qty_on_hand}</option>
            ))}
          </SelectField>
          <TextField label="Số lượng (đơn vị gốc)" inputMode="numeric" value={qty} onChange={(e) => setQty(e.target.value.replace(/\D/g, ''))} error={batch && bad ? bad : undefined} />
          <TextField label="Giá vốn / đơn vị" readOnly value={batch ? formatVND(batch.unit_cost, true) : ''} hint="Theo giá nhập của lô" />
          <TextField label="Lý do" full value={reason} onChange={(e) => setReason(e.target.value)} />
        </FormGrid>
        {m.error && <Notice tone="error">{isMissingEndpoint(m.error) ? 'Máy chủ chưa hỗ trợ trả hàng NCC (backend chưa có /suppliers/returns).' : errMsg(m.error)}</Notice>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Hủy</Button>
          <Button type="submit" loading={m.isPending} disabled={!!bad}>Xác nhận trả hàng</Button>
        </div>
      </form>
    </Modal>
  )
}
