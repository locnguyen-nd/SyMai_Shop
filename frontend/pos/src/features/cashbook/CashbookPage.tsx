import { useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatDate, formatVND } from '../../lib/format'
import { listOf, pageOf } from '../../lib/listOf'
import { Pagination } from '../../components/Pagination'
import { usePager } from '../../lib/usePager'
import { Modal } from '../pos/Modal'
import { call, errMsg } from '../admin/http'
import { Notice, Tabs } from '../admin/ui'
import { createKeyHolder } from '../receipts/idempotency'
import { ApiGate } from './ApiGate'
import { useCategories } from './useCategories'
import { LedgerTab, ProfitTab } from './LedgerTab'
import { CategoriesTab, RecurringTab } from './RecurringTab'
import { categoriesFor, monthStartVN, todayVN, toNumber, validateEntry } from './cashLogic'
import { ACCOUNT_LABEL, STATUS_LABEL, type Account, type CashEntry, type CashEntryInput, type Direction, type EntryStatus } from './types'
import { useConfirm } from '../../components/Confirm'

type TabKey = 'entries' | 'ledger' | 'recurring' | 'profit' | 'categories'
const TABS: { key: TabKey; label: string }[] = [
  { key: 'entries', label: 'Phiếu thu/chi' },
  { key: 'ledger', label: 'Sổ quỹ' },
  { key: 'recurring', label: 'Chi định kỳ' },
  { key: 'profit', label: 'Lãi thực' },
  { key: 'categories', label: 'Danh mục' },
]

/**
 * Sổ quỹ (O-13, OWNER) — API thật (/cash/*, /reports/cashbook, /reports/net-profit); mock MSW bám cùng spec.
 * Kiểu response xem ./types.ts.
 */
export function CashbookPage() {
  const [tab, setTab] = useState<TabKey>('entries')
  const [msg, setMsg] = useState<string>()
  const [creating, setCreating] = useState(false)
  const qc = useQueryClient()
  const refreshAll = () => {
    void qc.invalidateQueries({ queryKey: ['cash'] })
    void qc.invalidateQueries({ queryKey: ['cashbook'] })
    void qc.invalidateQueries({ queryKey: ['net-profit'] })
  }
  return (
    <div>
      <PageHeader title="Sổ quỹ" subtitle="Thu chi ngoài bán hàng, chi định kỳ, lãi thực" actions={<Button onClick={() => setCreating(true)}>+ Thu/chi mới</Button>} />
      {msg && <div className="mb-3"><Notice tone="ok">{msg}</Notice></div>}
      <Tabs tabs={TABS} value={tab} onChange={setTab} label="Sổ quỹ" />
      {tab === 'entries' && <EntriesTab onDone={(t) => { setMsg(t); refreshAll() }} />}
      {tab === 'ledger' && <LedgerTab />}
      {tab === 'recurring' && <RecurringTab onDone={(t) => { setMsg(t); refreshAll() }} />}
      {tab === 'profit' && <ProfitTab />}
      {tab === 'categories' && <CategoriesTab onDone={(t) => { setMsg(t); refreshAll() }} />}
      <EntryDialog open={creating} onClose={() => setCreating(false)} onDone={(t) => { setCreating(false); setMsg(t); refreshAll() }} />
    </div>
  )
}

function EntriesTab({ onDone }: { onDone: (m: string) => void }) {
  const confirm = useConfirm()
  const [from, setFrom] = useState(monthStartVN())
  const [to, setTo] = useState(todayVN())
  const [status, setStatus] = useState<'' | EntryStatus>('')
  const [confirming, setConfirming] = useState<CashEntry | null>(null)
  const cats = useCategories()
  const pager = usePager(JSON.stringify([from, to, status]))
  const q = useQuery({
    queryKey: ['cash', 'entries', from, to, status, pager.cursor ?? '', pager.limit],
    queryFn: async () => {
      const p = new URLSearchParams({ limit: String(pager.limit) })
      if (from) p.set('from', from)
      if (to) p.set('to', to)
      if (status) p.set('status', status)
      if (pager.cursor) p.set('cursor', pager.cursor)
      return pageOf(await call<CashEntry[] | { items: CashEntry[]; next_cursor?: string | null }>('GET', `/cash/entries?${p}`))
    },
  })
  // Khoản chi định kỳ chờ xác nhận: đếm riêng để không bị lệch theo trang đang xem.
  const pendingQ = useQuery({
    queryKey: ['cash', 'entries', 'pending', from, to],
    enabled: status !== 'PENDING',
    queryFn: async () => {
      const p = new URLSearchParams({ status: 'PENDING', limit: '200' })
      if (from) p.set('from', from)
      if (to) p.set('to', to)
      return listOf(await call<CashEntry[] | { items: CashEntry[] }>('GET', `/cash/entries?${p}`))
    },
  })
  const qc = useQueryClient()
  const cancel = useMutation({
    mutationFn: (id: number) => call('POST', `/cash/entries/${id}/cancel`),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['cash'] }); qc.invalidateQueries({ queryKey: ['cashbook'] }); qc.invalidateQueries({ queryKey: ['net-profit'] }); onDone('Đã hủy phiếu') },
    onError: (e) => onDone(errMsg(e)),
  })
  const catName = (id: number) => cats.data?.find((c) => c.id === id)?.name ?? `#${id}`
  const pending = status === 'PENDING' ? (q.data?.items ?? []) : (pendingQ.data ?? []).filter((e) => e.status === 'PENDING')
  const columns: Column<CashEntry>[] = [
    { key: 'date', header: 'Ngày', cell: (e) => formatDate(e.entry_date), card: 'subtitle' },
    { key: 'cat', header: 'Danh mục', cell: (e) => catName(e.category_id), card: 'title' },
    { key: 'note', header: 'Ghi chú', cell: (e) => e.note || '—' },
    { key: 'acc', header: 'Quỹ', cell: (e) => ACCOUNT_LABEL[e.account] },
    { key: 'st', header: 'Trạng thái', cell: (e) => <Badge tone={e.status === 'POSTED' ? 'success' : e.status === 'PENDING' ? 'warning' : 'neutral'}>{STATUS_LABEL[e.status ?? 'POSTED']}</Badge> },
    {
      key: 'amt', header: 'Số tiền', align: 'right', card: 'aside',
      cell: (e) => <b className={e.direction === 'IN' ? 'text-emerald-700' : 'text-red-700'}>{e.direction === 'IN' ? '+' : '−'}{formatVND(e.amount)}</b>,
    },
  ]
  return (
    <ApiGate error={q.error}>
      <div className="mb-3 grid grid-cols-1 gap-3 sm:grid-cols-3">
        <TextField label="Từ ngày" type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
        <TextField label="Đến ngày" type="date" value={to} onChange={(e) => setTo(e.target.value)} />
        <SelectField label="Trạng thái" value={status} onChange={(e) => setStatus(e.target.value as '' | EntryStatus)}>
          <option value="">Tất cả</option>
          <option value="POSTED">Đã ghi</option>
          <option value="PENDING">Chờ xác nhận</option>
          <option value="CANCELLED">Đã hủy</option>
        </SelectField>
      </div>
      {pending.length > 0 && status !== 'PENDING' && (
        <div className="mb-3"><Notice tone="error">{pending.length} khoản chi định kỳ đang chờ xác nhận số tiền thật (điện, nước…). Bấm "Xác nhận" ở dòng tương ứng.</Notice></div>
      )}
      <DataTable
        label="Phiếu thu chi"
        rows={q.data?.items}
        columns={columns}
        rowKey={(e) => e.id ?? `${e.entry_date}${e.amount}`}
        loading={q.isLoading}
        error={q.error}
        onRetry={() => void q.refetch()}
        empty="Chưa có phiếu thu/chi trong khoảng này"
        actions={(e) => (
          <div className="flex gap-2">
            {e.status === 'PENDING' && <Button variant="secondary" onClick={() => setConfirming(e)}>Xác nhận</Button>}
            {e.status !== 'CANCELLED' && (
              <Button variant="ghost" loading={cancel.isPending && cancel.variables === e.id} onClick={() => { void confirm({ title: 'Hủy phiếu này?', message: 'Số tiền sẽ không còn tính vào sổ quỹ.', confirmLabel: 'Hủy phiếu', cancelLabel: 'Giữ lại', tone: 'danger' }).then((ok) => { if (ok) cancel.mutate(e.id as number) }) }}>Hủy phiếu</Button>
            )}
          </div>
        )}
      />
      <Pagination pager={pager} count={q.data?.items.length ?? 0} nextCursor={q.data?.next_cursor} loading={q.isFetching} />
      <ConfirmDialog entry={confirming} catName={confirming ? catName(confirming.category_id) : ''} onClose={() => setConfirming(null)} onDone={(t) => { setConfirming(null); onDone(t) }} />
    </ApiGate>
  )
}

function EntryDialog({ open, onClose, onDone }: { open: boolean; onClose: () => void; onDone: (m: string) => void }) {
  const [direction, setDirection] = useState<Direction>('OUT')
  const [categoryId, setCategoryId] = useState('')
  const [amount, setAmount] = useState('')
  const [account, setAccount] = useState<Account>('CASH')
  const [date, setDate] = useState(todayVN())
  const [note, setNote] = useState('')
  const [touched, setTouched] = useState(false)
  const keys = useRef(createKeyHolder())
  const cats = useCategories()
  const categories = cats.data ?? []
  const errors = validateEntry({ direction, categoryId, amount, categories })
  const m = useMutation({
    mutationFn: () => {
      const body: CashEntryInput = { direction, category_id: Number(categoryId), amount: Number(amount), account, entry_date: date, ...(note.trim() ? { note: note.trim() } : {}) }
      return call<CashEntry>('POST', '/cash/entries', { body, idempotencyKey: keys.current.keyFor(body) })
    },
    onSuccess: () => {
      keys.current.reset()
      onDone(`Đã ghi ${direction === 'IN' ? 'thu' : 'chi'} ${formatVND(Number(amount), true)}`)
      setAmount('')
      setNote('')
      setTouched(false)
    },
  })
  return (
    <Modal open={open} title="Thu/chi mới" onClose={onClose}>
      <form className="flex flex-col gap-3 p-4" onSubmit={(e) => { e.preventDefault(); setTouched(true); if (!Object.keys(errors).length) m.mutate() }}>
        <FormGrid>
          <SelectField label="Loại" value={direction} onChange={(e) => { setDirection(e.target.value as Direction); setCategoryId('') }}>
            <option value="OUT">Chi</option>
            <option value="IN">Thu</option>
          </SelectField>
          <SelectField label="Danh mục" required value={categoryId} onChange={(e) => setCategoryId(e.target.value)} error={touched ? errors.category_id : undefined}>
            <option value="">— Chọn —</option>
            {categoriesFor(categories, direction).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </SelectField>
          <TextField label="Số tiền (VND)" required inputMode="numeric" value={amount} onChange={(e) => setAmount(String(toNumber(e.target.value) || ''))} error={touched ? errors.amount : undefined} />
          <SelectField label="Quỹ" value={account} onChange={(e) => setAccount(e.target.value as Account)} hint={account === 'CASH' && direction === 'OUT' ? 'Chi tiền mặt trong ca sẽ trừ vào tiền mặt dự kiến của ca' : undefined}>
            <option value="CASH">Tiền mặt</option>
            <option value="BANK">Ngân hàng</option>
          </SelectField>
          <TextField label="Ngày" type="date" value={date} onChange={(e) => setDate(e.target.value)} />
          <TextField label="Ghi chú" full value={note} onChange={(e) => setNote(e.target.value)} />
        </FormGrid>
        {m.error && <Notice tone="error">{errMsg(m.error)}</Notice>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Hủy</Button>
          <Button type="submit" loading={m.isPending}>Ghi phiếu</Button>
        </div>
      </form>
    </Modal>
  )
}

function ConfirmDialog({ entry, catName, onClose, onDone }: { entry: CashEntry | null; catName: string; onClose: () => void; onDone: (m: string) => void }) {
  const [amount, setAmount] = useState('')
  const [note, setNote] = useState('')
  // Điền sẵn số dự kiến mỗi lần mở phiếu khác
  const [forId, setForId] = useState<number | undefined>()
  if (entry && entry.id !== forId) {
    setForId(entry.id)
    setAmount(String(entry.amount))
    setNote(entry.note ?? '')
  }
  const m = useMutation({
    mutationFn: () => call('POST', `/cash/entries/${entry?.id}/confirm`, { body: { amount: Number(amount), note: note.trim() || undefined } }),
    onSuccess: () => onDone(`Đã xác nhận ${catName}: ${formatVND(Number(amount), true)}`),
  })
  const bad = Number(amount) < 1 ? 'Nhập số tiền thật' : undefined
  return (
    <Modal open={!!entry} title={`Xác nhận chi: ${catName}`} onClose={onClose}>
      <form className="flex flex-col gap-3 p-4" onSubmit={(e) => { e.preventDefault(); if (!bad) m.mutate() }}>
        <FormGrid>
          <TextField label="Số tiền thật (VND)" required inputMode="numeric" value={amount} onChange={(e) => setAmount(String(toNumber(e.target.value) || ''))} error={bad} hint={entry ? `Dự kiến ${formatVND(entry.amount, true)}` : undefined} />
          <TextField label="Ghi chú" value={note} onChange={(e) => setNote(e.target.value)} />
        </FormGrid>
        {m.error && <Notice tone="error">{errMsg(m.error)}</Notice>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Hủy</Button>
          <Button type="submit" loading={m.isPending} disabled={!!bad}>Xác nhận</Button>
        </div>
      </form>
    </Modal>
  )
}

