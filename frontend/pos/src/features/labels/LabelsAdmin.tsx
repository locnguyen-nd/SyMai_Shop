import { useMemo, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap } from '@symai/api'
import { LABEL_COLORS, LABEL_COLOR_KEYS, LABEL_ICONS, LABEL_ICON_KEYS, LabelGlyph, LabelIcon, type LabelColorKey } from '@symai/ui'
import { api } from '../../lib/api'
import { isMissingEndpoint } from '../../lib/apiState'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { Badge, Card, CardHeader, EmptyState, ErrorState, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { TextField } from '../../components/Field'
import { Modal } from '../pos/Modal'
import { errMsg } from '../admin/http'
import { Notice, Toggle } from '../admin/ui'
import { labelKeys } from './api'
import {
  blankLabelForm, codeFromName, fullInput, deletePlan, labelToForm, moveItem, nextGridIndex, validateLabelForm,
  type DeleteMode, type LabelForm, type ProductLabel,
} from './logic'

const GRID_COLS = 6

/** Xem trước card A (spec 6.1): ảnh vuông + tem % + cột icon nhãn bên phải; cập nhật tức thì theo form. */
export function CardPreview({ form }: { form: Pick<LabelForm, 'name' | 'description' | 'icon_key' | 'color_key'> }) {
  return (
    <figure aria-label="Xem trước card sản phẩm" className="m-0 w-44 shrink-0 overflow-hidden rounded-card border border-line bg-white" data-testid="label-preview">
      <div className="relative grid aspect-square place-items-center bg-line-soft text-sm text-muted">
        <span aria-hidden>Ảnh</span>
        <span className="absolute left-0 top-2 rounded-r-lg bg-rose-600 px-2 py-0.5 text-xs font-bold text-white" aria-hidden>-17%</span>
        <div className="absolute right-1.5 top-2 flex flex-col gap-1.5">
          <LabelIcon label={{ name: form.name || 'Nhãn mới', description: form.description, icon_key: form.icon_key, color_key: form.color_key }} />
        </div>
      </div>
      <figcaption className="flex flex-col gap-1 p-2.5 text-sm">
        <span className="line-clamp-2 font-medium">Sữa bột Meiji số 0 800g</span>
        <span className="font-bold text-rose-600">585.000đ</span>
        <span className="text-muted">Nhãn: <b className="text-ink">{form.name || '—'}</b></span>
      </figcaption>
    </figure>
  )
}

function IconGrid({ value, onChange }: { value: string; onChange: (k: string) => void }) {
  const refs = useRef<(HTMLButtonElement | null)[]>([])
  const keys = LABEL_ICON_KEYS as string[]
  const cur = Math.max(0, keys.indexOf(value))
  return (
    <div role="radiogroup" aria-label="Chọn icon" className="grid grid-cols-6 gap-1.5">
      {keys.map((k, i) => (
        <button
          key={k}
          ref={(el) => { refs.current[i] = el }}
          type="button"
          role="radio"
          aria-checked={k === value}
          aria-label={LABEL_ICONS[k as keyof typeof LABEL_ICONS].name}
          title={LABEL_ICONS[k as keyof typeof LABEL_ICONS].name}
          tabIndex={i === cur ? 0 : -1}
          onClick={() => onChange(k)}
          onKeyDown={(e) => {
            const n = nextGridIndex(i, e.key, GRID_COLS, keys.length)
            if (n !== i || ['Home', 'End'].includes(e.key)) {
              e.preventDefault()
              refs.current[n]?.focus()
              onChange(keys[n])
            }
          }}
          className={`grid min-h-11 min-w-11 place-items-center rounded-[10px] border-2 text-ink-2 ${k === value ? 'border-brand-700 bg-brand-50' : 'border-line bg-white hover:bg-brand-50'}`}
        >
          <LabelGlyph iconKey={k} size={22} />
        </button>
      ))}
    </div>
  )
}

function ColorPalette({ value, onChange }: { value: LabelColorKey; onChange: (k: LabelColorKey) => void }) {
  return (
    <div role="radiogroup" aria-label="Chọn màu" className="flex flex-wrap gap-2">
      {LABEL_COLOR_KEYS.map((k) => (
        <button
          key={k}
          type="button"
          role="radio"
          aria-checked={k === value}
          aria-label={LABEL_COLORS[k].name}
          title={LABEL_COLORS[k].name}
          onClick={() => onChange(k)}
          onKeyDown={(e) => {
            const d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0
            if (d) {
              e.preventDefault()
              const n = LABEL_COLOR_KEYS[(LABEL_COLOR_KEYS.indexOf(k) + d + LABEL_COLOR_KEYS.length) % LABEL_COLOR_KEYS.length]
              onChange(n)
              ;(e.currentTarget.parentElement?.querySelector(`[data-color="${n}"]`) as HTMLElement | null)?.focus()
            }
          }}
          data-color={k}
          tabIndex={k === value ? 0 : -1}
          className={`grid size-11 place-items-center rounded-full border-2 ${k === value ? 'border-ink' : 'border-transparent'}`}
          style={{ background: LABEL_COLORS[k].bg }}
        >
          <span className="size-6 rounded-full" style={{ background: LABEL_COLORS[k].fg }} aria-hidden />
          {k === value && <span className="sr-only">(đang chọn)</span>}
        </button>
      ))}
    </div>
  )
}

/** Hộp thoại thêm/sửa nhãn (drawer desktop, toàn màn hình điện thoại). */
function LabelDialog({ label, existingCodes, onClose }: { label: ProductLabel | null; existingCodes: string[]; onClose: () => void }) {
  const qc = useQueryClient()
  const isNew = !label
  const [form, setForm] = useState<LabelForm>(() => (label ? labelToForm(label) : blankLabelForm()))
  const [codeTouched, setCodeTouched] = useState(false)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const set = (p: Partial<LabelForm>) => setForm((f) => ({ ...f, ...p }))
  const save = useMutation({
    mutationFn: () => {
      const body = { code: form.code, name: form.name.trim(), description: form.description.trim() || undefined, icon_key: form.icon_key, color_key: form.color_key, is_active: form.is_active }
      return label
        ? unwrap(api.PATCH('/admin/labels/{id}', { params: { path: { id: label.id! } }, body }))
        : unwrap(api.POST('/admin/labels', { body: { ...body, kind: 'MANUAL' } }))
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: labelKeys.all })
      void qc.invalidateQueries({ queryKey: ['products'] })
      onClose()
    },
    onError: (e) => {
      if (e instanceof ApiError && e.code === 'LABEL_CODE_EXISTS') setErrors({ code: 'Mã đã tồn tại' })
      else if (e instanceof ApiError && Object.keys(e.fieldErrors).length) setErrors(e.fieldErrors)
    },
  })
  return (
    <Modal open title={isNew ? 'Thêm nhãn' : `Sửa nhãn — ${label?.name}`} onClose={onClose} wide>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          const er = validateLabelForm(form, isNew, existingCodes)
          setErrors(er)
          if (Object.keys(er).length === 0) save.mutate()
        }}
        noValidate
      >
        <h2 className="m-0 text-xl font-bold">{isNew ? 'Thêm nhãn' : 'Sửa nhãn'}</h2>
        <div className="flex flex-col gap-4 md:flex-row">
          <div className="flex min-w-0 flex-1 flex-col gap-4">
            <TextField label="Tên nhãn" required value={form.name} error={errors.name} maxLength={40}
              onChange={(e) => set({ name: e.target.value, ...(isNew && !codeTouched ? { code: codeFromName(e.target.value) } : {}) })} />
            <TextField label="Mã (không đổi được sau khi tạo)" required value={form.code} readOnly={!isNew} error={errors.code} autoCapitalize="characters"
              onChange={(e) => { setCodeTouched(true); set({ code: e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, '') }) }} />
            <TextField label="Mô tả (hiện khi chạm giữ/hover)" value={form.description} error={errors.description} maxLength={120} onChange={(e) => set({ description: e.target.value })} />
            <div>
              <p className="m-0 mb-1.5 text-sm font-medium text-ink-2">Icon</p>
              <IconGrid value={form.icon_key} onChange={(k) => set({ icon_key: k })} />
              {errors.icon_key && <p role="alert" className="text-sm text-red-700">{errors.icon_key}</p>}
            </div>
            <div>
              <p className="m-0 mb-1.5 text-sm font-medium text-ink-2">Màu</p>
              <ColorPalette value={form.color_key} onChange={(k) => set({ color_key: k })} />
            </div>
            <Toggle label="Đang bật (hiện trên web)" checked={form.is_active} onChange={(v) => set({ is_active: v })} />
          </div>
          <div className="flex flex-col items-center gap-2 md:items-start">
            <p className="m-0 text-sm font-medium text-ink-2">Xem trước</p>
            <CardPreview form={form} />
          </div>
        </div>
        {save.error && !Object.keys(errors).length && <Notice tone="error">{errMsg(save.error)}</Notice>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Hủy</Button>
          <Button type="submit" loading={save.isPending}>Lưu</Button>
        </div>
      </form>
    </Modal>
  )
}

/** Xóa nhãn: cảnh báo số SP đang gán; mặc định "Tắt nhãn" (AC3). */
function DeleteDialog({ label, onClose, onDone }: { label: ProductLabel; onClose: () => void; onDone: (msg: string) => void }) {
  const qc = useQueryClient()
  const plan = deletePlan(label)
  const n = label.product_count ?? 0
  const [mode, setMode] = useState<DeleteMode>(plan.defaultMode)
  const run = useMutation({
    mutationFn: async () => {
      if (mode === 'DISABLE') await unwrap(api.PATCH('/admin/labels/{id}', { params: { path: { id: label.id! } }, body: fullInput(label, { is_active: false }) }))
      else await unwrap(api.DELETE('/admin/labels/{id}', { params: { path: { id: label.id! }, query: { force: n > 0 } } }))
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: labelKeys.all })
      void qc.invalidateQueries({ queryKey: ['products'] })
      onDone(mode === 'DISABLE' ? `Đã tắt nhãn “${label.name}”` : `Đã xóa nhãn “${label.name}”`)
    },
  })
  return (
    <Modal open title={`Xóa nhãn ${label.name}`} onClose={onClose}>
      <div className="flex flex-col gap-3">
        <h2 className="m-0 text-xl font-bold">Xóa nhãn “{label.name}”?</h2>
        {plan.needsWarning ? (
          <>
            <Notice tone="error">Nhãn đang gán cho {n} sản phẩm.</Notice>
            <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
              <legend className="sr-only">Cách xử lý</legend>
              <label className="flex min-h-11 items-start gap-2">
                <input type="radio" name="del-mode" className="mt-1 size-5" checked={mode === 'DISABLE'} onChange={() => setMode('DISABLE')} />
                <span><b>Tắt nhãn</b> (khuyên dùng): ẩn khỏi web, vẫn giữ liên kết với {n} sản phẩm, bật lại được.</span>
              </label>
              <label className="flex min-h-11 items-start gap-2">
                <input type="radio" name="del-mode" className="mt-1 size-5" checked={mode === 'DELETE'} onChange={() => setMode('DELETE')} />
                <span><b>Xóa vĩnh viễn</b> và gỡ khỏi {n} sản phẩm. Không hoàn tác được.</span>
              </label>
            </fieldset>
          </>
        ) : (
          <p className="m-0">Nhãn chưa gán cho sản phẩm nào. Xóa vĩnh viễn?</p>
        )}
        {run.error && <Notice tone="error">{errMsg(run.error)}</Notice>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Hủy</Button>
          <Button variant={mode === 'DELETE' ? 'danger' : 'primary'} loading={run.isPending} onClick={() => run.mutate()}>
            {mode === 'DISABLE' ? 'Tắt nhãn' : 'Xóa vĩnh viễn'}
          </Button>
        </div>
      </div>
    </Modal>
  )
}

/** Danh sách nhãn: OWNER sửa/kéo-thả/xóa; STAFF chỉ đọc (AC1–AC4). */
export function LabelsAdmin() {
  const user = useAuth((s) => s.user)
  const canEdit = can(user, 'labelsEdit')
  const qc = useQueryClient()
  const q = useQuery({ queryKey: labelKeys.all, queryFn: () => unwrap(api.GET('/admin/labels')) })
  const [dialog, setDialog] = useState<{ label: ProductLabel | null } | null>(null)
  const [deleting, setDeleting] = useState<ProductLabel | null>(null)
  const [notice, setNotice] = useState<string>()
  // Thứ tự lạc quan: gắn với bản dữ liệu server đã dùng để sắp, tự hết hiệu lực khi dữ liệu mới về.
  const [optimistic, setOptimistic] = useState<{ ids: number[]; base: unknown } | null>(null)
  const order = optimistic && optimistic.base === q.data ? optimistic.ids : null
  const setOrder = (ids: number[] | null) => setOptimistic(ids ? { ids, base: q.data } : null)
  const [dragId, setDragId] = useState<number | null>(null)

  const items = useMemo(() => {
    const base = [...(q.data ?? [])].sort((a, b) => (a.sort_order ?? 0) - (b.sort_order ?? 0))
    if (!order) return base
    const byId = new Map(base.map((l) => [l.id!, l]))
    return order.map((id) => byId.get(id)).filter((l): l is ProductLabel => !!l)
  }, [q.data, order])
  const saveOrder = useMutation({
    mutationFn: (ids: number[]) => unwrap(api.PUT('/admin/labels/order', { body: { ids } })),
    onSuccess: () => { setNotice('Đã lưu thứ tự'); void qc.invalidateQueries({ queryKey: labelKeys.all }) },
    onError: () => setOrder(null),
  })
  const toggle = useMutation({
    mutationFn: (l: ProductLabel) => unwrap(api.PATCH('/admin/labels/{id}', { params: { path: { id: l.id! } }, body: fullInput(l, { is_active: !l.is_active }) })),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: labelKeys.all }); void qc.invalidateQueries({ queryKey: ['products'] }) },
  })
  const move = (from: number, to: number) => {
    const ids = moveItem(items.map((l) => l.id!), from, to)
    setOrder(ids)
    setNotice(undefined)
    saveOrder.mutate(ids)
  }

  if (q.isLoading) return <Spinner />
  if (isMissingEndpoint(q.error)) return <EmptyState>Máy chủ chưa có API nhãn sản phẩm (/admin/labels). Chạy bản mock để xem trước.</EmptyState>
  if (q.error) return <ErrorState error={q.error} onRetry={() => void q.refetch()} />

  return (
    <Card>
      <CardHeader title="Nhãn sản phẩm" actions={canEdit && <Button onClick={() => setDialog({ label: null })}>+ Thêm nhãn</Button>} />
      <p className="mt-0 text-sm text-muted">
        Icon hiển thị trên card sản phẩm ở web (tối đa 3 icon, theo thứ tự dưới đây). {canEdit ? 'Kéo thả hoặc dùng nút ↑ ↓ để đổi thứ tự.' : 'Chỉ chủ shop được thêm/sửa nhãn; bạn có thể gán nhãn cho sản phẩm.'}
      </p>
      {notice && <div className="mb-3"><Notice tone="ok">{notice}</Notice></div>}
      {(saveOrder.error || toggle.error) && <div className="mb-3"><Notice tone="error">{errMsg(saveOrder.error ?? toggle.error)}</Notice></div>}
      <ul aria-label="Danh sách nhãn" className="m-0 flex list-none flex-col gap-2 p-0">
        {items.map((l, i) => (
          <li
            key={l.id}
            data-testid="label-row"
            draggable={canEdit}
            onDragStart={() => setDragId(l.id!)}
            onDragOver={(e) => canEdit && e.preventDefault()}
            onDrop={() => {
              const from = items.findIndex((x) => x.id === dragId)
              if (canEdit && from >= 0 && from !== i) move(from, i)
              setDragId(null)
            }}
            className={`flex flex-wrap items-center gap-3 rounded-card border border-line bg-white p-3 ${l.is_active === false ? 'opacity-70' : ''} ${dragId === l.id ? 'ring-2 ring-brand-600' : ''}`}
          >
            {canEdit && <span aria-hidden className="cursor-grab select-none text-xl text-muted" title="Kéo để đổi thứ tự">⠿</span>}
            <LabelIcon label={l} size={36} variant="soft" />
            <div className="min-w-0 flex-1">
              <p className="m-0 font-semibold">{l.name}</p>
              <p className="m-0 flex flex-wrap items-center gap-1.5 text-sm text-muted">
                <code>{l.code}</code>
                {l.is_system && <Badge tone="brand">Hệ thống</Badge>}
                {l.kind === 'AUTO_FAR_EXPIRY' && <Badge tone="success">Tự động</Badge>}
                {l.is_active === false && <Badge>Đã tắt</Badge>}
                <span>· {l.product_count ?? 0} sản phẩm</span>
              </p>
            </div>
            {canEdit && (
              <div className="flex flex-wrap items-center gap-1.5">
                <Button variant="ghost" aria-label={`Chuyển lên: ${l.name}`} disabled={i === 0 || saveOrder.isPending} onClick={() => move(i, i - 1)}>↑</Button>
                <Button variant="ghost" aria-label={`Chuyển xuống: ${l.name}`} disabled={i === items.length - 1 || saveOrder.isPending} onClick={() => move(i, i + 1)}>↓</Button>
                <Button variant="secondary" aria-label={l.is_active === false ? `Bật nhãn ${l.name}` : `Tắt nhãn ${l.name}`} loading={toggle.isPending && toggle.variables?.id === l.id} onClick={() => toggle.mutate(l)}>
                  {l.is_active === false ? 'Bật' : 'Tắt'}
                </Button>
                <Button variant="secondary" aria-label={`Sửa nhãn ${l.name}`} onClick={() => { setNotice(undefined); setDialog({ label: l }) }}>Sửa</Button>
                {deletePlan(l).canDelete && <Button variant="danger" aria-label={`Xóa nhãn ${l.name}`} onClick={() => { setNotice(undefined); setDeleting(l) }}>Xóa</Button>}
              </div>
            )}
          </li>
        ))}
      </ul>
      {dialog && <LabelDialog key={dialog.label?.id ?? 'new'} label={dialog.label} existingCodes={items.map((l) => l.code ?? '')} onClose={() => setDialog(null)} />}
      {deleting && <DeleteDialog label={deleting} onClose={() => setDeleting(null)} onDone={(m) => { setDeleting(null); setNotice(m) }} />}
    </Card>
  )
}
