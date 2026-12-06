import type { Schemas } from '@symai/api'

export type OrderStatus = NonNullable<Schemas['Order']['status']>
export type Fulfillment = NonNullable<Schemas['Order']['fulfillment']>

export const STATUS_LABEL: Record<OrderStatus, string> = {
  NEW: 'Mới',
  CONFIRMED: 'Đã xác nhận',
  PACKING: 'Đang đóng gói',
  SHIPPING: 'Đang giao',
  READY_PICKUP: 'Chờ khách nhận',
  COMPLETED: 'Hoàn tất',
  CANCELLED: 'Đã hủy',
  RETURNED: 'Đã trả hàng',
}

export const STATUS_TONE: Record<OrderStatus, 'brand' | 'warning' | 'success' | 'neutral' | 'danger'> = {
  NEW: 'danger',
  CONFIRMED: 'brand',
  PACKING: 'warning',
  SHIPPING: 'brand',
  READY_PICKUP: 'warning',
  COMPLETED: 'success',
  CANCELLED: 'neutral',
  RETURNED: 'neutral',
}

/** Các cột kanban đơn web. */
export const KANBAN: OrderStatus[] = ['NEW', 'CONFIRMED', 'PACKING', 'SHIPPING', 'READY_PICKUP']

const NEXT: Partial<Record<OrderStatus, OrderStatus[]>> = {
  NEW: ['CONFIRMED', 'CANCELLED'],
  CONFIRMED: ['PACKING', 'CANCELLED'],
  PACKING: ['SHIPPING', 'READY_PICKUP'],
  SHIPPING: ['COMPLETED'],
  READY_PICKUP: ['COMPLETED'],
}

/** State machine đơn WEB (openapi /orders/{id}/transition): trạng thái kế tiếp hợp lệ. */
export function nextStatuses(o: { channel?: string; status?: OrderStatus; fulfillment?: Fulfillment }): OrderStatus[] {
  if (o.channel !== 'WEB' || !o.status) return []
  return (NEXT[o.status] ?? []).filter((to) => {
    if (to === 'SHIPPING') return o.fulfillment !== 'PICKUP'
    if (to === 'READY_PICKUP') return o.fulfillment === 'PICKUP'
    return true
  })
}

export function isValidTransition(o: Parameters<typeof nextStatuses>[0], to: OrderStatus): boolean {
  return nextStatuses(o).includes(to)
}

export const ACTION_LABEL: Partial<Record<OrderStatus, string>> = {
  CONFIRMED: 'Xác nhận đơn',
  PACKING: 'Bắt đầu đóng gói',
  SHIPPING: 'Giao cho vận chuyển',
  READY_PICKUP: 'Sẵn sàng cho khách nhận',
  COMPLETED: 'Hoàn tất đơn',
  CANCELLED: 'Hủy đơn',
}

export interface TimelineStep {
  status: OrderStatus
  label: string
  state: 'done' | 'current' | 'todo'
}

/** Mốc xử lý của đơn web theo hình thức nhận (giao / nhận tại shop). */
export function timeline(o: { status?: OrderStatus; fulfillment?: Fulfillment }): TimelineStep[] {
  const path: OrderStatus[] = ['NEW', 'CONFIRMED', 'PACKING', o.fulfillment === 'PICKUP' ? 'READY_PICKUP' : 'SHIPPING', 'COMPLETED']
  if (o.status === 'CANCELLED') return [{ status: 'NEW', label: STATUS_LABEL.NEW, state: 'done' }, { status: 'CANCELLED', label: STATUS_LABEL.CANCELLED, state: 'current' }]
  const idx = path.indexOf(o.status ?? 'NEW')
  return path.map((s, i) => ({
    status: s,
    label: STATUS_LABEL[s],
    state: idx < 0 ? 'done' : i < idx ? 'done' : i === idx ? 'current' : 'todo',
  }))
}

/** Liên kết nhắn khách: Zalo theo SĐT; Messenger tìm theo tên trang (không có PSID ở mock). */
export function zaloLink(phone?: string | null): string | null {
  const p = (phone ?? '').replace(/\D/g, '')
  return p ? `https://zalo.me/${p.startsWith('0') ? '84' + p.slice(1) : p}` : null
}
export const messengerLink = (page = 'symaishop') => `https://m.me/${page}`

export const CHANNEL_LABEL = { POS: 'Tại quầy', WEB: 'Web' } as const
export const PAYMENT_LABEL = { UNPAID: 'Chưa thanh toán', PARTIAL: 'Thanh toán một phần', PAID: 'Đã thanh toán', REFUNDED: 'Đã hoàn tiền' } as const
export const FULFILLMENT_LABEL = { IN_STORE: 'Tại quầy', DELIVERY: 'Giao tận nơi', PICKUP: 'Nhận tại shop' } as const
