import { http, HttpResponse, delay, type HttpHandler } from 'msw'
import type { components } from '../schema'
// mock-imports (mỗi luồng thêm 1 dòng import bên dưới)
import { catalogHandlers } from './catalog'
import { suppliersHandlers } from './suppliers'
import { reportsHandlers } from './reports'
import { marketingHandlers } from './marketing'
import { settingsHandlers } from './settings'
import { ordersHandlers } from './orders'
import { customersAdminHandlers } from './customers-admin'
import { posHandlers } from './pos'
import { stocktakeHandlers } from './stocktake'
import { storeHandlers } from './store'
import { cashHandlers } from './cash'
import { purchasingHandlers } from './purchasing'
import { notifyHandlers } from './notify'
import { campaignsHandlers } from './campaigns'
import { hubHandlers } from './hub'
import { shiftHandlers } from './shift'
import { einvoiceHandlers } from './einvoice'
import { giftsHandlers } from './gifts'
import { labelIdsForProduct, labelsHandlers } from './labels'
import { MOCK_PASSWORD, batches, customers, daysLeft, fold, products, users } from './data'
import { API, SESSION_KEY, hideCost, page, problem, requireAuth, store, tokenFor } from './util'

type S = components['schemas']

const coreHandlers = [
  // ---------- auth ----------
  http.post(`${API}/auth/login`, async ({ request }) => {
    await delay(150)
    const body = (await request.json()) as { username?: string; password?: string }
    const u = users.find((x) => x.username === body.username)
    if (!u || body.password !== MOCK_PASSWORD) return problem(401, 'UNAUTHORIZED', 'Sai tên đăng nhập hoặc mật khẩu')
    store.set(SESSION_KEY, String(u.id))
    return HttpResponse.json({ access_token: tokenFor(u.id!), expires_in: 900, user: u })
  }),
  http.post(`${API}/auth/refresh`, async () => {
    await delay(80)
    const id = store.get(SESSION_KEY)
    const u = users.find((x) => String(x.id) === id)
    if (!u) return problem(401, 'UNAUTHORIZED', 'Phiên đăng nhập đã hết hạn')
    return HttpResponse.json({ access_token: tokenFor(u.id!), expires_in: 900, user: u })
  }),
  http.post(`${API}/auth/logout`, () => {
    store.del(SESSION_KEY)
    return new HttpResponse(null, { status: 204 })
  }),
  http.post(`${API}/auth/verify-pin`, async ({ request }) => {
    const body = (await request.json()) as { pin?: string; action?: S['ApprovalAction']; reason?: string }
    if (!body.action) return problem(422, 'VALIDATION_ERROR', 'Thiếu action', { errors: [{ field: 'action', message: 'Bắt buộc' }] })
    if ((body.action === 'BELOW_COST' || body.action === 'RETURN_OVER_WINDOW') && !body.reason?.trim())
      return problem(422, 'VALIDATION_ERROR', 'Cần nhập lý do', { errors: [{ field: 'reason', message: 'Bắt buộc' }] })
    if (body.pin !== '1234') return problem(401, 'UNAUTHORIZED', 'PIN không đúng')
    const owner = users.find((u) => u.role === 'OWNER')
    return HttpResponse.json({
      approval_token: `appr.${body.action}.${Date.now()}`,
      action: body.action,
      expires_at: new Date(Date.now() + 120_000).toISOString(),
      approver: { id: owner?.id, full_name: owner?.full_name },
    })
  }),

  // ---------- catalog ----------
  http.get(`${API}/products`, ({ request }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const url = new URL(request.url)
    const q = fold(url.searchParams.get('q') ?? '').trim()
    const brand = url.searchParams.get('brand_id')
    const cat = url.searchParams.get('category_id')
    const active = url.searchParams.get('is_active')
    const labelId = url.searchParams.get('label_id') // ngoài spec 0.6.1 (xem Spec issue TASK-S-02)
    let rows = products
    if (q) rows = rows.filter((p) => q.split(/\s+/).every((t) => fold(`${p.name} ${p.sku}`).includes(t)))
    if (brand) rows = rows.filter((p) => String(p.brand?.id) === brand)
    if (cat) rows = rows.filter((p) => String(p.category?.id) === cat)
    if (active) rows = rows.filter((p) => String(p.is_active) === active)
    if (labelId) rows = rows.filter((p) => labelIdsForProduct(p).includes(Number(labelId)))
    return HttpResponse.json(page(rows, url))
  }),
  http.get(`${API}/products/:id`, ({ request, params }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const p = products.find((x) => String(x.id) === params.id)
    return p ? HttpResponse.json(p) : problem(404, 'NOT_FOUND', 'Không tìm thấy sản phẩm')
  }),
  http.get(`${API}/pos/lookup`, ({ request }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const url = new URL(request.url)
    const barcode = url.searchParams.get('barcode')
    const q = fold(url.searchParams.get('q') ?? '').trim()
    const items: S['SellableUnit'][] = []
    for (const p of products) {
      const nearest = batches
        .filter((b) => b.product_id === p.id && !b.is_blocked && (b.qty_on_hand ?? 0) > 0)
        .map((b) => b.expiry_date)
        .sort()[0] ?? null
      for (const u of p.units ?? []) {
        const hit = barcode
          ? u.barcodes?.includes(barcode)
          : q && q.split(/\s+/).every((t) => fold(`${p.name} ${p.sku} ${u.name}`).includes(t))
        if (hit)
          items.push({
            unit_id: u.id, product_id: p.id, product_name: p.name, unit_name: u.name, factor: u.factor,
            price: u.price, available_base_qty: p.stock?.on_hand ?? 0, nearest_expiry: nearest, image_url: null,
          })
      }
    }
    if (barcode && items.length === 0) return problem(404, 'NOT_FOUND', 'Không tìm thấy mã vạch')
    return HttpResponse.json({ items: items.slice(0, 20) })
  }),

  // ---------- inventory ----------
  http.get(`${API}/inventory/batches`, ({ request }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const url = new URL(request.url)
    const pid = url.searchParams.get('product_id')
    const before = url.searchParams.get('expiry_before')
    let rows = batches
    if (pid) rows = rows.filter((b) => String(b.product_id) === pid)
    if (before) rows = rows.filter((b) => b.expiry_date && b.expiry_date < before)
    return HttpResponse.json({ items: hideCost(rows, a.user.role) })
  }),
  http.get(`${API}/inventory/alerts`, ({ request }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const low_stock = products
      .filter((p) => (p.stock?.on_hand ?? 0) < (p.min_stock ?? 0))
      .map((p) => ({ product_id: p.id, name: p.name, available_base_qty: p.stock?.on_hand ?? 0, min_stock: p.min_stock }))
    const near_expiry = hideCost(
      batches
        .filter((b) => (b.qty_on_hand ?? 0) > 0)
        .map((b) => {
          const d = daysLeft(b.expiry_date) ?? 9999
          const bucket = d < 0 ? 'EXPIRED' : d < 90 ? 'LT_90' : d < 180 ? 'LT_180' : null
          return { ...b, days_left: d, bucket }
        })
        .filter((b) => b.bucket !== null) as (S['Batch'] & { bucket: 'EXPIRED' | 'LT_90' | 'LT_180'; days_left: number })[],
      a.user.role,
    ).sort((x, y) => x.days_left - y.days_left)
    return HttpResponse.json({ low_stock, near_expiry })
  }),

  // ---------- customers ----------
  http.get(`${API}/customers`, ({ request }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const url = new URL(request.url)
    const q = fold(url.searchParams.get('q') ?? '')
    const rows = q ? customers.filter((c) => fold(`${c.name} ${c.phone} ${c.code}`).includes(q)) : customers
    return HttpResponse.json(page(rows, url))
  }),
]

/**
 * Handler theo domain do từng luồng thêm (mỗi luồng 1 file <domain>.ts + 1 dòng ở đây).
 * Xem frontend/CONTRIBUTING-AGENTS.md.
 */
const extraHandlers: HttpHandler[] = [
  ...hubHandlers, // trước campaignsHandlers (xem hub.ts)
  ...campaignsHandlers,
  ...shiftHandlers,
  ...einvoiceHandlers,
  // Admin lô B: đặt TRƯỚC catalogHandlers để ghi đè /suppliers & /reports/sales sơ sài của F-02.
  ...giftsHandlers,
  ...suppliersHandlers,
  ...cashHandlers,
  ...purchasingHandlers,
  ...reportsHandlers,
  ...marketingHandlers,
  ...labelsHandlers,
  ...settingsHandlers,
  ...ordersHandlers,
  ...notifyHandlers,
  ...customersAdminHandlers,
  ...catalogHandlers,
  ...posHandlers,
  ...stocktakeHandlers,
  ...storeHandlers,
]

export const handlers = [...extraHandlers, ...coreHandlers]
