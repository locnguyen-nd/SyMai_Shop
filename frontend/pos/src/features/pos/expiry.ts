/** Ngưỡng cảnh báo cận date (ngày) — BR/wireframe: lô FEFO sẽ xuất còn < 90 ngày. */
export const NEAR_EXPIRY_DAYS = 90

const dayFmt = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Ho_Chi_Minh', year: 'numeric', month: '2-digit', day: '2-digit' })

/** Số ngày từ hôm nay (giờ Việt Nam) đến `date` (YYYY-MM-DD); âm nếu đã quá hạn. */
export function daysUntil(date: string | null | undefined, now: Date = new Date()): number | null {
  if (!date) return null
  const today = dayFmt.format(now) // YYYY-MM-DD theo Asia/Ho_Chi_Minh
  const ms = Date.parse(date.slice(0, 10) + 'T00:00:00Z') - Date.parse(today + 'T00:00:00Z')
  return Math.round(ms / 86_400_000)
}

export function isNearExpiry(date: string | null | undefined, now: Date = new Date()): boolean {
  const d = daysUntil(date, now)
  return d !== null && d < NEAR_EXPIRY_DAYS
}
