import { http, HttpResponse, delay } from 'msw'
import type { components } from '../schema'
import { batches, products } from './data'
import { API, problem, requireAuth } from './util'

type S = components['schemas']
type Input = S['ProductInput']

/** Host giả cho presigned PUT (R2) — MSW chặn để upload ảnh chạy được khi chưa có backend. */
export const MOCK_R2_HOST = 'https://mock-r2.symaishop.test'

const WRITE_ROLES = ['OWNER']
const RECEIPT_ROLES = ['OWNER', 'STAFF']

function err(status: 409 | 422, code: 'CONFLICT' | 'VALIDATION_ERROR', title: string, errors: { field: string; message: string }[]) {
  return problem(status, code, title, { errors })
}

/** Kiểm tra ProductInput giống backend: đúng 1 đơn vị gốc factor=1, mã vạch/SKU không trùng. */
function checkProduct(body: Input, selfId?: number) {
  const errors: { field: string; message: string }[] = []
  if (!body.sku?.trim()) errors.push({ field: 'sku', message: 'Bắt buộc nhập SKU' })
  if (!body.name?.trim()) errors.push({ field: 'name', message: 'Bắt buộc nhập tên sản phẩm' })
  const units = body.units ?? []
  const bases = units.filter((u) => u.is_base)
  if (bases.length !== 1 || bases[0].factor !== 1)
    errors.push({ field: 'units', message: 'Phải có đúng 1 đơn vị gốc với quy đổi = 1' })
  units.forEach((u, i) => {
    if (!(u.factor >= 1)) errors.push({ field: `units.${i}.factor`, message: 'Quy đổi phải ≥ 1' })
    if (!(u.price >= 0)) errors.push({ field: `units.${i}.price`, message: 'Giá không hợp lệ' })
  })
  if (errors.length) return err(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', errors)

  const dup: { field: string; message: string }[] = []
  if (products.some((p) => p.id !== selfId && p.sku?.toLowerCase() === body.sku.trim().toLowerCase()))
    dup.push({ field: 'sku', message: 'SKU đã tồn tại' })
  units.forEach((u, i) =>
    (u.barcodes ?? []).forEach((code) => {
      const used = products.some((p) => p.id !== selfId && p.units?.some((x) => x.barcodes?.includes(code)))
      if (used) dup.push({ field: `units.${i}.barcodes`, message: `Mã vạch ${code} đã gắn với sản phẩm khác` })
    }),
  )
  return dup.length ? err(409, 'CONFLICT', 'Trùng dữ liệu', dup) : null
}

function refs(input: Input) {
  const all = products
  const brand = all.map((p) => p.brand).find((b) => b?.id === input.brand_id)
  const category = all.map((p) => p.category).find((c) => c?.id === input.category_id)
  return { brand, category }
}

let unitSeq = 1000
function applyInput(p: S['Product'], body: Input) {
  const { brand, category } = refs(body)
  const old = p.units ?? []
  p.sku = body.sku.trim()
  p.name = body.name.trim()
  p.slug = p.sku.toLowerCase()
  p.brand = brand ?? p.brand
  p.category = category ?? p.category
  p.age_ranges = (body.age_ranges ?? []) as S['Product']['age_ranges']
  p.size_label = body.size_label || null
  p.base_unit_name = body.base_unit_name
  p.tags = (body.tags ?? []) as S['Product']['tags']
  p.min_stock = body.min_stock ?? 0
  p.track_expiry = body.track_expiry ?? true
  ;(p as S['Product'] & { description?: string }).description = body.description ?? ''
  p.units = body.units.map((u) => ({
    id: u.id && old.some((o) => o.id === u.id) ? u.id : ++unitSeq,
    name: u.name,
    factor: u.factor,
    is_base: !!u.is_base,
    price: u.price,
    web_price: u.web_price ?? null,
    compare_at_price: null,
    barcodes: u.barcodes ?? [],
  }))
}

// ---------- phiếu nhập (in-memory) ----------
type ReceiptItem = NonNullable<S['GoodsReceiptInput']['items']>[number]
interface Receipt {
  id: number
  code: string
  status: 'DRAFT' | 'COMPLETED'
  supplier_id?: number
  note?: string
  paid_amount?: number
  items: ReceiptItem[]
  total_amount: number
}
const receipts: Receipt[] = []
const createKeys = new Map<string, Receipt>()

export const suppliers: S['Supplier'][] = [
  { id: 1, code: 'NCC001', name: 'Công ty Sữa Việt Nhật', phone: '0281234567', address: 'Q.7, TP.HCM', debt_balance: 12500000 },
  { id: 2, code: 'NCC002', name: 'Đại lý Bỉm Bé Yêu', phone: '0287654321', address: null, debt_balance: 0 },
  { id: 3, code: 'NCC003', name: 'Nhập khẩu Mẹ & Bé', phone: null, address: 'Hà Nội', debt_balance: 3200000 },
]

function findUnit(unitId: number | undefined) {
  for (const p of products) {
    const u = p.units?.find((x) => x.id === unitId)
    if (u) return { p, u }
  }
  return null
}

function validateReceipt(items: ReceiptItem[], strictExpiry: boolean) {
  const errors: { field: string; message: string }[] = []
  if (items.length === 0) errors.push({ field: 'items', message: 'Phiếu nhập cần ít nhất 1 dòng' })
  items.forEach((it, i) => {
    const hit = findUnit(it.unit_id)
    if (!hit) return errors.push({ field: `items.${i}.unit_id`, message: 'Đơn vị không tồn tại' })
    if (!(it.qty >= 1)) errors.push({ field: `items.${i}.qty`, message: 'Số lượng phải ≥ 1' })
    if (!(it.unit_cost >= 0)) errors.push({ field: `items.${i}.unit_cost`, message: 'Giá nhập không hợp lệ' })
    if (strictExpiry && hit.p.track_expiry && !it.expiry_date)
      errors.push({ field: `items.${i}.expiry_date`, message: 'Sản phẩm theo dõi HSD: bắt buộc nhập hạn dùng' })
  })
  return errors
}

export function completeReceipt(r: Receipt) {
  if (r.status === 'COMPLETED') return
  for (const it of r.items) {
    const { p, u } = findUnit(it.unit_id)!
    const base = it.qty * (u.factor ?? 1)
    const code = (it.batch_code ?? '').trim()
    const exp = it.expiry_date ?? null
    let b = batches.find(
      (x) => x.product_id === p.id && (x.batch_code ?? '').toLowerCase() === code.toLowerCase() && (x.expiry_date ?? null) === exp,
    )
    if (b) b.qty_on_hand = (b.qty_on_hand ?? 0) + base
    else {
      b = {
        id: Math.max(0, ...batches.map((x) => x.id ?? 0)) + 1,
        product_id: p.id,
        product_name: p.name,
        batch_code: code || `${r.code}-${p.sku}`,
        expiry_date: exp,
        qty_on_hand: base,
        unit_cost: Math.round(it.unit_cost / (u.factor ?? 1)),
        is_blocked: false,
      }
      batches.push(b)
    }
    p.stock = { reserved: p.stock?.reserved ?? 0, on_hand: (p.stock?.on_hand ?? 0) + base }
  }
  r.status = 'COMPLETED'
}

export const catalogHandlers = [
  http.post(`${API}/products`, async ({ request }) => {
    const a = requireAuth(request, WRITE_ROLES)
    if (a.error) return a.error
    await delay(120)
    const body = (await request.json()) as Input
    const bad = checkProduct(body)
    if (bad) return bad
    const p = { id: Math.max(0, ...products.map((x) => x.id ?? 0)) + 1, images: [], stock: { on_hand: 0, reserved: 0 }, is_active: true, is_web_visible: true } as S['Product']
    applyInput(p, body)
    products.push(p)
    return HttpResponse.json(p, { status: 201 })
  }),
  http.put(`${API}/products/:id`, async ({ request, params }) => {
    const a = requireAuth(request, WRITE_ROLES)
    if (a.error) return a.error
    await delay(120)
    const p = products.find((x) => String(x.id) === params.id)
    if (!p) return problem(404, 'NOT_FOUND', 'Không tìm thấy sản phẩm')
    const body = (await request.json()) as Input
    const bad = checkProduct(body, p.id)
    if (bad) return bad
    applyInput(p, body)
    return HttpResponse.json(p)
  }),
  http.post(`${API}/products/:id/images/presign`, async ({ request, params }) => {
    const a = requireAuth(request, WRITE_ROLES)
    if (a.error) return a.error
    const p = products.find((x) => String(x.id) === params.id)
    if (!p) return problem(404, 'NOT_FOUND', 'Không tìm thấy sản phẩm')
    const body = (await request.json().catch(() => ({}))) as { sizes?: number[] }
    const stamp = Date.now()
    const uploads = (body.sizes ?? [400, 1200]).map((size) => {
      const key = `products/${p.id}/${stamp}-${size}.webp`
      p.images = [...(p.images ?? []), { url: `${MOCK_R2_HOST}/${key}`, w: size }]
      return { size, key, put_url: `${MOCK_R2_HOST}/${key}?sig=mock` }
    })
    return HttpResponse.json({ uploads })
  }),
  http.put(`${MOCK_R2_HOST}/*`, () => new HttpResponse(null, { status: 200 })),

  http.get(`${API}/suppliers`, ({ request }) => {
    const a = requireAuth(request, RECEIPT_ROLES)
    if (a.error) return a.error
    return HttpResponse.json({ items: suppliers })
  }),
  http.post(`${API}/inventory/receipts`, async ({ request }) => {
    const a = requireAuth(request, RECEIPT_ROLES)
    if (a.error) return a.error
    const key = request.headers.get('Idempotency-Key')
    if (!key) return problem(422, 'VALIDATION_ERROR', 'Thiếu Idempotency-Key')
    const seen = createKeys.get(key)
    if (seen) return HttpResponse.json(seen, { status: 201 })
    await delay(120)
    const body = (await request.json()) as S['GoodsReceiptInput']
    const errors = validateReceipt(body.items ?? [], false)
    if (errors.length) return err(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', errors)
    const id = receipts.length + 1
    const r: Receipt = {
      id,
      code: `PN${String(id).padStart(6, '0')}`,
      status: 'DRAFT',
      supplier_id: body.supplier_id,
      note: body.note,
      paid_amount: body.paid_amount,
      items: body.items,
      total_amount: body.items.reduce((s, it) => s + it.qty * it.unit_cost, 0),
    }
    receipts.push(r)
    createKeys.set(key, r)
    return HttpResponse.json(r, { status: 201 })
  }),
  http.post(`${API}/inventory/receipts/:id/complete`, async ({ request, params }) => {
    const a = requireAuth(request, RECEIPT_ROLES)
    if (a.error) return a.error
    await delay(150)
    const r = receipts.find((x) => String(x.id) === params.id)
    if (!r) return problem(404, 'NOT_FOUND', 'Không tìm thấy phiếu nhập')
    const errors = validateReceipt(r.items, true)
    if (errors.length) return err(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', errors)
    completeReceipt(r) // idempotent: phiếu đã COMPLETED thì giữ nguyên
    return HttpResponse.json(r)
  }),

  // ---------- Dashboard KPI (số giả hợp lý, đúng hình dạng spec) ----------
  http.get(`${API}/reports/sales`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const rows: { key: string; orders: number; revenue: number; cogs?: number; gross_profit?: number }[] = [
      { key: 'POS', orders: 23, revenue: 18450000, cogs: 14760000, gross_profit: 3690000 },
      { key: 'WEB', orders: 4, revenue: 3280000, cogs: 2620000, gross_profit: 660000 },
    ]
    return HttpResponse.json({
      rows: a.user.role === 'OWNER' ? rows : rows.map(({ cogs: _c, gross_profit: _g, ...r }) => r),
    })
  }),
  http.get(`${API}/orders`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const url = new URL(request.url)
    const web: S['Order'][] = [101, 102, 103].map((id) => ({ id, code: `SM26120${id}`, channel: 'WEB', status: 'NEW' }))
    const ch = url.searchParams.get('channel')
    const st = url.searchParams.get('status')
    const items = web.filter((o) => (!ch || o.channel === ch) && (!st || o.status === st))
    return HttpResponse.json({ items, next_cursor: null })
  }),
]
