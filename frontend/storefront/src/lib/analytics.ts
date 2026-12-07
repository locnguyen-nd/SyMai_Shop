import { API_URL } from './config'

/**
 * Sự kiện funnel: view_item → add_to_cart → begin_checkout → purchase.
 * - Cloudflare Web Analytics (không cookie) tải ở Base.astro khi có PUBLIC_CF_BEACON_TOKEN.
 * - Sự kiện tùy biến gửi bằng sendBeacon tới `${API}/store/events` khi PUBLIC_EVENTS=1 (endpoint cần backend, xem STATUS-storefront.md).
 * Không gửi PII (không tên/SĐT/địa chỉ); chỉ mã SP, số lượng, tổng tiền.
 */
export type TrackEvent = 'view_item' | 'add_to_cart' | 'begin_checkout' | 'purchase'

export function track(event: TrackEvent, data: Record<string, string | number> = {}) {
  if (typeof window === 'undefined') return
  const body = JSON.stringify({ event, path: location.pathname, ts: Date.now(), ...data })
  try {
    window.dispatchEvent(new CustomEvent('symai:track', { detail: { event, ...data } }))
    if (import.meta.env.PUBLIC_EVENTS === '1' && navigator.sendBeacon) {
      navigator.sendBeacon(`${API_URL}/store/events`, new Blob([body], { type: 'application/json' }))
    }
  } catch {
    /* analytics không được làm hỏng luồng mua hàng */
  }
}
