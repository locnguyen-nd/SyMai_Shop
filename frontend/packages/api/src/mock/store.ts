import { http, HttpResponse, delay } from 'msw'
import type { components } from '../schema'
import { catalogQuery, stock, storeProducts, unitIndex } from './store-data'
import { homePayload, loyaltyLookup, pageBySlug, postSummaries, postsAll, promotions, redeemLimit, validateVoucher, vouchers } from './store-content'
import { applyPromotions, commitGifts, type ApplyResult } from './gifts-data'
import { API, problem } from './util'

type S = components['schemas']

/** Mock Storefront công khai (F-04): /store/catalog, /store/products/{slug}, /store/orders, /store/orders/lookup, /store/home. Dữ liệu ở ./store-data.ts */

const orders = new Map<string, { body: StoreOrderBody; res: Record<string, unknown>; gifts: ApplyResult['gifts'] }>()
const byKey = new Map<string, Record<string, unknown>>()
let seq = 12

type StoreOrderBody = S['StoreOrderInput']

// Đơn mẫu có quà tặng để thử tra cứu (mã SM2612080099, 4 số cuối SĐT 5678): 2 lon Meiji số 0 → tặng 1 hộp sữa nước Meiji.
orders.set('SM2612080099', {
  body: { name: 'Chị Hoa', phone: '0912345678', fulfillment: 'PICKUP', payment_method: 'COD', items: [{ unit_id: 101, qty: 2 }], turnstile_token: 'seed' } as StoreOrderBody,
  res: { code: 'SM2612080099', total: 1040000 },
  gifts: [{ promotion_id: 1, promotion_name: 'Mua 2 lon Meiji số 0 tặng 1 hộp sữa nước Meiji', product_id: 8, product_name: 'Sữa nước Meiji 180ml', unit_id: 111, unit_name: 'Hộp', qty: 1, image_url: null }],
})

const BANK = { bank_bin: '970436', account_no: '0123456789', account_name: 'SY MAI SHOP' }

function newCode() {
  const d = new Date()
  const yy = String(d.getFullYear()).slice(2)
  const mm = String(d.getMonth() + 1).padStart(2, '0')
  const dd = String(d.getDate()).padStart(2, '0')
  return `SM${yy}${mm}${dd}${String(++seq).padStart(4, '0')}`
}

export const storeHandlers = [
  http.get(`${API}/store/catalog`, async ({ request }) => {
    await delay(60)
    return HttpResponse.json(catalogQuery(new URL(request.url).searchParams))
  }),

  // /store/availability (openapi 0.6.x): giá/tồn/flash tươi theo slug, CDN cache 60s.
  http.get(`${API}/store/availability`, ({ request }) => {
    const slugs = (new URL(request.url).searchParams.get('slugs') ?? '').split(',').filter(Boolean)
    if (slugs.length === 0 || slugs.length > 50) return problem(422, 'VALIDATION_ERROR', 'slugs: 1–50 slug', { errors: [{ field: 'slugs', message: 'Tối đa 50 slug' }] })
    const items = storeProducts()
      .filter((p) => slugs.includes(p.slug!))
      .map((p) => ({
        slug: p.slug,
        units: (p.units ?? []).map((u) => ({ unit_id: u.unit_id, price: u.price, compare_at_price: u.compare_at_price ?? null, in_stock: u.in_stock })),
        flash: p.flash ? { ...p.flash, server_now: new Date().toISOString() } : null,
        far_expiry_label: p.far_expiry_label ?? null,
        labels: p.labels ?? [],
      }))
    return HttpResponse.json({ items, server_now: new Date().toISOString() })
  }),

  http.get(`${API}/store/products/:slug`, ({ params }) => {
    const p = storeProducts().find((x) => x.slug === params.slug)
    return p ? HttpResponse.json(p) : problem(404, 'NOT_FOUND', 'Không tìm thấy sản phẩm')
  }),

  http.get(`${API}/store/home`, () => HttpResponse.json(homePayload())),

  http.post(`${API}/store/orders`, async ({ request }) => {
    await delay(200)
    const key = request.headers.get('Idempotency-Key')
    if (!key) return problem(422, 'VALIDATION_ERROR', 'Thiếu Idempotency-Key')
    const cached = byKey.get(key)
    if (cached) return HttpResponse.json(cached, { status: 201 })
    storeProducts() // đảm bảo unitIndex/stock đã nạp
    const body = (await request.json()) as StoreOrderBody
    const errors: { field: string; message: string }[] = []
    if (!body.turnstile_token) errors.push({ field: 'turnstile_token', message: 'Chưa xác minh chống spam' })
    if (!body.name?.trim()) errors.push({ field: 'name', message: 'Vui lòng nhập họ tên' })
    if (!/^(0|\+?84)[35789][0-9]{8}$/.test((body.phone ?? '').replace(/\s/g, ''))) errors.push({ field: 'phone', message: 'Số điện thoại không hợp lệ' })
    if (body.fulfillment === 'DELIVERY' && !body.address?.trim()) errors.push({ field: 'address', message: 'Vui lòng nhập địa chỉ giao hàng' })
    if (!body.items?.length) errors.push({ field: 'items', message: 'Giỏ hàng trống' })
    if (errors.length) return problem(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', { errors })

    const shortages: { line_index: number; unit_id: number; reason: 'OUT_OF_STOCK' | 'INSUFFICIENT_STOCK'; requested_qty: number; available_qty: number }[] = []
    let total = 0
    const need = new Map<number, number>()
    for (const it of body.items) {
      const u = unitIndex.get(it.unit_id)
      if (!u) return problem(422, 'VALIDATION_ERROR', 'Sản phẩm không tồn tại', { errors: [{ field: 'items', message: `unit ${it.unit_id}` }] })
      total += u.price * it.qty // giá tính lại ở server
      need.set(u.productId, (need.get(u.productId) ?? 0) + it.qty * u.factor)
    }
    body.items.forEach((it, line_index) => {
      const u = unitIndex.get(it.unit_id)!
      const avail = stock.get(u.productId) ?? 0
      if ((need.get(u.productId) ?? 0) > avail) {
        const available_qty = Math.floor(avail / u.factor)
        shortages.push({ line_index, unit_id: it.unit_id, reason: available_qty > 0 ? 'INSUFFICIENT_STOCK' : 'OUT_OF_STOCK', requested_qty: it.qty, available_qty })
      }
    })
    // Spec 0.6.x: meta.lines liệt kê MỌI dòng thiếu (ProblemLine)
    if (shortages.length) return problem(409, 'OUT_OF_STOCK', 'Hết hàng hoặc không đủ số lượng', { meta: { lines: shortages } })

    // Chương trình C: server tự tính quà; BLOCK hết quà → 409.
    const giftRes = applyPromotions('WEB', body.items.map((it) => ({ unit_id: it.unit_id, qty: it.qty, unit_price: unitIndex.get(it.unit_id)!.price })))
    if (giftRes.blocked.length) return problem(409, 'GIFT_OUT_OF_STOCK' as S['Problem']['code'], `Quà tặng của chương trình "${giftRes.blocked[0].name}" đã hết`)

    if (body.voucher_code) {
      const v = validateVoucher(body.voucher_code, body.items)
      if (!v.ok) return problem(422, 'VOUCHER_INVALID', v.message, { meta: { reason: v.reason } })
      total -= v.discount
    }
    if (body.points_redeem) {
      if (body.points_redeem > redeemLimit(body.redeem_token, total)) return problem(422, 'POINTS_OVER_LIMIT', 'Số điểm đổi vượt giới hạn')
      total -= body.points_redeem * 100
    }
    const code = newCode()
    commitGifts(giftRes)
    const res = {
      code,
      total,
      items: [
        ...body.items.map((i) => {
          const u = unitIndex.get(i.unit_id)!
          const prod = storeProducts().find((p) => p.units?.some((x) => x.unit_id === i.unit_id))
          return { product_name: prod?.name ?? '', unit_name: u.name, qty: i.qty, unit_price: u.price, line_total: u.price * i.qty, is_gift: false as boolean, promotion_id: null as number | null }
        }),
        ...giftRes.gifts.map((g) => ({ product_name: g.product_name, unit_name: g.unit_name, qty: g.qty, unit_price: 0, line_total: 0, is_gift: true as boolean, promotion_id: g.promotion_id as number | null })),
      ],
      status: 'NEW',
      vietqr:
        body.payment_method === 'BANK_TRANSFER'
          ? { ...BANK, amount: total, content: code, payload: `MOCK|${code}|${total}`, image_url: '/img/vietqr-mock.svg' }
          : null,
      zalo_link: 'https://zalo.me/0900000000',
      messenger_link: `https://m.me/symaishop?ref=order_${code}`,
    }
    byKey.set(key, res)
    orders.set(code, { body, res, gifts: giftRes.gifts })
    return HttpResponse.json(res, { status: 201 })
  }),

  http.get(`${API}/store/orders/lookup`, ({ request }) => {
    const url = new URL(request.url)
    const code = url.searchParams.get('code') ?? ''
    const last4 = url.searchParams.get('phone_last4') ?? ''
    const o = orders.get(code)
    if (!o || !(o.body.phone ?? '').replace(/\s/g, '').endsWith(last4)) return problem(404, 'NOT_FOUND', 'Không tìm thấy đơn hàng')
    const items = o.body.items.map((i) => {
      const u = unitIndex.get(i.unit_id)
      const prod = storeProducts().find((p) => p.units?.some((x) => x.unit_id === i.unit_id))
      return { product_name: prod?.name ?? '', unit_name: u?.name ?? '', qty: i.qty, unit_price: u?.price ?? 0, line_total: (u?.price ?? 0) * i.qty, is_gift: false }
    })
    for (const g of o.gifts) items.push({ product_name: g.product_name, unit_name: g.unit_name, qty: g.qty, unit_price: 0, line_total: 0, is_gift: true })
    return HttpResponse.json({
      code,
      status: 'NEW',
      payment_status: 'UNPAID',
      fulfillment: o.body.fulfillment,
      total: o.res.total,
      paid_amount: 0,
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
      items,
    })
  }),

  // ---------- marketing / nội dung ----------
  http.get(`${API}/store/promotions`, ({ request }) => {
    const type = new URL(request.url).searchParams.get('type')
    return HttpResponse.json({ promotions: promotions().filter((p) => !type || p.type === type), vouchers: vouchers() })
  }),
  http.get(`${API}/store/promotions/:slug`, ({ params }) => {
    const p = promotions().find((x) => x.slug === params.slug)
    return p ? HttpResponse.json(p) : problem(404, 'NOT_FOUND', 'Không tìm thấy chương trình')
  }),
  http.post(`${API}/store/vouchers/validate`, async ({ request }) => {
    await delay(100)
    const body = (await request.json()) as { code?: string; items?: { unit_id?: number; qty?: number }[] }
    const v = validateVoucher(body.code ?? '', body.items ?? [])
    return v.ok
      ? HttpResponse.json({ discount: v.discount, free_shipping: v.free_shipping })
      : problem(422, 'VOUCHER_INVALID', v.message, { meta: { reason: v.reason } })
  }),
  http.get(`${API}/store/posts`, ({ request }) => HttpResponse.json(postSummaries(new URL(request.url).searchParams))),
  http.get(`${API}/store/posts/:slug`, ({ params }) => {
    const p = postsAll().find((x) => x.slug === params.slug)
    return p ? HttpResponse.json(p) : problem(404, 'NOT_FOUND', 'Không tìm thấy bài viết')
  }),
  http.get(`${API}/store/pages/:slug`, ({ params }) => {
    const p = pageBySlug(String(params.slug))
    return p ? HttpResponse.json(p) : problem(404, 'NOT_FOUND', 'Không tìm thấy trang')
  }),
  http.post(`${API}/store/loyalty/lookup`, async ({ request }) => {
    await delay(150)
    const body = (await request.json()) as { phone?: string; order_code?: string }
    const r = loyaltyLookup(body.phone ?? '', body.order_code ?? '')
    return r.ok ? HttpResponse.json(r.account) : problem(404, 'NOT_FOUND', 'Không tìm thấy thành viên với SĐT và mã đơn này')
  }),
]
