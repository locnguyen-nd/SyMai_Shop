export const SITE_URL = 'https://shop.symaishop.vn'
export const SITE_NAME = 'Sỹ Mai Shop'
export const ZALO_URL: string = import.meta.env.PUBLIC_ZALO_URL ?? 'https://zalo.me/0900000000'
export const MESSENGER_URL: string = import.meta.env.PUBLIC_MESSENGER_URL ?? 'https://m.me/symaishop'
export const API_URL: string = import.meta.env.PUBLIC_API_URL ?? '/v1'

/** Link hỏi shop kèm tên SP. Zalo/Messenger không có API prefill chính thức → truyền ?text= (best-effort). */
export function zaloAskLink(productName?: string): string {
  return productName ? `${ZALO_URL}?text=${encodeURIComponent(`Mình muốn hỏi về: ${productName}`)}` : ZALO_URL
}
export function messengerAskLink(productName?: string, ref?: string): string {
  const q = new URLSearchParams()
  if (ref) q.set('ref', ref)
  if (productName) q.set('text', `Mình muốn hỏi về: ${productName}`)
  const s = q.toString()
  return s ? `${MESSENGER_URL}?${s}` : MESSENGER_URL
}

/** Thông tin cửa hàng (TODO chủ shop cung cấp; override qua env). */
export const SHOP = {
  address: import.meta.env.PUBLIC_SHOP_ADDRESS ?? 'TP. Vinh, Nghệ An (địa chỉ chi tiết cập nhật sau)',
  hours: '7:00–21:30 hằng ngày',
  hotline: import.meta.env.PUBLIC_SHOP_HOTLINE ?? '0900 000 000',
  mapsUrl: import.meta.env.PUBLIC_SHOP_MAPS_URL ?? 'https://maps.google.com/?q=Sỹ Mai Shop',
}
export const ZALO_GROUP_URL: string = import.meta.env.PUBLIC_ZALO_GROUP_URL ?? ZALO_URL
