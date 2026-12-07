import { http, HttpResponse } from 'msw'
import type { components } from '../schema'
import { LABEL_COLOR_KEYS } from '../../../ui/src/colors'
import { LABEL_ICONS, LABEL_ICON_KEYS } from '../../../ui/src/icons'
import { products } from './data'
import { API, problem, requireAuth } from './util'

/**
 * TASK-S-02 nhãn sản phẩm (spec 0.6.1, tag `labels`): /admin/labels*, /admin/products/{id}/labels, /admin/label-icons.
 * Giữ `Product.labels` (LabelPublic[], chỉ nhãn đang bật, theo sort_order) đồng bộ trên dữ liệu sản phẩm mock
 * để danh sách/form sản phẩm và lọc theo nhãn đọc được ngay.
 */
type S = components['schemas']
type Label = S['ProductLabel'] & { id: number; code: string; name: string; kind: 'MANUAL' | 'AUTO_FAR_EXPIRY'; sort_order: number; is_system: boolean; is_active: boolean; icon_key: string; color_key: NonNullable<S['LabelPublic']['color_key']> }

export const MAX_ACTIVE_LABELS = 20
export const MAX_LABELS_PER_PRODUCT = 6

const labels: Label[] = [
  { id: 1, code: 'FAR_EXPIRY', name: 'Date xa', description: 'Hạn dùng còn từ 12 tháng', icon_key: 'calendar-check', color_key: 'mint', kind: 'AUTO_FAR_EXPIRY', auto_config: { min_months: 12 } as never, sort_order: 1, is_system: true, is_active: true },
  { id: 2, code: 'GIFT', name: 'Tặng quà', description: 'Có quà tặng kèm', icon_key: 'gift', color_key: 'rose', kind: 'MANUAL', sort_order: 2, is_system: true, is_active: true },
  { id: 3, code: 'CASE_SAVING', name: 'Giá thùng', description: 'Mua thùng rẻ hơn mua lẻ', icon_key: 'package', color_key: 'amber', kind: 'MANUAL', sort_order: 3, is_system: true, is_active: true },
]
/** product_id → các label_id MANUAL. */
const links = new Map<number, Set<number>>()
let seq = 3

const byCode = (c: string) => labels.find((l) => l.code === c)!
// Seed từ tags cũ của dữ liệu mẫu.
for (const p of products) {
  const set = new Set<number>()
  for (const t of p.tags ?? []) if (t === 'GIFT' || t === 'CASE_SAVING') set.add(byCode(t).id)
  links.set(p.id!, set)
}
const isAuto = (p: S['Product']) => (p.tags ?? []).includes('FAR_EXPIRY')

const pub = (l: Label): S['LabelPublic'] => ({ code: l.code, name: l.name, description: l.description ?? null, icon_key: l.icon_key, color_key: l.color_key })
const sorted = () => [...labels].sort((a, b) => a.sort_order - b.sort_order)

function labelIdsOf(p: S['Product']): number[] {
  const ids = new Set(links.get(p.id!) ?? [])
  if (isAuto(p)) ids.add(byCode('FAR_EXPIRY').id)
  return [...ids]
}
function productCount(l: Label) {
  return products.filter((p) => labelIdsOf(p).includes(l.id)).length
}
/** Gắn lại `labels` (LabelPublic[] đang bật, theo sort_order) cho mọi sản phẩm mock. */
function sync() {
  for (const p of products) {
    const ids = labelIdsOf(p)
    p.labels = sorted().filter((l) => l.is_active && ids.includes(l.id)).map(pub)
  }
}
sync()

const view = (l: Label): S['ProductLabel'] => ({ ...l, product_count: productCount(l) })

const CODE_RE = /^[A-Z0-9_]{2,32}$/
const validate = (b: Partial<S['ProductLabelInput']>, creating: boolean): Response | null => {
  const errors: { field: string; message: string }[] = []
  if (creating && !CODE_RE.test(b.code ?? '')) errors.push({ field: 'code', message: 'Mã gồm 2–32 ký tự A–Z, 0–9, _' })
  if (creating && !b.name?.trim()) errors.push({ field: 'name', message: 'Bắt buộc' })
  if (b.name !== undefined && !b.name.trim()) errors.push({ field: 'name', message: 'Bắt buộc' })
  if (b.name && b.name.length > 40) errors.push({ field: 'name', message: 'Tối đa 40 ký tự' })
  if (b.color_key && !LABEL_COLOR_KEYS.includes(b.color_key)) errors.push({ field: 'color_key', message: 'Màu không hợp lệ' })
  if (errors.length) return problem(422, 'VALIDATION_ERROR', 'Dữ liệu nhãn không hợp lệ', { errors })
  if (b.icon_key !== undefined && !(LABEL_ICON_KEYS as string[]).includes(b.icon_key)) return problem(422, 'ICON_UNKNOWN', 'Icon không có trong thư viện')
  return null
}

export const labelsHandlers = [
  http.get(`${API}/admin/labels`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    return HttpResponse.json(sorted().map(view))
  }),
  http.post(`${API}/admin/labels`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const b = (await request.json()) as S['ProductLabelInput']
    const bad = validate(b, true)
    if (bad) return bad
    if (labels.some((l) => l.code === b.code)) return problem(409, 'LABEL_CODE_EXISTS', 'Mã nhãn đã tồn tại')
    if ((b.is_active ?? true) && labels.filter((l) => l.is_active).length >= MAX_ACTIVE_LABELS) return problem(422, 'LIMIT_REACHED', `Tối đa ${MAX_ACTIVE_LABELS} nhãn đang bật`)
    const l: Label = {
      id: ++seq, code: b.code, name: b.name.trim(), description: b.description?.trim() || undefined, icon_key: b.icon_key, color_key: b.color_key ?? 'brand',
      kind: b.kind ?? 'MANUAL', auto_config: b.auto_config, sort_order: Math.max(0, ...labels.map((x) => x.sort_order)) + 1, is_system: false, is_active: b.is_active ?? true,
    }
    labels.push(l)
    sync()
    return HttpResponse.json(view(l), { status: 201 })
  }),
  // Đặt trước `/:id` để "order" không bị coi là id.
  http.put(`${API}/admin/labels/order`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const { ids } = (await request.json()) as { ids: number[] }
    ids.forEach((id, i) => {
      const l = labels.find((x) => x.id === id)
      if (l) l.sort_order = i + 1
    })
    sync()
    return new HttpResponse(null, { status: 204 })
  }),
  http.patch(`${API}/admin/labels/:id`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const l = labels.find((x) => String(x.id) === params.id)
    if (!l) return problem(404, 'NOT_FOUND', 'Không tìm thấy nhãn')
    const b = (await request.json()) as Partial<S['ProductLabelInput']>
    const bad = validate(b, false)
    if (bad) return bad
    if (b.is_active && !l.is_active && labels.filter((x) => x.is_active).length >= MAX_ACTIVE_LABELS) return problem(422, 'LIMIT_REACHED', `Tối đa ${MAX_ACTIVE_LABELS} nhãn đang bật`)
    // Không đổi code, kind của nhãn hệ thống (và không đổi code của mọi nhãn).
    if (b.name !== undefined) l.name = b.name.trim()
    if (b.description !== undefined) l.description = b.description.trim() || undefined
    if (b.icon_key !== undefined) l.icon_key = b.icon_key
    if (b.color_key !== undefined) l.color_key = b.color_key
    if (b.is_active !== undefined) l.is_active = b.is_active
    if (!l.is_system && b.kind !== undefined) l.kind = b.kind
    if (b.auto_config !== undefined) l.auto_config = b.auto_config
    sync()
    return HttpResponse.json(view(l))
  }),
  http.delete(`${API}/admin/labels/:id`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const i = labels.findIndex((x) => String(x.id) === params.id)
    if (i < 0) return problem(404, 'NOT_FOUND', 'Không tìm thấy nhãn')
    const l = labels[i]
    if (l.is_system) return problem(403, 'LABEL_SYSTEM', 'Nhãn hệ thống chỉ có thể tắt, không xóa')
    const n = productCount(l)
    const force = new URL(request.url).searchParams.get('force') === 'true'
    if (n > 0 && !force) return problem(409, 'LABEL_IN_USE', `Nhãn đang gán cho ${n} sản phẩm`, { meta: { product_count: n } })
    labels.splice(i, 1)
    for (const set of links.values()) set.delete(l.id)
    sync()
    return new HttpResponse(null, { status: 204 })
  }),
  http.post(`${API}/admin/labels/:id/assign`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const l = labels.find((x) => String(x.id) === params.id)
    if (!l) return problem(404, 'NOT_FOUND', 'Không tìm thấy nhãn')
    if (l.kind !== 'MANUAL') return problem(422, 'VALIDATION_ERROR', 'Nhãn tự động không gán tay được')
    const b = (await request.json()) as { mode: 'ADD' | 'REMOVE'; product_ids?: number[]; filter?: { brand_id?: number; category_id?: number; q?: string } }
    let target = products.filter((p) => b.product_ids?.includes(p.id!))
    if (!b.product_ids && b.filter) {
      const f = b.filter
      const q = (f.q ?? '').toLowerCase()
      target = products.filter((p) => (!f.brand_id || p.brand?.id === f.brand_id) && (!f.category_id || p.category?.id === f.category_id) && (!q || `${p.name} ${p.sku}`.toLowerCase().includes(q)))
    }
    if (b.mode === 'ADD') {
      const over = target.find((p) => !labelIdsOf(p).includes(l.id) && labelIdsOf(p).length >= MAX_LABELS_PER_PRODUCT)
      if (over) return problem(422, 'LIMIT_REACHED', `"${over.name}" đã có ${MAX_LABELS_PER_PRODUCT} nhãn`)
    }
    let affected = 0
    for (const p of target) {
      const set = links.get(p.id!) ?? new Set<number>()
      links.set(p.id!, set)
      if (b.mode === 'ADD' && !set.has(l.id)) (set.add(l.id), affected++)
      if (b.mode === 'REMOVE' && set.delete(l.id)) affected++
    }
    sync()
    return HttpResponse.json({ affected })
  }),
  http.put(`${API}/admin/products/:id/labels`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const p = products.find((x) => String(x.id) === params.id)
    if (!p) return problem(404, 'NOT_FOUND', 'Không tìm thấy sản phẩm')
    const { label_ids } = (await request.json()) as { label_ids: number[] }
    const manual = label_ids.filter((id) => labels.find((l) => l.id === id)?.kind === 'MANUAL')
    if (new Set(manual).size + (isAuto(p) ? 1 : 0) > MAX_LABELS_PER_PRODUCT) return problem(422, 'LIMIT_REACHED', `Tối đa ${MAX_LABELS_PER_PRODUCT} nhãn mỗi sản phẩm`)
    links.set(p.id!, new Set(manual))
    sync()
    return HttpResponse.json(p.labels ?? [])
  }),
  http.get(`${API}/admin/label-icons`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    return HttpResponse.json({ icons: LABEL_ICON_KEYS.map((key) => ({ key, name: LABEL_ICONS[key].name })), colors: LABEL_COLOR_KEYS })
  }),
]

/** id nhãn đang gán cho sản phẩm (cả AUTO) — dùng cho lọc theo nhãn ở /products mock. */
export const labelIdsForProduct = (p: S['Product']) => labelIdsOf(p)
