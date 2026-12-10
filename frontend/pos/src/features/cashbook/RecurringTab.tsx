import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, Card, CardHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatDate, formatVND } from '../../lib/format'
import { listOf } from '../../lib/listOf'
import { Modal } from '../pos/Modal'
import { call, errMsg } from '../admin/http'
import { Notice, Toggle } from '../admin/ui'
import { ApiGate } from './ApiGate'
import { useCategories } from './useCategories'
import { categoriesFor, recurringLabel, toNumber, toRecurringInput, validateRecurring } from './cashLogic'
import { ACCOUNT_LABEL, type Account, type CashCategory, type Direction, type Recurring } from './types'
import { useConfirm } from '../../components/Confirm'

/** Chi định kỳ: danh sách + tạo/sửa/tạm dừng. Phiếu tới hạn do job 06:00 sinh (auto_post=false → PENDING chờ số thật). */
export function RecurringTab({ onDone }: { onDone: (m: string) => void }) {
  const [editing, setEditing] = useState<Recurring | 'new' | null>(null)
  const cats = useCategories()
  const q = useQuery({ queryKey: ['cash', 'recurring'], queryFn: async () => listOf(await call<Recurring[] | { items: Recurring[] }>('GET', '/cash/recurring')) })
  const toggle = useMutation({
    mutationFn: (r: Recurring) => call('PATCH', `/cash/recurring/${r.id}`, { body: { ...stripId(r), is_active: !(r.is_active ?? true) } }),
    onSuccess: (_d, r) => onDone(`${(r.is_active ?? true) ? 'Đã tạm dừng' : 'Đã bật lại'} "${r.name}"`),
  })
  const catName = (id: number) => cats.data?.find((c) => c.id === id)?.name ?? `#${id}`
  const columns: Column<Recurring>[] = [
    { key: 'name', header: 'Khoản chi', cell: (r) => r.name, card: 'title' },
    { key: 'cat', header: 'Danh mục', cell: (r) => catName(r.category_id) },
    { key: 'freq', header: 'Lịch', cell: (r) => recurringLabel(r), card: 'subtitle' },
    { key: 'next', header: 'Lần tới', cell: (r) => formatDate(r.next_run_date) },
    { key: 'mode', header: 'Cách ghi', cell: (r) => (r.auto_post ? 'Tự ghi' : 'Chờ xác nhận số tiền') },
    { key: 'acc', header: 'Quỹ', cell: (r) => ACCOUNT_LABEL[r.account ?? 'BANK'] },
    { key: 'amt', header: 'Dự kiến', align: 'right', card: 'aside', cell: (r) => <b>{formatVND(r.amount, true)}</b> },
    { key: 'st', header: 'Trạng thái', cell: (r) => <Badge tone={r.is_active ?? true ? 'success' : 'neutral'}>{r.is_active ?? true ? 'Đang chạy' : 'Tạm dừng'}</Badge> },
  ]
  return (
    <ApiGate error={q.error}>
      <Card>
        <CardHeader title="Chi định kỳ" actions={<Button onClick={() => setEditing('new')}>+ Thêm khoản định kỳ</Button>} />
        {toggle.error && <div className="mb-3"><Notice tone="error">{errMsg(toggle.error)}</Notice></div>}
        <DataTable
          label="Chi định kỳ" rows={q.data} columns={columns} rowKey={(r) => r.id} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()}
          empty="Chưa có khoản chi định kỳ"
          actions={(r) => (
            <div className="flex gap-2">
              <Button variant="secondary" onClick={() => setEditing(r)}>Sửa</Button>
              <Button variant="ghost" loading={toggle.isPending && toggle.variables?.id === r.id} onClick={() => toggle.mutate(r)}>{r.is_active ?? true ? 'Tạm dừng' : 'Bật lại'}</Button>
            </div>
          )}
        />
      </Card>
      <RecurringDialog editing={editing} categories={cats.data ?? []} onClose={() => setEditing(null)} onDone={(t) => { setEditing(null); onDone(t) }} />
    </ApiGate>
  )
}

function stripId(r: Recurring) {
  const { id: _id, next_run_date: _n, ...rest } = r
  return rest
}

function RecurringDialog({ editing, categories, onClose, onDone }: { editing: Recurring | 'new' | null; categories: CashCategory[]; onClose: () => void; onDone: (m: string) => void }) {
  const [form, setForm] = useState({ categoryId: '', name: '', amount: '', account: 'BANK' as Account, frequency: 'MONTHLY' as 'MONTHLY' | 'WEEKLY', day: '5', weekday: '1', autoPost: false, isActive: true })
  const [touched, setTouched] = useState(false)
  const [seen, setSeen] = useState<unknown>(null)
  if (editing !== seen) {
    setSeen(editing)
    if (editing && editing !== 'new') {
      setForm({ categoryId: String(editing.category_id), name: editing.name, amount: String(editing.amount), account: editing.account ?? 'BANK', frequency: editing.frequency, day: String(editing.day_of_month ?? 5), weekday: String(editing.weekday ?? 1), autoPost: editing.auto_post ?? false, isActive: editing.is_active ?? true })
      setTouched(false)
    } else if (editing === 'new') {
      setForm({ categoryId: '', name: '', amount: '', account: 'BANK', frequency: 'MONTHLY', day: '5', weekday: '1', autoPost: false, isActive: true })
      setTouched(false)
    }
  }
  const set = <K extends keyof typeof form>(k: K, v: (typeof form)[K]) => setForm((f) => ({ ...f, [k]: v }))
  const errors = validateRecurring(form)
  const m = useMutation({
    mutationFn: () => {
      const body = toRecurringInput(form)
      return editing && editing !== 'new' ? call('PATCH', `/cash/recurring/${editing.id}`, { body }) : call('POST', '/cash/recurring', { body })
    },
    onSuccess: () => onDone(editing === 'new' ? `Đã thêm "${form.name.trim()}"` : `Đã lưu "${form.name.trim()}"`),
  })
  return (
    <Modal open={!!editing} title={editing === 'new' ? 'Thêm khoản chi định kỳ' : 'Sửa khoản chi định kỳ'} onClose={onClose}>
      <form className="flex flex-col gap-3 p-4" onSubmit={(e) => { e.preventDefault(); setTouched(true); if (!Object.keys(errors).length) m.mutate() }}>
        <FormGrid>
          <TextField label="Tên khoản chi" full required value={form.name} onChange={(e) => set('name', e.target.value)} error={touched ? errors.name : undefined} />
          <SelectField label="Danh mục" required value={form.categoryId} onChange={(e) => set('categoryId', e.target.value)} error={touched ? errors.category_id : undefined}>
            <option value="">— Chọn —</option>
            {categoriesFor(categories, 'OUT').map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </SelectField>
          <TextField label="Số tiền dự kiến (VND)" required inputMode="numeric" value={form.amount} onChange={(e) => set('amount', String(toNumber(e.target.value) || ''))} error={touched ? errors.amount : undefined} />
          <SelectField label="Quỹ" value={form.account} onChange={(e) => set('account', e.target.value as Account)}>
            <option value="BANK">Ngân hàng</option>
            <option value="CASH">Tiền mặt</option>
          </SelectField>
          <SelectField label="Tần suất" value={form.frequency} onChange={(e) => set('frequency', e.target.value as 'MONTHLY' | 'WEEKLY')}>
            <option value="MONTHLY">Hằng tháng</option>
            <option value="WEEKLY">Hằng tuần</option>
          </SelectField>
          {form.frequency === 'MONTHLY' ? (
            <TextField label="Ngày trong tháng (1–28)" inputMode="numeric" value={form.day} onChange={(e) => set('day', e.target.value.replace(/\D/g, ''))} />
          ) : (
            <SelectField label="Thứ" value={form.weekday} onChange={(e) => set('weekday', e.target.value)}>
              {[1, 2, 3, 4, 5, 6, 0].map((d) => <option key={d} value={d}>{d === 0 ? 'Chủ nhật' : `Thứ ${d + 1}`}</option>)}
            </SelectField>
          )}
        </FormGrid>
        <Toggle label="Tự ghi phiếu khi đến hạn" hint="Tắt: tạo phiếu chờ xác nhận để nhập số tiền thật (điện, nước)" checked={form.autoPost} onChange={(v) => set('autoPost', v)} />
        <Toggle label="Đang chạy" checked={form.isActive} onChange={(v) => set('isActive', v)} />
        {m.error && <Notice tone="error">{errMsg(m.error)}</Notice>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Hủy</Button>
          <Button type="submit" loading={m.isPending}>Lưu</Button>
        </div>
      </form>
    </Modal>
  )
}

/** Danh mục thu/chi (GET/POST/PATCH/DELETE /cash/categories). Xóa chỉ khi chưa dùng (409 CATEGORY_IN_USE → gợi ý tắt). */
export function CategoriesTab({ onDone }: { onDone: (m: string) => void }) {
  const confirm = useConfirm()
  const [open, setOpen] = useState(false)
  const q = useCategories()
  const qc = useQueryClient()
  const toggle = useMutation({
    mutationFn: (c: CashCategory) => call('PATCH', `/cash/categories/${c.id}`, { body: { is_active: c.is_active === false } }),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['cash', 'categories'] }); onDone('Đã cập nhật danh mục') },
    onError: (e) => onDone(errMsg(e)),
  })
  const del = useMutation({
    mutationFn: (c: CashCategory) => call('DELETE', `/cash/categories/${c.id}`),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['cash', 'categories'] }); onDone('Đã xóa danh mục') },
    onError: (e) => onDone(errMsg(e)),
  })
  const columns: Column<CashCategory>[] = [
    { key: 'name', header: 'Tên', cell: (c) => c.name, card: 'title' },
    { key: 'dir', header: 'Loại', cell: (c) => <Badge tone={c.direction === 'IN' ? 'success' : 'neutral'}>{c.direction === 'IN' ? 'Thu' : 'Chi'}</Badge>, card: 'aside' },
    { key: 'kind', header: 'Tính chất', cell: (c) => (c.kind === 'RECURRING' ? 'Định kỳ' : 'Biến động') },
    { key: 'act', header: 'Trạng thái', cell: (c) => (c.is_active === false ? <Badge tone="neutral">Đã tắt</Badge> : <Badge tone="success">Đang dùng</Badge>) },
    { key: 'opex', header: 'Tính vào lãi thực', cell: (c) => (c.is_opex ? 'Có' : 'Không (rút vốn/chuyển quỹ)') },
  ]
  return (
    <ApiGate error={q.error}>
      <Card>
        <CardHeader title="Danh mục thu/chi" actions={<Button onClick={() => setOpen(true)}>+ Thêm danh mục</Button>} />
        <DataTable label="Danh mục thu chi" rows={q.data} columns={columns} rowKey={(c) => c.id} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty="Chưa có danh mục"
          actions={(c) => (
            <div className="flex gap-2">
              <Button variant="secondary" onClick={() => toggle.mutate(c)}>{c.is_active === false ? 'Bật lại' : 'Tắt'}</Button>
              <Button variant="ghost" onClick={() => { void confirm({ title: `Xóa danh mục "${c.name}"?`, confirmLabel: 'Xóa', tone: 'danger' }).then((ok) => { if (ok) del.mutate(c) }) }}>Xóa</Button>
            </div>
          )} />
      </Card>
      <CategoryDialog open={open} onClose={() => setOpen(false)} onDone={(t) => { setOpen(false); onDone(t) }} />
    </ApiGate>
  )
}

function CategoryDialog({ open, onClose, onDone }: { open: boolean; onClose: () => void; onDone: (m: string) => void }) {
  const [name, setName] = useState('')
  const [direction, setDirection] = useState<Direction>('OUT')
  const [kind, setKind] = useState<'RECURRING' | 'VARIABLE'>('VARIABLE')
  const [isOpex, setIsOpex] = useState(true)
  const m = useMutation({
    mutationFn: () => call('POST', '/cash/categories', { body: { name: name.trim(), direction, kind, is_opex: isOpex } }),
    onSuccess: () => { onDone(`Đã thêm danh mục "${name.trim()}"`); setName('') },
  })
  const bad = name.trim() ? undefined : 'Nhập tên danh mục'
  return (
    <Modal open={open} title="Thêm danh mục" onClose={onClose}>
      <form className="flex flex-col gap-3 p-4" onSubmit={(e) => { e.preventDefault(); if (!bad) m.mutate() }}>
        <FormGrid>
          <TextField label="Tên" full required value={name} onChange={(e) => setName(e.target.value)} />
          <SelectField label="Loại" value={direction} onChange={(e) => setDirection(e.target.value as Direction)}>
            <option value="OUT">Chi</option>
            <option value="IN">Thu</option>
          </SelectField>
          <SelectField label="Tính chất" value={kind} onChange={(e) => setKind(e.target.value as 'RECURRING' | 'VARIABLE')}>
            <option value="VARIABLE">Biến động</option>
            <option value="RECURRING">Định kỳ</option>
          </SelectField>
        </FormGrid>
        <Toggle label="Tính vào lãi thực" hint="Tắt cho rút vốn/bổ sung vốn/chuyển quỹ" checked={isOpex} onChange={setIsOpex} />
        {m.error && <Notice tone="error">{errMsg(m.error)}</Notice>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Hủy</Button>
          <Button type="submit" loading={m.isPending} disabled={!!bad}>Thêm</Button>
        </div>
      </form>
    </Modal>
  )
}
