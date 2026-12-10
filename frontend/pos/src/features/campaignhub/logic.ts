/** Logic thuần của trang Chiến dịch (hub): chuẩn hóa trạng thái và gộp 5 loại về một danh sách. */

export type HubKind = 'wheel' | 'gift' | 'promo' | 'flash' | 'voucher'
export type HubStatus = 'running' | 'upcoming' | 'ended' | 'paused' | 'draft'

export const KIND_LABEL: Record<HubKind, string> = { wheel: 'Vòng quay', gift: 'Tặng quà', promo: 'Khuyến mãi', flash: 'Flash sale', voucher: 'Voucher' }
export const STATUS_LABEL: Record<HubStatus, string> = { running: 'Đang chạy', upcoming: 'Sắp chạy', ended: 'Đã kết thúc', paused: 'Tạm dừng', draft: 'Nháp' }

export interface HubRow {
  key: string
  kind: HubKind
  id: number | string
  name: string
  status: HubStatus
  starts_at: string
  ends_at: string
  /** Chỉ số chính theo loại (đã định dạng sẵn). */
  metric: string
  /** 0–100, null = không có thanh tiến độ. */
  progress: number | null
  /** Trang chi tiết riêng (vòng quay); loại khác mở tab loại. */
  href?: string
}

/** Trạng thái theo cờ bật/tắt + thời gian: hết hạn ưu tiên, rồi tắt, rồi chưa tới giờ. */
export function timeStatus(active: boolean, starts: string, ends: string, now = Date.now()): HubStatus {
  if (Date.parse(ends) <= now) return 'ended'
  if (!active) return 'paused'
  if (Date.parse(starts) > now) return 'upcoming'
  return 'running'
}

export function campaignStatus(s: 'DRAFT' | 'ACTIVE' | 'PAUSED' | 'ENDED', starts: string, ends: string, now = Date.now()): HubStatus {
  if (s === 'DRAFT') return 'draft'
  if (s === 'PAUSED') return 'paused'
  if (s === 'ENDED' || Date.parse(ends) <= now) return 'ended'
  return Date.parse(starts) > now ? 'upcoming' : 'running'
}

export function promoStatusOf(s: 'SCHEDULED' | 'ACTIVE' | 'ENDED' | 'DISABLED' | undefined, starts: string, ends: string, now = Date.now()): HubStatus {
  if (s === 'DISABLED') return Date.parse(ends) <= now ? 'ended' : 'paused'
  if (s === 'ENDED') return 'ended'
  return timeStatus(true, starts, ends, now)
}

export const pct = (used: number, total: number | null | undefined) => (total && total > 0 ? Math.min(100, Math.round((used / total) * 100)) : null)

export function countBy(rows: HubRow[]): Record<HubStatus | 'all', number> {
  const c = { all: rows.length, running: 0, upcoming: 0, ended: 0, paused: 0, draft: 0 }
  for (const r of rows) c[r.status]++
  return c
}

/** "Còn 3 ngày" / "Còn 5 giờ" / "Còn 20 phút" / "" nếu đã hết. */
export function remainingText(ends: string, now = Date.now()): string {
  const ms = Date.parse(ends) - now
  if (!(ms > 0)) return ''
  const m = Math.floor(ms / 60_000)
  if (m >= 1440) return `Còn ${Math.floor(m / 1440)} ngày`
  if (m >= 60) return `Còn ${Math.floor(m / 60)} giờ`
  return `Còn ${Math.max(1, m)} phút`
}

/** Sắp hết hạn: đang chạy và còn ≤ 3 ngày. */
export const expiringSoon = (r: HubRow, now = Date.now()) => r.status === 'running' && Date.parse(r.ends_at) - now <= 3 * 86_400_000

const ORDER: Record<HubStatus, number> = { running: 0, upcoming: 1, paused: 2, draft: 3, ended: 4 }
/** Đang chạy trước, sắp chạy, ...; trong cùng trạng thái: hết hạn sớm lên trước (đã kết thúc: mới nhất trước). */
export function sortRows(rows: HubRow[]): HubRow[] {
  return [...rows].sort((a, b) => ORDER[a.status] - ORDER[b.status] || (a.status === 'ended' ? Date.parse(b.ends_at) - Date.parse(a.ends_at) : Date.parse(a.ends_at) - Date.parse(b.ends_at)))
}
