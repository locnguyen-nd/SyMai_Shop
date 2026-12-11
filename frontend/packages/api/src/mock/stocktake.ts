import { http, HttpResponse, delay } from 'msw'
import type { components } from '../schema'
import { batches, products } from './data'
import { API, problem, requireAuth, store } from './util'

type S = components['schemas']
type Scope = { all?: boolean; category_ids?: number[]; brand_ids?: number[] }

/**
 * Mock kiểm kho (F-11) bám schema stocktakes / stocktake_snapshot / stocktake_counts / stocktake_scans.
 * Trạng thái lưu localStorage (cùng origin dùng chung giữa các tab = "2 máy đếm song song"),
 * mỗi request đọc-ghi lại nên không có cache lệch giữa tab.
 */
interface SnapLine {
  batch_id: number
  product_id: number
  product_name: string
  batch_code: string
  expiry_date: string | null
  qty_snapshot: number
  moved_since: number
  unit_cost: number
}
interface CountRow {
  id: number
  product_id: number
  product_name: string
  batch_id: number | null
  batch_code: string
  expiry_date: string | null
  counted_qty: number
  unit_cost: number
}
interface StRow {
  id: number
  code: string
  name: string
  status: S['Stocktake']['status']
  scope: Scope
  uncounted_rule: 'KEEP' | 'ZERO'
  snapshot_at: string
  created_by: number
  lines: SnapLine[]
  counts: CountRow[]
  /** client_scan_id đã áp dụng (idempotent). */
  seen: string[]
}
interface DB {
  seq: number
  countSeq: number
  items: StRow[]
  /** Ghi đè tồn lô sau APPLY (để tải lại trang vẫn giữ). */
  batchQty: Record<string, number>
  newBatches: S['Batch'][]
}

const KEY = 'symai.mock.stocktakes.v1'
const load = (): DB => {
  const raw = store.get(KEY)
  return raw ? (JSON.parse(raw) as DB) : { seq: 0, countSeq: 0, items: [], batchQty: {}, newBatches: [] }
}
const save = (db: DB) => store.set(KEY, JSON.stringify(db))

function syncProductStock(productId: number) {
  const p = products.find((x) => x.id === productId)
  if (!p) return
  const sum = batches.filter((b) => b.product_id === productId).reduce((s, b) => s + (b.qty_on_hand ?? 0), 0)
  p.stock = { ...(p.stock ?? { reserved: 0 }), on_hand: sum }
}

function restoreOverrides() {
  const db = load()
  for (const nb of db.newBatches) if (!batches.some((b) => b.id === nb.id)) batches.push(nb)
  const touched = new Set<number>()
  for (const [id, qty] of Object.entries(db.batchQty)) {
    const b = batches.find((x) => x.id === Number(id))
    if (b) {
      b.qty_on_hand = qty
      if (b.product_id) touched.add(b.product_id)
    }
  }
  touched.forEach(syncProductStock)
}
restoreOverrides()

export function inScope(scope: Scope, productId: number): boolean {
  if (scope.all) return true
  const p = products.find((x) => x.id === productId)
  if (!p) return false
  return !!(
    (p.category?.id != null && scope.category_ids?.includes(p.category.id)) ||
    (p.brand?.id != null && scope.brand_ids?.includes(p.brand.id))
  )
}

/** Biến động giả lập sau snapshot (đã bán trong lúc đếm): lô có id%3==1 và tồn ≥ 2 → -1. */
export function simulateMoved(batchId: number, qty: number): number {
  return batchId % 3 === 1 && qty >= 2 ? -1 : 0
}

/** Công thức J-03: dự kiến = snapshot + biến động; lệch = đếm − dự kiến (null nếu chưa đếm). */
export function calcLine(qtySnapshot: number, movedSince: number, counted: number | null, unitCost: number | null) {
  const expected = qtySnapshot + movedSince
  const variance = counted == null ? null : counted - expected
  return { expected_qty: expected, variance, variance_value: variance == null || unitCost == null ? null : variance * unitCost }
}

function progress(st: StRow) {
  const countedIds = new Set(st.counts.filter((c) => c.batch_id != null).map((c) => c.batch_id))
  const lines = st.lines.length + st.counts.filter((c) => c.batch_id == null).length
  const counted = st.lines.filter((l) => countedIds.has(l.batch_id)).length + st.counts.filter((c) => c.batch_id == null).length
  return { lines, counted }
}

function toDto(st: StRow): S['Stocktake'] {
  return { id: st.id, code: st.code, name: st.name, status: st.status, scope: st.scope as unknown as S['Stocktake']['scope'], snapshot_at: st.snapshot_at, progress: progress(st) }
}

function varianceLines(st: StRow, role: string): (S['VarianceLine'] & { unit_cost?: number })[] {
  const out: (S['VarianceLine'] & { unit_cost?: number })[] = []
  for (const l of st.lines) {
    const c = st.counts.find((x) => x.batch_id === l.batch_id)
    out.push({
      product_id: l.product_id, product_name: l.product_name, batch_id: l.batch_id, batch_code: l.batch_code,
      expiry_date: l.expiry_date, qty_snapshot: l.qty_snapshot, moved_since: l.moved_since,
      counted_qty: c ? c.counted_qty : null, unit_cost: l.unit_cost,
      ...calcLine(l.qty_snapshot, l.moved_since, c ? c.counted_qty : null, l.unit_cost),
    })
  }
  for (const c of st.counts.filter((x) => x.batch_id == null)) {
    out.push({
      product_id: c.product_id, product_name: c.product_name, batch_id: null, batch_code: c.batch_code,
      expiry_date: c.expiry_date, qty_snapshot: 0, moved_since: 0, counted_qty: c.counted_qty, unit_cost: c.unit_cost,
      ...calcLine(0, 0, c.counted_qty, c.unit_cost),
    })
  }
  return role === 'STAFF'
    ? out.map(({ unit_cost: _c, ...r }) => ({ ...r, variance_value: null }))
    : out
}

const findUnit = (unitId: number) => {
  for (const p of products) {
    const u = p.units?.find((x) => x.id === unitId)
    if (u) return { p, u }
  }
  return undefined
}

const today = () => new Date().toISOString().slice(0, 10).replace(/-/g, '').slice(2)

export const stocktakeHandlers = [
  http.get(`${API}/inventory/stocktakes`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const u = new URL(request.url)
    const status = u.searchParams.get('status')
    const all = load().items.filter((s) => !status || s.status === status).map(toDto).reverse()
    const lim = u.searchParams.get('limit')
    if (!lim) return HttpResponse.json({ items: all, next_cursor: null })
    const start = Number(u.searchParams.get('cursor') ?? 0)
    const end = start + Number(lim)
    return HttpResponse.json({ items: all.slice(start, end), next_cursor: end < all.length ? String(end) : null })
  }),

  http.post(`${API}/inventory/stocktakes`, async ({ request }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    await delay(100)
    const body = (await request.json()) as { name?: string; scope?: Scope }
    const scope = body.scope ?? {}
    if (!body.name?.trim()) return problem(422, 'VALIDATION_ERROR', 'Thiếu tên phiên', { errors: [{ field: 'name', message: 'Nhập tên phiên kiểm' }] })
    if (!scope.all && !scope.category_ids?.length && !scope.brand_ids?.length)
      return problem(422, 'VALIDATION_ERROR', 'Chưa chọn phạm vi', { errors: [{ field: 'scope', message: 'Chọn nhóm/hãng hoặc toàn bộ kho' }] })
    const db = load()
    const lines: SnapLine[] = batches
      .filter((b) => b.product_id != null && inScope(scope, b.product_id))
      .map((b) => ({
        batch_id: b.id!, product_id: b.product_id!, product_name: b.product_name ?? '', batch_code: b.batch_code ?? '',
        expiry_date: b.expiry_date ?? null, qty_snapshot: b.qty_on_hand ?? 0,
        moved_since: simulateMoved(b.id!, b.qty_on_hand ?? 0), unit_cost: b.unit_cost ?? 0,
      }))
    // BR-16: 1 SP chỉ thuộc 1 phiên COUNTING
    const busy = db.items.find((s) => s.status === 'COUNTING' && s.lines.some((l) => lines.some((n) => n.product_id === l.product_id)))
    if (busy) return problem(409, 'CONFLICT', `Có sản phẩm đang thuộc phiên ${busy.code} (đang đếm)`)
    db.seq += 1
    const st: StRow = {
      id: db.seq, code: `KK${today()}${String(db.seq).padStart(4, '0')}`, name: body.name.trim(), status: 'COUNTING', scope,
      uncounted_rule: 'KEEP', snapshot_at: new Date().toISOString(), created_by: a.user.id!, lines, counts: [], seen: [],
    }
    db.items.push(st)
    save(db)
    return HttpResponse.json(toDto(st), { status: 201 })
  }),

  http.get(`${API}/inventory/stocktakes/:id`, ({ request, params }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const st = load().items.find((s) => String(s.id) === params.id)
    return st ? HttpResponse.json(toDto(st)) : problem(404, 'NOT_FOUND', 'Không tìm thấy phiên kiểm')
  }),

  http.post(`${API}/inventory/stocktakes/:id/scans`, async ({ request, params }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const body = (await request.json()) as {
      client_scan_id?: string; unit_id?: number; batch_id?: number | null; batch_code?: string; expiry_date?: string; qty?: number
    }
    const db = load()
    const st = db.items.find((s) => String(s.id) === params.id)
    if (!st) return problem(404, 'NOT_FOUND', 'Không tìm thấy phiên kiểm')
    if (!body.client_scan_id || !body.unit_id || !Number.isInteger(body.qty) || body.qty === 0)
      return problem(422, 'VALIDATION_ERROR', 'Dữ liệu quét không hợp lệ')
    if (st.status !== 'COUNTING') return problem(409, 'STOCKTAKE_NOT_COUNTING', 'Phiên kiểm đã khóa đếm')
    const found = findUnit(body.unit_id)
    if (!found || found.p.id == null || !inScope(st.scope, found.p.id))
      return problem(409, 'PRODUCT_OUT_OF_SCOPE', 'Sản phẩm không thuộc phạm vi phiên kiểm')
    const pid = found.p.id
    const base = body.qty! * (found.u.factor ?? 1)

    // Xác định dòng đếm theo (SP, lô, HSD)
    let batchId: number | null = body.batch_id ?? null
    let code = body.batch_code ?? ''
    let expiry = body.expiry_date ?? null
    let cost = 0
    if (batchId != null) {
      const l = st.lines.find((x) => x.batch_id === batchId && x.product_id === pid)
      if (!l) return problem(409, 'PRODUCT_OUT_OF_SCOPE', 'Lô không thuộc phiên kiểm')
      code = l.batch_code
      expiry = l.expiry_date
      cost = l.unit_cost
    } else {
      if (!code.trim()) return problem(422, 'VALIDATION_ERROR', 'Lô mới cần số lô', { errors: [{ field: 'batch_code', message: 'Nhập số lô' }] })
      if (found.p.track_expiry && !expiry)
        return problem(422, 'VALIDATION_ERROR', 'Lô mới cần HSD', { errors: [{ field: 'expiry_date', message: 'Nhập HSD' }] })
      const same = st.lines.find((l) => l.product_id === pid && l.batch_code === code && l.expiry_date === expiry)
      if (same) {
        batchId = same.batch_id
        cost = same.unit_cost
      } else {
        const sib = st.lines.find((l) => l.product_id === pid)
        cost = sib?.unit_cost ?? 0
      }
    }
    let row = st.counts.find((c) => c.product_id === pid && c.batch_id === batchId && c.batch_code === code && c.expiry_date === expiry)
    if (st.seen.includes(body.client_scan_id)) {
      // Trùng client_scan_id: trả kết quả hiện tại, KHÔNG cộng lần nữa.
      const l = batchId != null ? st.lines.find((x) => x.batch_id === batchId) : undefined
      return HttpResponse.json({
        count_id: row?.id ?? 0, counted_qty: row?.counted_qty ?? 0, expected_qty: l ? l.qty_snapshot + l.moved_since : 0,
      })
    }
    if (!row) {
      db.countSeq += 1
      row = { id: db.countSeq, product_id: pid, product_name: found.p.name ?? '', batch_id: batchId, batch_code: code, expiry_date: expiry, counted_qty: 0, unit_cost: cost }
      st.counts.push(row)
    }
    row.counted_qty = Math.max(0, row.counted_qty + base) // CHECK counted_qty >= 0
    st.seen.push(body.client_scan_id)
    save(db)
    const l = batchId != null ? st.lines.find((x) => x.batch_id === batchId) : undefined
    return HttpResponse.json({ count_id: row.id, counted_qty: row.counted_qty, expected_qty: l ? l.qty_snapshot + l.moved_since : 0 })
  }),

  http.get(`${API}/inventory/stocktakes/:id/variance`, ({ request, params }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const st = load().items.find((s) => String(s.id) === params.id)
    if (!st) return problem(404, 'NOT_FOUND', 'Không tìm thấy phiên kiểm')
    const filter = new URL(request.url).searchParams.get('filter') ?? 'all'
    const all = varianceLines(st, a.user.role!)
    const items = all.filter((l) => {
      if (filter === 'over') return (l.variance ?? 0) > 0
      if (filter === 'short') return (l.variance ?? 0) < 0
      if (filter === 'uncounted') return l.counted_qty == null
      if (filter === 'matched') return l.variance === 0
      return true
    })
    const cost = a.user.role !== 'STAFF'
    const sum = (sign: 1 | -1) => all.reduce((s, l) => s + ((l.variance ?? 0) * sign > 0 ? Math.abs(l.variance_value ?? 0) : 0), 0)
    return HttpResponse.json({
      summary: { lines: all.length, counted: all.filter((l) => l.counted_qty != null).length, over_value: cost ? sum(1) : 0, short_value: cost ? sum(-1) : 0 },
      items: items.map(({ unit_cost: _c, ...r }) => r),
    })
  }),

  http.post(`${API}/inventory/stocktakes/:id/submit`, ({ request, params }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const db = load()
    const st = db.items.find((s) => String(s.id) === params.id)
    if (!st) return problem(404, 'NOT_FOUND', 'Không tìm thấy phiên kiểm')
    if (st.status !== 'COUNTING') return problem(409, 'INVALID_TRANSITION', 'Phiên không ở trạng thái đang đếm')
    st.status = 'REVIEW'
    save(db)
    return HttpResponse.json(toDto(st))
  }),

  http.post(`${API}/inventory/stocktakes/:id/apply`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    if (!request.headers.get('Idempotency-Key')) return problem(422, 'VALIDATION_ERROR', 'Thiếu Idempotency-Key')
    const db = load()
    const st = db.items.find((s) => String(s.id) === params.id)
    if (!st) return problem(404, 'NOT_FOUND', 'Không tìm thấy phiên kiểm')
    if (st.status === 'APPLIED') return HttpResponse.json(toDto(st)) // gửi lại cùng key
    if (st.status !== 'REVIEW') return problem(409, 'INVALID_TRANSITION', 'Phiên chưa gửi duyệt')
    const body = (await request.json().catch(() => ({}))) as { uncounted_rule?: 'KEEP' | 'ZERO' }
    const rule = body.uncounted_rule === 'ZERO' ? 'ZERO' : 'KEEP'
    const touched = new Set<number>()
    for (const l of st.lines) {
      const b = batches.find((x) => x.id === l.batch_id)
      const c = st.counts.find((x) => x.batch_id === l.batch_id)
      if (!b) continue
      if (c) b.qty_on_hand = c.counted_qty
      else if (rule === 'ZERO') b.qty_on_hand = 0
      else continue
      db.batchQty[String(b.id)] = b.qty_on_hand ?? 0
      touched.add(l.product_id)
    }
    for (const c of st.counts.filter((x) => x.batch_id == null)) {
      const id = Math.max(0, ...batches.map((b) => b.id ?? 0)) + 1
      const nb: S['Batch'] = {
        id, product_id: c.product_id, product_name: c.product_name, batch_code: c.batch_code, expiry_date: c.expiry_date,
        qty_on_hand: c.counted_qty, unit_cost: c.unit_cost, is_blocked: false,
      }
      batches.push(nb)
      db.newBatches.push(nb)
      touched.add(c.product_id)
    }
    touched.forEach(syncProductStock)
    st.status = 'APPLIED'
    st.uncounted_rule = rule
    save(db)
    return HttpResponse.json(toDto(st))
  }),
]
