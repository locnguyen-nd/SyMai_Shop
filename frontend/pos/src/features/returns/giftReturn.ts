import type { GiftReturnMeta } from '@symai/api'

/** Phân tích meta.gifts[] của 409 GIFT_RETURN_REQUIRED (hợp đồng mục 12). Bỏ phần tử sai kiểu. */
export function parseGiftReturnMeta(meta: unknown): GiftReturnMeta[] {
  const list = (meta as { gifts?: unknown } | null | undefined)?.gifts
  if (!Array.isArray(list)) return []
  return list
    .map((g) => g as Partial<GiftReturnMeta>)
    .filter((g) => typeof g.order_item_id === 'number' && typeof g.qty === 'number')
    .map((g) => ({ order_item_id: g.order_item_id!, product_name: g.product_name ?? 'Quà tặng', unit_name: g.unit_name, qty: g.qty!, retail_price: g.retail_price }))
}

/** Tổng giá bán lẻ quà sẽ bị trừ khỏi tiền hoàn nếu khách không trả quà (chỉ khi BE gửi retail_price). */
export function giftDeduction(gifts: GiftReturnMeta[]): number | null {
  if (gifts.some((g) => g.retail_price == null)) return null
  return gifts.reduce((s, g) => s + (g.retail_price ?? 0) * g.qty, 0)
}

/** Chọn "trả cả quà": thêm các dòng quà vào danh sách trả (số lượng còn lại của quà). */
export function withGiftsReturned<T extends { order_item_id: number; qty: number }>(items: T[], gifts: GiftReturnMeta[]): { order_item_id: number; qty: number }[] {
  const have = new Set(items.map((i) => i.order_item_id))
  return [...items, ...gifts.filter((g) => !have.has(g.order_item_id)).map((g) => ({ order_item_id: g.order_item_id, qty: g.qty }))]
}

/** Chọn "không trả quà": gift_not_returned = id các dòng quà. */
export const giftNotReturnedIds = (gifts: GiftReturnMeta[]) => gifts.map((g) => g.order_item_id)
