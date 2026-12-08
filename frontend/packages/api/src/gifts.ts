import { unwrap, type ApiClient } from './client'

/**
 * Chương trình C "Tặng quà khi mua" — hợp đồng API mục 12 của docs/01-requirements/promo-gifts-lucky-draw.md.
 * openapi.yaml chưa có các endpoint này (backend làm song song) nên types viết tay ở đây, không nằm trong schema.d.ts.
 * Khi openapi.yaml cập nhật: chạy `gen:api` rồi thay file này bằng alias sang schema sinh ra.
 */

export type GiftChannel = 'WEB' | 'POS'

export interface QuoteItemInput {
  unit_id: number
  qty: number
}

export interface QuoteLine {
  unit_id: number
  qty: number
  unit_price: number
  line_total: number
  promotion_id: number | null
}

export interface QuoteGift {
  promotion_id: number
  promotion_name: string
  product_id: number
  product_name: string
  unit_id: number
  unit_name: string
  qty: number
  image_url: string | null
}

export interface QuoteHint {
  promotion_id: number
  promotion_name: string
  message: string
  missing_qty: number | null
  missing_amount: number | null
  unit_id: number | null
}

export interface QuoteWarning {
  code: 'GIFT_OUT' | (string & {})
  promotion_id: number
  message: string
}

export interface CartQuote {
  lines: QuoteLine[]
  gifts: QuoteGift[]
  hints: QuoteHint[]
  warnings: QuoteWarning[]
  subtotal: number
  discount_amount: number
  total: number
}

/** StoreProduct.gift_promos[] — hiện trên card và trang sản phẩm. */
export interface GiftPromoPublic {
  promotion_id: number
  name: string
  /** Ví dụ "Mua 2 thùng tặng 1 khăn". */
  summary: string
  gifts: { name: string; qty: number; image_url: string | null }[]
  ends_at: string | null
}

/** gift_overrides[] của POST /pos/orders. approval_token = PIN OWNER, action GIFT_REMOVE. */
export type GiftOverride =
  | { promotion_id: number; action: 'REMOVE'; approval_token: string }
  | { promotion_id: number; action: 'SWAP'; unit_id: number; approval_token: string }

/** Dòng quà hiển thị ở đơn đã tạo / tra cứu đơn (is_gift = true, giá 0). */
export interface GiftOrderItemFlag {
  is_gift?: boolean
  promotion_id?: number | null
}

/** meta.gifts[] của 409 GIFT_RETURN_REQUIRED. retail_price: giá bán lẻ 1 đơn vị quà (để hiện số tiền bị trừ nếu không trả quà). */
export interface GiftReturnMeta {
  order_item_id: number
  product_name: string
  unit_name?: string
  qty: number
  retail_price?: number
}

export type GiftOnOut = 'SKIP' | 'BLOCK'
export type GiftWarningCode = 'GIFT_VALUE_OVER_50PCT'

export interface GiftPromotion {
  id: number
  slug?: string
  name: string
  description: string | null
  channels: GiftChannel[]
  starts_at: string
  ends_at: string
  priority: number
  is_active: boolean
  min_order_amount: number
  repeatable: boolean
  max_repeat: number
  gift_quota: number | null
  gift_given: number
  on_gift_out: GiftOnOut
  stackable: boolean
  buy_conditions: { unit_id: number; min_qty: number; product_name?: string; unit_name?: string }[]
  gifts: { unit_id: number; qty: number; product_name?: string; unit_name?: string; available_qty?: number }[]
  warnings?: GiftWarningCode[]
}

/** Body POST/PUT: thay toàn bộ, kèm điều kiện và quà. */
export type GiftPromotionInput = Omit<GiftPromotion, 'id' | 'slug' | 'gift_given' | 'warnings' | 'buy_conditions' | 'gifts'> & {
  buy_conditions: { unit_id: number; min_qty: number }[]
  gifts: { unit_id: number; qty: number }[]
}

export interface GiftPromotionStats {
  gift_given: number
  cost_vnd: number
  orders_count: number
}

/** Sản phẩm có thêm cờ (PATCH /products/{id}). */
export interface ProductGiftFlags {
  promo_excluded?: boolean
  is_gift_only?: boolean
}

type RawResult = Promise<{ data?: unknown; error?: unknown; response: Response }>
interface RawClient {
  GET(path: string, init?: unknown): RawResult
  POST(path: string, init?: unknown): RawResult
  PUT(path: string, init?: unknown): RawResult
  PATCH(path: string, init?: unknown): RawResult
  DELETE(path: string, init?: unknown): RawResult
}

/**
 * Client có kiểu cho các endpoint chương trình C. Bọc `openapi-fetch` (đã có interceptor auth/refresh),
 * bỏ qua kiểm tra path vì schema.d.ts chưa có endpoint mới.
 */
export function createGiftApi(client: ApiClient) {
  const raw = client as unknown as RawClient
  const call = <T>(r: RawResult) => unwrap<T>(r as never)
  return {
    storeQuote: (items: QuoteItemInput[], signal?: AbortSignal) =>
      call<CartQuote>(raw.POST('/store/cart/quote', { body: { items }, signal })),
    posQuote: (items: QuoteItemInput[], signal?: AbortSignal) =>
      call<CartQuote>(raw.POST('/pos/quote', { body: { items }, signal })),
    list: (q: { status?: string; q?: string; limit?: number; cursor?: string } = {}) =>
      call<{ items: GiftPromotion[]; next_cursor?: string | null }>(raw.GET('/admin/gift-promotions', { params: { query: q } })),
    get: (id: number) => call<GiftPromotion>(raw.GET(`/admin/gift-promotions/${id}`)),
    create: (body: GiftPromotionInput) => call<GiftPromotion>(raw.POST('/admin/gift-promotions', { body })),
    update: (id: number, body: GiftPromotionInput) => call<GiftPromotion>(raw.PUT(`/admin/gift-promotions/${id}`, { body })),
    pause: (id: number) => call<GiftPromotion>(raw.POST(`/admin/gift-promotions/${id}/pause`)),
    resume: (id: number) => call<GiftPromotion>(raw.POST(`/admin/gift-promotions/${id}/resume`)),
    remove: (id: number) => call<void>(raw.DELETE(`/admin/gift-promotions/${id}`)),
    stats: (id: number) => call<GiftPromotionStats>(raw.GET(`/admin/gift-promotions/${id}/stats`)),
    patchProduct: (id: number, flags: ProductGiftFlags) => call<unknown>(raw.PATCH(`/products/${id}`, { body: flags })),
  }
}
export type GiftApi = ReturnType<typeof createGiftApi>
