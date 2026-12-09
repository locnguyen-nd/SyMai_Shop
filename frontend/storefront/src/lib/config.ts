export const SITE_URL = 'https://symaishop.com'
export const SITE_NAME = 'Sỹ Mai Shop'
export const API_URL: string = import.meta.env.PUBLIC_API_URL ?? '/v1'

/**
 * Thông tin cửa hàng (spec 0.6.3, nguồn: Cài đặt cửa hàng của chủ shop).
 * Storefront là SSG nên lấy lúc build từ hằng số này; env PUBLIC_SHOP_* ghi đè khi cần đổi mà không sửa code.
 */
export const SHOP = {
  name: SITE_NAME,
  owner: 'Nguyễn Thị Mai',
  address: import.meta.env.PUBLIC_SHOP_ADDRESS ?? 'Thị Tứ Thọ Thành, Yên Thành, Nghệ An',
  locality: 'Thọ Thành',
  district: 'Yên Thành',
  region: 'Nghệ An',
  hours: '7:00–21:30 hằng ngày',
  hotline: import.meta.env.PUBLIC_SHOP_HOTLINE ?? '0965789728',
  hotlineIntl: '+84965789728',
  facebookName: 'Nguyễn Mai',
  mapsUrl:
    import.meta.env.PUBLIC_SHOP_MAPS_URL ??
    `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent('Thị Tứ Thọ Thành, Yên Thành, Nghệ An')}`,
}
/** Shop không thu phí giao hàng (BR-25, API luôn trả shipping_fee = 0). */
export const FREE_SHIP_TEXT = 'Miễn phí giao hàng nội huyện Yên Thành'
/** Giờ chốt đơn trong ngày (giả định, chủ shop chỉnh nếu khác): đặt trước giờ này giao trong ngày, sau giờ này giao sáng hôm sau. */
export const CUTOFF_HOUR = 17
export const CUTOFF_TEXT = `Đặt trước ${CUTOFF_HOUR}:00 giao trong ngày, sau ${CUTOFF_HOUR}:00 giao sáng hôm sau`

const zaloDefault = `https://zalo.me/${SHOP.hotline}`
export const ZALO_URL: string = import.meta.env.PUBLIC_ZALO_URL ?? zaloDefault
/** TODO chủ shop: gửi username/link Facebook "Nguyễn Mai" để thay m.me mặc định (đặt PUBLIC_MESSENGER_URL). */
export const MESSENGER_URL: string = import.meta.env.PUBLIC_MESSENGER_URL ?? 'https://m.me/symaishop'
export const FACEBOOK_URL: string = import.meta.env.PUBLIC_FACEBOOK_URL ?? MESSENGER_URL.replace('m.me/', 'facebook.com/')
export const ZALO_GROUP_URL: string = import.meta.env.PUBLIC_ZALO_GROUP_URL ?? ZALO_URL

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
