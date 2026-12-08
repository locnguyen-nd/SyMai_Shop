import { http, HttpResponse } from 'msw'
import { API, problem, requireAuth } from './util'

/**
 * F-08/F-10 CMS & marketing (OWNER). Spec 0.6.1: PUT/DELETE theo `{id}` số cho banners/promotions/vouchers/posts,
 * flash-sales (GET/POST + PUT/DELETE {id}); pages theo slug.
 */
type Row = Record<string, unknown>
const iso = (d: number) => new Date(Date.now() + d * 86_400_000).toISOString()
const IMG = 'https://mock-r2.symaishop.test/'

const banners: Row[] = [
  { id: 1, title: 'Sữa Meiji giảm 10%', subtitle: 'Tuần lễ mẹ và bé', image_key: 'banners/banner-1.webp', image_url: IMG + 'banners/banner-1.webp', sort_order: 0, is_active: true, link_url: '/khuyen-mai', placement: 'HOME_HERO', starts_at: iso(-3), ends_at: iso(10) },
  { id: 2, title: 'Miễn phí giao nội thành', subtitle: null, image_key: 'banners/banner-2.webp', image_url: IMG + 'banners/banner-2.webp', sort_order: 1, is_active: true, link_url: null, placement: 'HOME_STRIP', starts_at: null, ends_at: null },
]
const promotions: Row[] = [
  { id: 1, slug: 'meiji-giam-10', name: 'Meiji giảm 10%', type: 'ITEM_PRICE', description: 'Giá KM theo đơn vị', cover_url: null, starts_at: iso(-3), ends_at: iso(10), items: [{ unit_id: 101, product_name: 'Sữa Meiji số 0 800g', unit_name: 'Hộp', price: 480000, sale_price: 432000, qty_limit: null, sold_qty: 4, gift: null }] },
  { id: 2, slug: 'flash-12-12', name: 'Flash sale 12.12', type: 'FLASH_SALE', description: null, cover_url: null, starts_at: iso(0.5), ends_at: iso(0.75), items: [{ unit_id: 102, product_name: 'Sữa nước Meiji 180ml', unit_name: 'Lốc', price: 132000, sale_price: 99000, qty_limit: 30, sold_qty: 0, gift: null }] },
]
const vouchers: Row[] = [
  { id: 1, code: 'MOI50', name: 'Khách mới giảm 50k', kind: 'AMOUNT', value: 50000, max_discount: null, min_order: 300000, total_limit: 112, used_count: 12, remaining: 100, per_phone_limit: 1, new_customer_only: true, is_public: true, is_active: true, starts_at: iso(-1), ends_at: iso(30) },
]
const posts: Row[] = [
  { id: 1, slug: 'cach-pha-sua-dung-cach', title: 'Cách pha sữa đúng cách', excerpt: 'Nhiệt độ nước và tỉ lệ pha.', cover_key: null, cover_url: null, status: 'PUBLISHED', published_at: iso(-5), body_md: '# Cách pha sữa\n\nDùng nước **ấm 40–50°C**.\n\n- Rửa tay\n- Đong đúng tỉ lệ\n\nXem [sữa Meiji](/san-pham/meiji-0).', product_ids: [1] },
  { id: 2, slug: 'nhap-khau-chinh-hang', title: 'Hàng nhập khẩu chính hãng', excerpt: null, cover_key: null, cover_url: null, status: 'DRAFT', published_at: null, body_md: 'Đang soạn…', product_ids: [] },
]
const pages: Row[] = [
  { slug: 'gioi-thieu', title: 'Giới thiệu', body_md: 'Sỹ Mai Shop — cửa hàng mẹ và bé.', updated_at: iso(-20) },
  { slug: 'chinh-sach-doi-tra', title: 'Chính sách đổi trả', body_md: 'Đổi trả trong **30 ngày** với hóa đơn.', updated_at: iso(-20) },
]

let seq = 100

function crud(name: string, list: Row[], idKey: string, prep: (b: Row, creating: boolean) => Row | Response, uniqueKey = idKey, filter?: (r: Row) => boolean) {
  const base = `${API}/admin/${name}`
  const find = (id: string) => list.findIndex((r) => String(r.id) === id || String(r[idKey]) === id)
  return [
    http.get(base, ({ request }) => {
      const a = requireAuth(request, ['OWNER'])
      if (a.error) return a.error
      return HttpResponse.json({ items: filter ? list.filter(filter) : list })
    }),
    http.post(base, async ({ request }) => {
      const a = requireAuth(request, ['OWNER'])
      if (a.error) return a.error
      const b = prep((await request.json()) as Row, true)
      if (b instanceof Response) return b
      if (uniqueKey !== 'id' && list.some((r) => r[uniqueKey] === b[uniqueKey])) return problem(409, 'CONFLICT', 'Đã tồn tại', { errors: [{ field: uniqueKey, message: 'Đã tồn tại' }] })
      const row = { ...b, id: ++seq }
      list.unshift(row)
      return HttpResponse.json(row, { status: 201 })
    }),
    http.put(`${base}/:id`, async ({ request, params }) => {
      const a = requireAuth(request, ['OWNER'])
      if (a.error) return a.error
      const i = find(String(params.id))
      if (i < 0) return problem(404, 'NOT_FOUND', 'Không tìm thấy')
      const b = prep({ ...list[i], ...((await request.json()) as Row) }, false)
      if (b instanceof Response) return b
      list[i] = { ...b, id: list[i].id, [idKey]: list[i][idKey] }
      return HttpResponse.json(list[i])
    }),
    http.delete(`${base}/:id`, ({ request, params }) => {
      const a = requireAuth(request, ['OWNER'])
      if (a.error) return a.error
      const i = find(String(params.id))
      if (i >= 0) list.splice(i, 1)
      return new HttpResponse(null, { status: 204 })
    }),
  ]
}

const need = (b: Row, field: string, label: string) =>
  b[field] === undefined || b[field] === null || String(b[field]).trim() === ''
    ? problem(422, 'VALIDATION_ERROR', `${label} là bắt buộc`, { errors: [{ field, message: 'Bắt buộc' }] })
    : null

export const marketingHandlers = [
  ...crud('banners', banners, 'id', (b) => need(b, 'title', 'Tiêu đề') ?? need(b, 'image_key', 'Ảnh') ?? b),
  ...crud('promotions', promotions, 'id', (b) => {
    const e = need(b, 'name', 'Tên chương trình')
    if (e) return e
    if (String(b.ends_at) <= String(b.starts_at)) return problem(422, 'VALIDATION_ERROR', 'Kết thúc phải sau bắt đầu', { errors: [{ field: 'ends_at', message: 'Phải sau thời điểm bắt đầu' }] })
    return { slug: String(b.name).toLowerCase().replace(/\s+/g, '-'), ...b }
  }),
  // Flash sale = promotions(type=FLASH_SALE) (spec 0.6.1 /admin/flash-sales).
  ...crud('flash-sales', promotions, 'id', (b) => {
    const e = need(b, 'name', 'Tên flash sale')
    if (e) return e
    if (String(b.ends_at) <= String(b.starts_at)) return problem(422, 'VALIDATION_ERROR', 'Kết thúc phải sau bắt đầu', { errors: [{ field: 'ends_at', message: 'Phải sau thời điểm bắt đầu' }] })
    if (!Array.isArray(b.items) || b.items.length === 0) return problem(422, 'VALIDATION_ERROR', 'Cần ít nhất 1 sản phẩm', { errors: [{ field: 'items', message: 'Chọn sản phẩm' }] })
    return { slug: String(b.name).toLowerCase().replace(/\s+/g, '-'), ...b, type: 'FLASH_SALE' }
  }, 'id', (r) => r.type === 'FLASH_SALE'),
  ...crud('vouchers', vouchers, 'id', (b, creating) => {
    const e = need(b, 'code', 'Mã') ?? need(b, 'name', 'Tên')
    if (e) return e
    const total = (b.total_limit as number | null) ?? null
    const used = creating ? 0 : Number(b.used_count ?? 0)
    return { ...b, code: String(b.code).trim().toUpperCase(), used_count: used, remaining: total == null ? null : total - used }
  }),
  ...crud('posts', posts, 'id', (b) => {
    const e = need(b, 'title', 'Tiêu đề') ?? need(b, 'slug', 'Slug')
    if (e) return e
    if (b.status === 'SCHEDULED' && !b.published_at) return problem(422, 'VALIDATION_ERROR', 'Cần giờ lên lịch', { errors: [{ field: 'published_at', message: 'Chọn giờ đăng' }] })
    return { ...b, published_at: b.status === 'PUBLISHED' && !b.published_at ? new Date().toISOString() : b.published_at ?? null }
  }),
  http.post(`${API}/admin/posts/:id/publish`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const p = posts.find((x) => String(x.id) === params.id)
    if (!p) return problem(404, 'NOT_FOUND', 'Không tìm thấy')
    const at = ((await request.json().catch(() => ({}))) as { publish_at?: string }).publish_at
    const future = at && at > new Date().toISOString()
    p.status = future ? 'SCHEDULED' : 'PUBLISHED'
    p.published_at = at ?? new Date().toISOString()
    return HttpResponse.json(p)
  }),
  http.get(`${API}/admin/pages`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json({ items: pages })
  }),
  http.put(`${API}/admin/pages/:slug`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const b = (await request.json()) as Row
    const i = pages.findIndex((p) => p.slug === params.slug)
    const row = { slug: String(params.slug), title: String(b.title ?? ''), body_md: String(b.body_md ?? ''), updated_at: new Date().toISOString() }
    if (i >= 0) pages[i] = row
    else pages.push(row)
    return HttpResponse.json(row)
  }),
]
