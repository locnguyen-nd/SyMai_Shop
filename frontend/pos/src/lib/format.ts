const vnd = new Intl.NumberFormat('vi-VN')

/** 2060000 → "2.060.000" (tiền luôn là số nguyên VND). */
export function formatVND(amount: number | null | undefined, withUnit = false): string {
  if (amount == null) return '—'
  return vnd.format(amount) + (withUnit ? 'đ' : '')
}

const dateFmt = new Intl.DateTimeFormat('vi-VN', { timeZone: 'Asia/Ho_Chi_Minh', day: '2-digit', month: '2-digit', year: 'numeric' })
const dateTimeFmt = new Intl.DateTimeFormat('vi-VN', {
  timeZone: 'Asia/Ho_Chi_Minh', day: '2-digit', month: '2-digit', year: '2-digit', hour: '2-digit', minute: '2-digit',
})

/** "2026-12-20" hoặc RFC3339 → "20/12/2026" theo giờ Việt Nam. */
export function formatDate(value: string | null | undefined): string {
  if (!value) return '—'
  const d = /^\d{4}-\d{2}-\d{2}$/.test(value) ? new Date(value + 'T00:00:00+07:00') : new Date(value)
  return dateFmt.format(d)
}

export function formatDateTime(value: string | null | undefined): string {
  if (!value) return '—'
  return dateTimeFmt.format(new Date(value))
}
