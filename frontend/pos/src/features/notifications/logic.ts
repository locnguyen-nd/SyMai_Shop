/** Logic thuần cho thông báo realtime (SSE) và Web Push của POS/Admin. */

export interface BellItem {
  id: string
  name: string
  title: string
  to: string | null
  at: number
}

export const BELL_MAX = 20
/** Sự kiện SSE làm danh sách đơn/chuông cần tải lại. */
export const ORDER_EVENTS = ['order.created', 'order.updated', 'payment.received'] as const

const vnd = (n: unknown) => (typeof n === 'number' ? `${n.toLocaleString('vi-VN')}đ` : '')

/** Chuyển 1 sự kiện SSE (tên + JSON data) thành dòng trong chuông; trả null nếu không cần hiện. */
export function toBellItem(name: string, raw: string, lastEventId: string, at: number): BellItem | null {
  let d: Record<string, unknown> = {}
  try {
    d = (JSON.parse(raw) as Record<string, unknown>) ?? {}
  } catch {
    /* data không phải JSON: vẫn hiện tin chung */
  }
  const code = typeof d.code === 'string' ? d.code : typeof d.order_code === 'string' ? d.order_code : ''
  const orderId = typeof d.order_id === 'number' ? d.order_id : null
  const to = orderId ? `/orders/${orderId}` : code ? '/orders' : null
  const id = lastEventId || `${name}:${code}:${at}`
  switch (name) {
    case 'order.created':
      return { id, name, at, to, title: `Đơn web mới ${code}`.trim() + (d.total ? ` · ${vnd(d.total)}` : '') }
    case 'order.updated':
      return { id, name, at, to, title: `Đơn ${code} vừa được cập nhật`.replace('  ', ' ') }
    case 'payment.received':
      return { id, name, at, to, title: `Đã nhận chuyển khoản ${vnd(d.amount)}${code ? ` · đơn ${code}` : ''}`.trim() }
    case 'stock.alert':
      return { id, name, at, to: '/inventory', title: typeof d.text === 'string' ? d.text : 'Cảnh báo tồn kho / hạn dùng' }
    case 'notification.test':
      return { id, name, at, to: null, title: typeof d.text === 'string' ? d.text : 'Tin thử từ hệ thống' }
    default:
      return null
  }
}

/** Thêm vào đầu danh sách chuông, bỏ trùng id, giới hạn BELL_MAX. */
export function pushBell(list: BellItem[], item: BellItem): BellItem[] {
  if (list.some((x) => x.id === item.id)) return list
  return [item, ...list].slice(0, BELL_MAX)
}

/** Chờ trước khi mở lại SSE (ms): 3s, 6s, 12s … tối đa 60s. */
export function reconnectDelay(attempt: number): number {
  return Math.min(3000 * 2 ** Math.max(attempt, 0), 60_000)
}

/** VAPID public key (base64url) → Uint8Array cho PushManager.subscribe. */
export function urlBase64ToUint8Array(b64: string): Uint8Array<ArrayBuffer> {
  const pad = '='.repeat((4 - (b64.length % 4)) % 4)
  const raw = atob((b64 + pad).replace(/-/g, '+').replace(/_/g, '/'))
  const out = new Uint8Array(new ArrayBuffer(raw.length))
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i)
  return out
}

/** Phân loại lỗi chuyển trạng thái đơn: 412 / 409 CONFLICT = đơn đã bị người khác đổi; 409 INSUFFICIENT_STOCK = thiếu hàng. */
export type TransitionErrorKind = 'STALE' | 'INVALID' | 'STOCK' | 'OTHER'
export interface InsufficientLine {
  line_index?: number
  unit_id?: number
  requested_qty?: number
  available_qty?: number
  product_name?: string
}

export function classifyTransitionError(e: { status?: number; code?: string } | null | undefined): TransitionErrorKind {
  if (!e) return 'OTHER'
  if (e.status === 412 || e.code === 'CONFLICT') return 'STALE'
  if (e.code === 'INSUFFICIENT_STOCK') return 'STOCK'
  if (e.code === 'INVALID_TRANSITION') return 'INVALID'
  return 'OTHER'
}

/** meta.lines của 409 INSUFFICIENT_STOCK (mọi dòng thiếu). */
export function stockLines(meta: unknown): InsufficientLine[] {
  const lines = (meta as { lines?: unknown } | undefined)?.lines
  return Array.isArray(lines) ? (lines as InsufficientLine[]) : []
}
