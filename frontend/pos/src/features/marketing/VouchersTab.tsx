import type { Column } from '../../components/DataTable'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatDate, formatVND } from '../../lib/format'
import { isoToLocalInput, localInputToIso, toNum } from '../admin/ui'
import { CrudTab } from './crud'

interface Voucher extends Record<string, unknown> {
  id?: number
  code: string
  name: string
  kind: 'PERCENT' | 'AMOUNT'
  value: number
  max_discount: number | null
  min_order: number
  total_limit: number | null
  used_count?: number
  remaining?: number | null
  per_phone_limit?: number
  new_customer_only?: boolean
  is_public?: boolean
  is_active?: boolean
  starts_at: string
  ends_at: string
}
const KIND = { PERCENT: 'Giảm %', AMOUNT: 'Giảm tiền' }
const valueText = (v: Voucher) => (v.kind === 'PERCENT' ? `${v.value}%` : formatVND(v.value, true))

const columns: Column<Voucher>[] = [
  { key: 'c', header: 'Mã', card: 'title', cell: (r) => <b>{r.code}</b> },
  { key: 'n', header: 'Tên', card: 'subtitle', cell: (r) => r.name },
  { key: 'v', header: 'Ưu đãi', card: 'aside', cell: (r) => valueText(r) },
  { key: 'm', header: 'Đơn tối thiểu', align: 'right', cell: (r) => formatVND(r.min_order, true) },
  { key: 'u', header: 'Đã dùng / còn', cell: (r) => `${r.used_count ?? 0} / ${r.remaining ?? '∞'}` },
  { key: 'e', header: 'Hết hạn', cell: (r) => formatDate(r.ends_at) },
]

/** Voucher: 1 form (flag `voucher`). Shop không thu phí ship nên không có loại freeship. */
export function VouchersTab() {
  return (
    <CrudTab<Voucher>
      name="vouchers" title="Voucher" idKey="id" addLabel="Thêm voucher" columns={columns}
      blank={() => ({ code: '', name: '', kind: 'AMOUNT', value: 0, max_discount: null, min_order: 0, total_limit: null, per_phone_limit: 1, new_customer_only: false, is_public: true, is_active: true, starts_at: new Date().toISOString(), ends_at: new Date(Date.now() + 30 * 86_400_000).toISOString() })}
      canSave={(v) => /^[A-Z0-9_-]{3,30}$/.test(v.code.toUpperCase()) && !!v.name.trim() && v.value > 0 && (v.kind !== 'PERCENT' || v.value <= 100) && v.ends_at > v.starts_at}
      toInput={(v) => ({
        code: v.code.toUpperCase(), name: v.name.trim(), kind: v.kind, value: v.value, ...(v.kind === 'PERCENT' && v.max_discount ? { max_discount: v.max_discount } : {}),
        min_order: v.min_order, total_limit: v.total_limit, per_phone_limit: v.per_phone_limit ?? 1, new_customer_only: v.new_customer_only ?? false,
        is_public: v.is_public ?? true, is_active: v.is_active ?? true, starts_at: v.starts_at, ends_at: v.ends_at,
      })}
      form={({ value: v, set, isNew }) => (
        <FormGrid>
          <TextField label="Mã voucher" required readOnly={!isNew && (v.used_count ?? 0) > 0} autoCapitalize="characters" value={v.code} onChange={(e) => set({ code: e.target.value.toUpperCase().replace(/[^A-Z0-9_-]/g, '') })} hint="3–30 ký tự chữ/số, gạch" />
          <TextField label="Tên" required value={v.name} onChange={(e) => set({ name: e.target.value })} />
          <SelectField label="Loại" disabled={!isNew && (v.used_count ?? 0) > 0} value={v.kind} onChange={(e) => set({ kind: e.target.value as Voucher['kind'] })}>
            {Object.entries(KIND).map(([k, l]) => <option key={k} value={k}>{l}</option>)}
          </SelectField>
          <TextField label={v.kind === 'PERCENT' ? 'Giá trị (%)' : 'Giá trị (VND)'} inputMode="numeric" value={String(v.value)} onChange={(e) => set({ value: toNum(e.target.value) })} />
          {v.kind === 'PERCENT' && <TextField label="Giảm tối đa (VND)" inputMode="numeric" value={v.max_discount == null ? '' : String(v.max_discount)} onChange={(e) => set({ max_discount: e.target.value ? toNum(e.target.value) : null })} />}
          <TextField label="Đơn tối thiểu (VND)" inputMode="numeric" value={String(v.min_order)} onChange={(e) => set({ min_order: toNum(e.target.value) })} />
          <TextField label="Tổng số lượt" inputMode="numeric" value={v.total_limit == null ? '' : String(v.total_limit)} hint={`Để trống = không giới hạn${v.used_count ? ` · đã dùng ${v.used_count}` : ''}`} onChange={(e) => set({ total_limit: e.target.value ? toNum(e.target.value) : null })} />
          <TextField label="Lượt / số điện thoại" inputMode="numeric" value={String(v.per_phone_limit ?? 1)} onChange={(e) => set({ per_phone_limit: toNum(e.target.value) || 1 })} />
          <SelectField label="Đối tượng" value={v.new_customer_only ? 'new' : 'all'} onChange={(e) => set({ new_customer_only: e.target.value === 'new' })}>
            <option value="all">Mọi khách</option>
            <option value="new">Chỉ khách mới</option>
          </SelectField>
          <SelectField label="Hiển thị công khai" value={v.is_public === false ? 'no' : 'yes'} onChange={(e) => set({ is_public: e.target.value === 'yes' })}>
            <option value="yes">Công khai trên web</option>
            <option value="no">Chỉ nhập mã</option>
          </SelectField>
          <SelectField label="Trạng thái" value={v.is_active === false ? 'off' : 'on'} onChange={(e) => set({ is_active: e.target.value === 'on' })}>
            <option value="on">Đang bật</option>
            <option value="off">Tắt</option>
          </SelectField>
          <TextField label="Bắt đầu" type="datetime-local" value={isoToLocalInput(v.starts_at)} onChange={(e) => set({ starts_at: localInputToIso(e.target.value) ?? v.starts_at })} />
          <TextField label="Hết hạn" type="datetime-local" value={isoToLocalInput(v.ends_at)} onChange={(e) => set({ ends_at: localInputToIso(e.target.value) ?? v.ends_at })} error={v.ends_at <= v.starts_at ? 'Phải sau thời điểm bắt đầu' : undefined} />
        </FormGrid>
      )}
    />
  )
}
