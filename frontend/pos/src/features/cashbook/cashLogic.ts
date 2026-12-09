import type { Account, CashCategory, Direction, RecurringInput } from './types'

/** Ngày hôm nay theo giờ VN, dạng YYYY-MM-DD. */
export const todayVN = (now = Date.now()) => new Date(now + 7 * 3_600_000).toISOString().slice(0, 10)
export const monthStartVN = (now = Date.now()) => todayVN(now).slice(0, 8) + '01'

export function categoriesFor(cats: CashCategory[], direction: Direction): CashCategory[] {
  return cats.filter((c) => c.direction === direction && c.is_active !== false)
}

export function validateEntry(f: { direction: Direction; categoryId: string; amount: string; categories: CashCategory[] }): Record<string, string> {
  const e: Record<string, string> = {}
  const cat = f.categories.find((c) => String(c.id) === f.categoryId)
  if (!cat) e.category_id = 'Chọn danh mục'
  else if (cat.direction !== f.direction) e.category_id = 'Danh mục không đúng chiều thu/chi'
  if (!(Number(f.amount) >= 1)) e.amount = 'Nhập số tiền lớn hơn 0'
  return e
}

export function recurringLabel(r: Pick<RecurringInput, 'frequency' | 'day_of_month' | 'weekday'>): string {
  if (r.frequency === 'WEEKLY') {
    const d = r.weekday ?? 0
    return `Hằng tuần, ${d === 0 ? 'Chủ nhật' : `Thứ ${d + 1}`}`
  }
  return `Hằng tháng, ngày ${r.day_of_month ?? 1}`
}

/** Dựng body PATCH/POST: chỉ gửi trường hợp lệ theo tần suất (ngày trong tháng 1–28, thứ 0–6). */
export function toRecurringInput(f: {
  categoryId: string; name: string; amount: string; account: Account; frequency: 'MONTHLY' | 'WEEKLY'
  day: string; weekday: string; autoPost: boolean; isActive: boolean
}): RecurringInput {
  const base: RecurringInput = {
    category_id: Number(f.categoryId), name: f.name.trim(), amount: Number(f.amount), account: f.account,
    frequency: f.frequency, auto_post: f.autoPost, is_active: f.isActive,
  }
  if (f.frequency === 'MONTHLY') base.day_of_month = Math.min(28, Math.max(1, Number(f.day) || 1))
  else base.weekday = Math.min(6, Math.max(0, Number(f.weekday) || 0))
  return base
}

export function validateRecurring(f: { categoryId: string; name: string; amount: string }): Record<string, string> {
  const e: Record<string, string> = {}
  if (!f.categoryId) e.category_id = 'Chọn danh mục'
  if (!f.name.trim()) e.name = 'Nhập tên khoản chi'
  if (!(Number(f.amount) >= 1)) e.amount = 'Nhập số tiền lớn hơn 0'
  return e
}

export const toNumber = (v: string) => Number(v.replace(/\D/g, '')) || 0
