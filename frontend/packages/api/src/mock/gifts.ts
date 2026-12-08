import { http, HttpResponse, delay } from 'msw'
import type { GiftPromotion, GiftPromotionInput, QuoteItemInput } from '../gifts'
import type { components } from '../schema'
import { products } from './data'
import { applyPromotions, buildQuote, enrich, flagsOf, giftPromotions, nextGiftPromoId, ordersByPromo, productFlags, unitInfo, type CartLineIn } from './gifts-data'
import { storeProducts, unitIndex } from './store-data'
import { API, problem, requireAuth } from './util'

type S = components['schemas']
// Mã lỗi mới của chương trình C chưa có trong enum ProblemCode (spec chưa cập nhật) → ép kiểu.
const prob = (status: number, code: string, title: string, extra: Partial<S['Problem']> = {}) =>
  problem(status, code as S['Problem']['code'], title, extra)

const COST_RATIO = 0.8 // mock: giá vốn quà ≈ 80% giá bán lẻ

function parseItems(body: { items?: QuoteItemInput[] }): QuoteItemInput[] | null {
  const items = body?.items
  if (!Array.isArray(items) || !items.length) return null
  return items.every((i) => Number.isInteger(i.unit_id) && Number.isInteger(i.qty) && i.qty > 0) ? items : null
}

function validate(b: Partial<GiftPromotionInput>) {
  const errors: { field: string; message: string }[] = []
  if (!b.name?.trim()) errors.push({ field: 'name', message: 'Nhập tên chương trình' })
  if (!b.channels?.length) errors.push({ field: 'channels', message: 'Chọn ít nhất một kênh' })
  if (!b.starts_at || !b.ends_at || Date.parse(b.ends_at) <= Date.parse(b.starts_at)) errors.push({ field: 'ends_at', message: 'Thời gian kết thúc phải sau thời gian bắt đầu' })
  if (!b.gifts?.length) errors.push({ field: 'gifts', message: 'Cần ít nhất một quà tặng' })
  if (!b.buy_conditions?.length && !(b.min_order_amount && b.min_order_amount > 0)) errors.push({ field: 'buy_conditions', message: 'Cần điều kiện mua hoặc ngưỡng đơn tối thiểu' })
  return errors
}

export const giftsHandlers = [
  // ---------- storefront ----------
  http.post(`${API}/store/cart/quote`, async ({ request }) => {
    await delay(120)
    const items = parseItems((await request.json()) as { items?: QuoteItemInput[] })
    if (!items) return prob(422, 'VALIDATION_ERROR', 'Giỏ hàng không hợp lệ', { errors: [{ field: 'items', message: 'Cần ít nhất 1 dòng, qty > 0' }] })
    storeProducts() // nạp unitIndex (giá web hiệu lực)
    const cart: CartLineIn[] = []
    for (const it of items) {
      const u = unitIndex.get(it.unit_id)
      if (!u) return prob(422, 'VALIDATION_ERROR', 'Sản phẩm không tồn tại', { errors: [{ field: 'items', message: `unit ${it.unit_id}` }] })
      cart.push({ unit_id: it.unit_id, qty: it.qty, unit_price: u.price })
    }
    return HttpResponse.json(buildQuote('WEB', cart))
  }),

  // ---------- POS ----------
  http.post(`${API}/pos/quote`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    await delay(100)
    const items = parseItems((await request.json()) as { items?: QuoteItemInput[] })
    if (!items) return prob(422, 'VALIDATION_ERROR', 'Giỏ hàng không hợp lệ')
    const cart: CartLineIn[] = []
    for (const it of items) {
      const u = unitInfo(it.unit_id)
      if (!u) return prob(422, 'VALIDATION_ERROR', 'Sản phẩm không tồn tại')
      cart.push({ unit_id: it.unit_id, qty: it.qty, unit_price: u.price })
    }
    return HttpResponse.json(buildQuote('POS', cart))
  }),

  // ---------- admin (OWNER) ----------
  http.get(`${API}/admin/gift-promotions`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const url = new URL(request.url)
    const status = url.searchParams.get('status')
    const q = (url.searchParams.get('q') ?? '').trim().toLowerCase()
    const now = Date.now()
    const state = (p: GiftPromotion) => (!p.is_active ? 'PAUSED' : Date.parse(p.ends_at) <= now ? 'ENDED' : Date.parse(p.starts_at) > now ? 'SCHEDULED' : 'ACTIVE')
    const rows = giftPromotions.filter((p) => (!status || state(p) === status) && (!q || p.name.toLowerCase().includes(q)))
    return HttpResponse.json({ items: rows.map(enrich), next_cursor: null })
  }),
  http.post(`${API}/admin/gift-promotions`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    await delay(150)
    const b = (await request.json()) as GiftPromotionInput
    const errors = validate(b)
    const bad = [...(b.buy_conditions ?? []), ...(b.gifts ?? [])].find((x) => unitInfo(x.unit_id)?.excluded)
    if (bad) return prob(422, 'PROMO_EXCLUDED_PRODUCT', `${unitInfo(bad.unit_id)?.product_name} bị loại khỏi khuyến mại (sữa thay thế sữa mẹ)`)
    if (errors.length) return prob(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', { errors })
    const p: GiftPromotion = { ...b, id: nextGiftPromoId(), gift_given: 0, buy_conditions: b.buy_conditions ?? [], gifts: b.gifts }
    giftPromotions.push(p)
    return HttpResponse.json(enrich(p), { status: 201 })
  }),
  http.get(`${API}/admin/gift-promotions/:id`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const p = giftPromotions.find((x) => String(x.id) === params.id)
    return p ? HttpResponse.json(enrich(p)) : prob(404, 'NOT_FOUND', 'Không tìm thấy chương trình')
  }),
  http.put(`${API}/admin/gift-promotions/:id`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    await delay(150)
    const i = giftPromotions.findIndex((x) => String(x.id) === params.id)
    if (i < 0) return prob(404, 'NOT_FOUND', 'Không tìm thấy chương trình')
    const b = (await request.json()) as GiftPromotionInput
    const bad = [...(b.buy_conditions ?? []), ...(b.gifts ?? [])].find((x) => unitInfo(x.unit_id)?.excluded)
    if (bad) return prob(422, 'PROMO_EXCLUDED_PRODUCT', `${unitInfo(bad.unit_id)?.product_name} bị loại khỏi khuyến mại (sữa thay thế sữa mẹ)`)
    const errors = validate(b)
    if (errors.length) return prob(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', { errors })
    giftPromotions[i] = { ...b, id: giftPromotions[i].id, gift_given: giftPromotions[i].gift_given, buy_conditions: b.buy_conditions ?? [], gifts: b.gifts }
    return HttpResponse.json(enrich(giftPromotions[i]))
  }),
  http.post(`${API}/admin/gift-promotions/:id/:action`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const p = giftPromotions.find((x) => String(x.id) === params.id)
    if (!p) return prob(404, 'NOT_FOUND', 'Không tìm thấy chương trình')
    if (params.action !== 'pause' && params.action !== 'resume') return prob(404, 'NOT_FOUND', 'Không có thao tác này')
    p.is_active = params.action === 'resume'
    return HttpResponse.json(enrich(p))
  }),
  http.delete(`${API}/admin/gift-promotions/:id`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const i = giftPromotions.findIndex((x) => String(x.id) === params.id)
    if (i < 0) return prob(404, 'NOT_FOUND', 'Không tìm thấy chương trình')
    if (giftPromotions[i].gift_given > 0) return prob(409, 'PROMOTION_IN_USE', 'Chương trình đã có dòng quà, chỉ có thể tạm dừng')
    giftPromotions.splice(i, 1)
    return new HttpResponse(null, { status: 204 })
  }),
  http.get(`${API}/admin/gift-promotions/:id/stats`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const p = giftPromotions.find((x) => String(x.id) === params.id)
    if (!p) return prob(404, 'NOT_FOUND', 'Không tìm thấy chương trình')
    const unitPrice = p.gifts.reduce((s, g) => s + (unitInfo(g.unit_id)?.price ?? 0) * g.qty, 0)
    const perOrder = p.gifts.reduce((s, g) => s + g.qty, 0) || 1
    return HttpResponse.json({
      gift_given: p.gift_given,
      cost_vnd: Math.round((p.gift_given / perOrder) * unitPrice * COST_RATIO),
      orders_count: ordersByPromo.get(p.id) ?? 0,
    })
  }),

  // ---------- cờ SP (PATCH /products/{id}) ----------
  http.patch(`${API}/products/:id`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const p = products.find((x) => String(x.id) === params.id)
    if (!p) return prob(404, 'NOT_FOUND', 'Không tìm thấy sản phẩm')
    const b = (await request.json()) as { promo_excluded?: boolean; is_gift_only?: boolean }
    const cur = flagsOf(p.id!)
    const next = { promo_excluded: b.promo_excluded ?? cur.promo_excluded, is_gift_only: b.is_gift_only ?? cur.is_gift_only }
    productFlags.set(p.id!, next)
    Object.assign(p, next)
    return HttpResponse.json(p)
  }),
]

export { applyPromotions }
