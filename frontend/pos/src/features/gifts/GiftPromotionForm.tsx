import { useMemo, useState } from 'react'
import type { GiftChannel, GiftPromotion } from '@symai/api'
import { ApiError } from '@symai/api'
import { Button } from '../../components/Button'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatVND } from '../../lib/format'
import { Notice, Toggle, isoToLocalInput, localInputToIso } from '../admin/ui'
import type { UnitChoice } from './api'
import { WARNING_TEXT, giftValueRatio, isOver50, newRow, validateDraft, type Draft, type Row } from './logic'

const CHANNELS: { id: GiftChannel; label: string }[] = [
  { id: 'WEB', label: 'Website' },
  { id: 'POS', label: 'Bán tại quầy (POS)' },
]

function UnitPick({ label, value, choices, excluded, onChange, error }: { label: string; value: string; choices: UnitChoice[]; excluded: boolean; onChange: (v: string) => void; error?: string }) {
  return (
    <SelectField label={label} value={value} onChange={(e) => onChange(e.target.value)} error={error}>
      <option value="">— Chọn sản phẩm · đơn vị —</option>
      {choices.map((c) => (
        <option key={c.unit_id} value={c.unit_id} disabled={c.excluded}>
          {c.product_name} · {c.unit_name} ({formatVND(c.price)}){c.excluded ? ' — loại khỏi khuyến mại' : ''}{excluded ? '' : ''}
        </option>
      ))}
    </SelectField>
  )
}

function Rows({ title, rows, choices, qtyLabel, onChange, error, extra }: {
  title: string
  rows: Row[]
  choices: UnitChoice[]
  qtyLabel: string
  onChange: (r: Row[]) => void
  error?: string
  extra?: (r: Row) => string | null
}) {
  const set = (key: string, p: Partial<Row>) => onChange(rows.map((r) => (r.key === key ? { ...r, ...p } : r)))
  return (
    <fieldset className="m-0 rounded-card border border-line p-3">
      <legend className="px-1 text-sm font-semibold">{title}</legend>
      <div className="flex flex-col gap-3">
        {rows.map((r, i) => (
          <div key={r.key} className="grid grid-cols-1 items-end gap-3 sm:grid-cols-[1fr_8rem_auto]" data-testid="gift-row">
            <UnitPick label={`Sản phẩm · đơn vị (${i + 1})`} value={r.unitId} choices={choices} excluded={false} onChange={(v) => set(r.key, { unitId: v })} />
            <TextField label={qtyLabel} inputMode="numeric" value={r.qty} onChange={(e) => set(r.key, { qty: e.target.value.replace(/\D/g, '') })} />
            <Button variant="ghost" aria-label={`Bỏ dòng ${i + 1}`} disabled={rows.length <= 1} onClick={() => onChange(rows.filter((x) => x.key !== r.key))}>Bỏ</Button>
            {extra?.(r) && <p className="m-0 text-sm text-muted sm:col-span-full">{extra(r)}</p>}
          </div>
        ))}
        <div><Button variant="secondary" onClick={() => onChange([...rows, newRow()])}>+ Thêm dòng</Button></div>
        {error && <p role="alert" className="m-0 text-sm text-red-700">{error}</p>}
      </div>
    </fieldset>
  )
}

export function GiftPromotionForm({
  initial,
  choices,
  saving,
  error,
  serverWarnings,
  onSave,
  onCancel,
  stats,
}: {
  initial: Draft
  choices: UnitChoice[]
  saving: boolean
  error: unknown
  serverWarnings?: GiftPromotion['warnings']
  onSave: (d: Draft) => void
  onCancel: () => void
  stats?: React.ReactNode
}) {
  const [d, setD] = useState<Draft>(initial)
  const [submitted, setSubmitted] = useState(false)
  const set = (p: Partial<Draft>) => setD((x) => ({ ...x, ...p }))
  const excluded = useMemo(() => new Set(choices.filter((c) => c.excluded).map((c) => c.unit_id)), [choices])
  const errors = validateDraft(d, excluded)
  const show = (k: keyof typeof errors) => (submitted ? errors[k] : undefined)
  const ratio = giftValueRatio(d, (id) => choices.find((c) => c.unit_id === id)?.price)
  const over50 = isOver50(ratio) || !!serverWarnings?.includes('GIFT_VALUE_OVER_50PCT')
  const availOf = (r: Row) => {
    const c = choices.find((x) => String(x.unit_id) === r.unitId)
    return c?.giftOnly ? 'Hàng quà tặng (không bán lẻ).' : null
  }
  const fieldErrors = error instanceof ApiError ? error.fieldErrors : {}

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        setSubmitted(true)
        if (Object.keys(errors).length === 0) onSave(d)
      }}
    >
      <h2 className="m-0 text-xl font-bold">{d.id ? 'Sửa khuyến mãi tặng quà' : 'Thêm khuyến mãi tặng quà'}</h2>
      <FormGrid>
        <TextField label="Tên chương trình" required full value={d.name} onChange={(e) => set({ name: e.target.value })} error={show('name') ?? fieldErrors.name} />
        <TextField label="Mô tả (hiện ở trang khuyến mãi)" full value={d.description} onChange={(e) => set({ description: e.target.value })} />
        <TextField label="Bắt đầu" type="datetime-local" value={isoToLocalInput(d.startsAt)} onChange={(e) => set({ startsAt: localInputToIso(e.target.value) ?? d.startsAt })} />
        <TextField label="Kết thúc" type="datetime-local" value={isoToLocalInput(d.endsAt)} onChange={(e) => set({ endsAt: localInputToIso(e.target.value) ?? d.endsAt })} error={show('endsAt')} />
      </FormGrid>

      <fieldset className="m-0 min-w-0 border-0 p-0">
        <legend className="mb-1 text-sm font-medium text-ink-2">Kênh áp dụng</legend>
        <div className="flex flex-wrap gap-x-5">
          {CHANNELS.map((c) => (
            <Toggle key={c.id} label={c.label} checked={d.channels.includes(c.id)} onChange={(v) => set({ channels: v ? [...d.channels, c.id] : d.channels.filter((x) => x !== c.id) })} />
          ))}
        </div>
        {show('channels') && <p role="alert" className="m-0 text-sm text-red-700">{show('channels')}</p>}
      </fieldset>

      <Rows title="Điều kiện mua (mọi dòng phải đạt)" rows={d.conditions} choices={choices} qtyLabel="Mua tối thiểu" onChange={(conditions) => set({ conditions })} error={show('conditions') ?? fieldErrors.buy_conditions} />
      <TextField
        label="Ngưỡng đơn tối thiểu (VND, tùy chọn)"
        inputMode="numeric"
        value={d.minOrder}
        onChange={(e) => set({ minOrder: e.target.value.replace(/\D/g, '') })}
        hint="Tổng tiền hàng (không tính quà) phải đạt mức này. Dùng một mình hoặc kết hợp với điều kiện mua."
        error={show('minOrder')}
      />
      <Rows title="Quà tặng" rows={d.gifts} choices={choices} qtyLabel="Số lượng quà" onChange={(gifts) => set({ gifts })} error={show('gifts') ?? fieldErrors.gifts} extra={availOf} />

      <FormGrid cols={3}>
        <TextField label="Quota quà (tổng số món)" inputMode="numeric" value={d.quota} onChange={(e) => set({ quota: e.target.value.replace(/\D/g, '') })} hint="Để trống = không giới hạn" error={show('quota')} />
        <SelectField label="Khi hết quà" value={d.onGiftOut} onChange={(e) => set({ onGiftOut: e.target.value as Draft['onGiftOut'] })} hint={d.onGiftOut === 'SKIP' ? 'Đơn vẫn đặt được, không tặng, giỏ báo "Quà đã hết".' : 'Không cho đặt đơn khi hết quà (lỗi 409).'}>
          <option value="SKIP">Bỏ qua (SKIP)</option>
          <option value="BLOCK">Chặn đơn (BLOCK)</option>
        </SelectField>
        <TextField label="Độ ưu tiên" inputMode="numeric" value={d.priority} onChange={(e) => set({ priority: e.target.value.replace(/\D/g, '') })} hint="Số lớn thắng khi trùng điều kiện" error={show('priority')} />
      </FormGrid>
      <div>
        <Toggle label="Nhân bội" hint="Mua gấp k lần điều kiện thì tặng gấp k lần quà" checked={d.repeatable} onChange={(v) => set({ repeatable: v })} />
        {d.repeatable && (
          <div className="mt-2 max-w-xs">
            <TextField label="Tối đa nhân bội (lần)" inputMode="numeric" value={d.maxRepeat} onChange={(e) => set({ maxRepeat: e.target.value.replace(/\D/g, '') })} error={show('maxRepeat')} />
          </div>
        )}
        <Toggle label="Cộng dồn với voucher giảm giá (stackable)" hint="Lưu cờ; chưa có tác dụng cho tới khi voucher áp ở checkout." checked={d.stackable} onChange={(v) => set({ stackable: v })} />
        <Toggle label="Đang bật" checked={d.isActive} onChange={(v) => set({ isActive: v })} />
      </div>

      {over50 && (
        <div role="alert" data-testid="over50-warning" className="rounded-card border border-amber-300 bg-amber-50 p-3 text-amber-900">
          <b>Cảnh báo GIFT_VALUE_OVER_50PCT</b>
          <p className="m-0 mt-1 text-sm">
            {WARNING_TEXT.GIFT_VALUE_OVER_50PCT}
            {ratio !== null && ` (hiện khoảng ${Math.round(ratio * 100)}%)`} Vẫn lưu được; chủ shop chịu trách nhiệm xác nhận.
          </p>
        </div>
      )}
      {stats}
      {Boolean(error) && !(error instanceof ApiError && error.status === 422 && Object.keys(fieldErrors).length) && <Notice tone="error">{error instanceof Error ? error.message : 'Không lưu được'}</Notice>}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="secondary" onClick={onCancel}>Hủy</Button>
        <Button type="submit" loading={saving}>Lưu</Button>
      </div>
    </form>
  )
}

