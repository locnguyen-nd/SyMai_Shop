import type { Column } from '../../components/DataTable'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatDate, formatVND } from '../../lib/format'
import { isoToLocalInput, localInputToIso, toNum } from '../admin/ui'
import { CrudTab } from './crud'

interface Voucher extends Record<string, unknown> {
  code: string
  name: string
  kind: 'PERCENT' | 'AMOUNT' | 'FREESHIP'
  value: number
  max_discount: number | null
  min_order: number
  remaining: number | null
  used?: number
  ends_at: string
}
const KIND = { PERCENT: 'Giảm %', AMOUNT: 'Giảm tiền', FREESHIP: 'Miễn phí ship' }
const valueText = (v: Voucher) => (v.kind === 'PERCENT' ? `${v.value}%` : v.kind === 'AMOUNT' ? formatVND(v.value, true) : 'Freeship')

const columns: Column<Voucher>[] = [
  { key: 'c', header: 'Mã', card: 'title', cell: (r) => <b>{r.code}</b> },
  { key: 'n', header: 'Tên', card: 'subtitle', cell: (r) => r.name },
  { key: 'v', header: 'Ưu đãi', card: 'aside', cell: (r) => valueText(r) },
  { key: 'm', header: 'Đơn tối thiểu', align: 'right', cell: (r) => formatVND(r.min_order, true) },
  { key: 'u', header: 'Đã dùng / còn', cell: (r) => `${r.used ?? 0} / ${r.remaining ?? '∞'}` },
  { key: 'e', header: 'Hết hạn', cell: (r) => formatDate(r.ends_at) },
]

/** Voucher: 1 form (flag `voucher`, spec ADR voucher). */
export function VouchersTab() {
  return (
    <CrudTab<Voucher>
      name="vouchers" title="Voucher" idKey="code" addLabel="Thêm voucher" columns={columns}
      blank={() => ({ code: '', name: '', kind: 'AMOUNT', value: 0, max_discount: null, min_order: 0, remaining: null, ends_at: new Date(Date.now() + 30 * 86_400_000).toISOString() })}
      canSave={(v) => /^[A-Z0-9]{3,20}$/.test(v.code.toUpperCase()) && !!v.name.trim() && (v.kind === 'FREESHIP' || v.value > 0) && (v.kind !== 'PERCENT' || v.value <= 100)}
      form={({ value: v, set, isNew }) => (
        <FormGrid>
          <TextField label="Mã voucher" required readOnly={!isNew} autoCapitalize="characters" value={v.code} onChange={(e) => set({ code: e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, '') })} hint="3–20 ký tự chữ/số" />
          <TextField label="Tên" required value={v.name} onChange={(e) => set({ name: e.target.value })} />
          <SelectField label="Loại" value={v.kind} onChange={(e) => set({ kind: e.target.value as Voucher['kind'] })}>
            {Object.entries(KIND).map(([k, l]) => <option key={k} value={k}>{l}</option>)}
          </SelectField>
          {v.kind !== 'FREESHIP' && <TextField label={v.kind === 'PERCENT' ? 'Giá trị (%)' : 'Giá trị (VND)'} inputMode="numeric" value={String(v.value)} onChange={(e) => set({ value: toNum(e.target.value) })} />}
          {v.kind === 'PERCENT' && <TextField label="Giảm tối đa (VND)" inputMode="numeric" value={v.max_discount == null ? '' : String(v.max_discount)} onChange={(e) => set({ max_discount: e.target.value ? toNum(e.target.value) : null })} />}
          <TextField label="Đơn tối thiểu (VND)" inputMode="numeric" value={String(v.min_order)} onChange={(e) => set({ min_order: toNum(e.target.value) })} />
          <TextField label="Số lượt còn lại" inputMode="numeric" value={v.remaining == null ? '' : String(v.remaining)} hint="Để trống = không giới hạn" onChange={(e) => set({ remaining: e.target.value ? toNum(e.target.value) : null })} />
          <TextField label="Hết hạn" type="datetime-local" value={isoToLocalInput(v.ends_at)} onChange={(e) => set({ ends_at: localInputToIso(e.target.value) ?? v.ends_at })} />
        </FormGrid>
      )}
    />
  )
}
