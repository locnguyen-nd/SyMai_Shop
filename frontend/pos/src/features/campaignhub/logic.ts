/** Logic thuần của trang Chiến dịch (hub): nhãn, định dạng chỉ số do server trả (GET /admin/campaigns/unified). */
import type { Schemas } from '@symai/api'
import { formatVND } from '../../lib/format'

export type HubKind = Schemas['HubRow']['kind']
export type HubStatus = Schemas['HubRow']['status']
export type HubRow = Schemas['HubRow']
export type HubMetric = Schemas['HubMetric']

export const KIND_LABEL: Record<HubKind, string> = { wheel: 'Vòng quay', gift: 'Tặng quà', promo: 'Khuyến mãi', flash: 'Flash sale', voucher: 'Voucher' }
export const STATUS_LABEL: Record<HubStatus, string> = { running: 'Đang chạy', upcoming: 'Sắp chạy', ended: 'Đã kết thúc', paused: 'Tạm dừng', draft: 'Nháp' }

/** Chỉ số chính đã định dạng, theo mã `label` của server. */
export function metricText(m: HubMetric): string {
  const total = m.total
  switch (m.label) {
    case 'budget': return total != null ? `Ngân sách ${formatVND(m.value, true)} / ${formatVND(total, true)}` : `Đã chi ${formatVND(m.value, true)}`
    case 'numbers': return total != null ? `Đã cấp ${m.value} / ${total} số` : `Đã cấp ${m.value} số`
    case 'gifts': return `Đã tặng ${m.value}${total != null ? ` / ${total}` : ''} quà`
    case 'items': return `${m.value} mục`
    case 'slots': return `Đã bán ${m.value} / ${total ?? '∞'} suất`
    case 'uses': return `Đã dùng ${m.value}${total != null ? ` / ${total}` : ''} lượt`
  }
}

/** Trang chi tiết riêng (vòng quay); loại khác mở tab loại. */
export const rowHref = (r: Pick<HubRow, 'kind' | 'id'>) => (r.kind === 'wheel' ? `/campaigns/${r.id}` : undefined)

/** "Còn 3 ngày" / "Còn 5 giờ" / "Còn 20 phút" / "" nếu đã hết. */
export function remainingText(ends: string, now = Date.now()): string {
  const ms = Date.parse(ends) - now
  if (!(ms > 0)) return ''
  const m = Math.floor(ms / 60_000)
  if (m >= 1440) return `Còn ${Math.floor(m / 1440)} ngày`
  if (m >= 60) return `Còn ${Math.floor(m / 60)} giờ`
  return `Còn ${Math.max(1, m)} phút`
}
