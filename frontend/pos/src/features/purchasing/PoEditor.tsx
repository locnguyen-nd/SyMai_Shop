import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import type { Schemas } from '@symai/api'
import { Button } from '../../components/Button'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatVND } from '../../lib/format'
import { listOf } from '../../lib/listOf'
import { Modal } from '../pos/Modal'
import { call, errMsg } from '../admin/http'
import { Notice } from '../admin/ui'
import { addLine, toLines, toPoInput, validatePo, type PoLine } from './poLogic'
import type { PurchaseOrder } from './types'

type Sellable = Schemas['SellableUnit']

/** Tạo/sửa đơn nháp. Tìm SP qua /pos/lookup (đơn vị bán), dòng cùng đơn vị cộng dồn SL. */
export function PoEditor({ editing, onClose, onDone }: { editing: PurchaseOrder | 'new' | null; onClose: () => void; onDone: (m: string) => void }) {
  const [supplierId, setSupplierId] = useState('')
  const [expected, setExpected] = useState('')
  const [note, setNote] = useState('')
  const [lines, setLines] = useState<PoLine[]>([])
  const [search, setSearch] = useState('')
  const [touched, setTouched] = useState(false)
  const [seen, setSeen] = useState<unknown>(null)
  if (editing !== seen) {
    setSeen(editing)
    if (editing === 'new') { setSupplierId(''); setExpected(''); setNote(''); setLines([]); setSearch(''); setTouched(false) }
    else if (editing) { setSupplierId(String(editing.supplier_id)); setExpected(editing.expected_date ?? ''); setNote(editing.note ?? ''); setLines(toLines(editing.items)); setSearch(''); setTouched(false) }
  }
  const suppliers = useQuery({
    queryKey: ['suppliers', 'all'], enabled: !!editing,
    queryFn: async () => listOf(await call<Schemas['Supplier'][] | { items: Schemas['Supplier'][] }>('GET', '/suppliers')),
  })
  const term = search.trim()
  const found = useQuery({
    queryKey: ['po-lookup', term], enabled: !!editing && term.length >= 2,
    queryFn: async () => listOf(await call<{ items: Sellable[] }>('GET', `/pos/lookup?q=${encodeURIComponent(term)}`)),
  })
  const errors = validatePo({ supplierId, lines })
  const m = useMutation({
    mutationFn: () => {
      const body = toPoInput({ supplierId, expected, note, lines })
      return editing && editing !== 'new' ? call('PATCH', `/purchase-orders/${editing.id}`, { body }) : call('POST', '/purchase-orders', { body })
    },
    onSuccess: () => onDone(editing === 'new' ? 'Đã tạo đơn nháp' : 'Đã lưu đơn'),
  })
  const setLine = (i: number, patch: Partial<PoLine>) => setLines((ls) => ls.map((l, k) => (k === i ? { ...l, ...patch } : l)))
  return (
    <Modal open={!!editing} wide title={editing === 'new' ? 'Tạo đơn đặt hàng' : `Sửa ${editing ? editing.code : ''}`} onClose={onClose}>
      <form className="flex flex-col gap-3 p-4" onSubmit={(e) => { e.preventDefault(); setTouched(true); if (!Object.keys(errors).length) m.mutate() }}>
        <FormGrid>
          <SelectField label="Nhà cung cấp" required value={supplierId} onChange={(e) => setSupplierId(e.target.value)} error={touched ? errors.supplier_id : undefined}>
            <option value="">— Chọn —</option>
            {(suppliers.data ?? []).map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </SelectField>
          <TextField label="Hẹn nhận hàng" type="date" value={expected} onChange={(e) => setExpected(e.target.value)} />
          <TextField label="Ghi chú" full value={note} onChange={(e) => setNote(e.target.value)} />
        </FormGrid>

        <TextField label="Thêm sản phẩm" type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Gõ tên hoặc mã SP (≥ 2 ký tự)" />
        {term.length >= 2 && (
          <ul className="m-0 max-h-48 list-none overflow-y-auto rounded-[10px] border border-line p-0" aria-label="Kết quả tìm sản phẩm">
            {found.isLoading && <li className="p-3 text-muted">Đang tìm…</li>}
            {found.data?.length === 0 && <li className="p-3 text-muted">Không thấy sản phẩm</li>}
            {found.data?.map((s) => (
              <li key={s.unit_id} className="border-b border-line last:border-0">
                <button type="button" className="flex min-h-11 w-full items-center justify-between gap-2 px-3 text-left hover:bg-brand-50"
                  onClick={() => { setLines((ls) => addLine(ls, { product_id: s.product_id!, product_name: s.product_name!, unit_id: s.unit_id!, unit_name: s.unit_name! })); setSearch('') }}>
                  <span>{s.product_name} · {s.unit_name}</span>
                  <span className="text-sm text-muted">+ thêm</span>
                </button>
              </li>
            ))}
          </ul>
        )}

        {touched && errors.items && <Notice tone="error">{errors.items}</Notice>}
        <div className="flex flex-col gap-2">
          {lines.map((l, i) => (
            <div key={l.unit_id} className="grid grid-cols-[1fr_auto] gap-2 rounded-[10px] border border-line p-3 sm:grid-cols-[1fr_7rem_10rem_auto] sm:items-end">
              <div className="min-w-0 self-center"><b className="block truncate">{l.product_name}</b><span className="text-sm text-muted">{l.unit_name}</span></div>
              <Button variant="ghost" aria-label={`Bỏ ${l.product_name}`} className="sm:order-last" onClick={() => setLines((ls) => ls.filter((_, k) => k !== i))}>Bỏ</Button>
              <TextField label="SL" inputMode="numeric" value={l.qty} onChange={(e) => setLine(i, { qty: e.target.value.replace(/\D/g, '') })} error={touched ? errors[`items.${i}.qty`] : undefined} />
              <TextField label="Giá dự kiến" inputMode="numeric" value={l.cost} onChange={(e) => setLine(i, { cost: e.target.value.replace(/\D/g, '') })} hint={l.cost ? formatVND(Number(l.cost), true) : undefined} />
            </div>
          ))}
          {lines.length === 0 && <p className="m-0 text-muted">Chưa có sản phẩm. Tìm ở ô phía trên để thêm.</p>}
        </div>
        {m.error && <Notice tone="error">{errMsg(m.error)}</Notice>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Hủy</Button>
          <Button type="submit" loading={m.isPending}>Lưu đơn nháp</Button>
        </div>
      </form>
    </Modal>
  )
}
