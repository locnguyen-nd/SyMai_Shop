import { describe, expect, it } from 'vitest'
import { categoriesFor, monthStartVN, recurringLabel, summarize, todayVN, toRecurringInput, validateEntry, withRunningBalance } from './cashLogic'
import { listOf } from '../../lib/listOf'
import type { CashCategory, LedgerRow } from './types'

const row = (direction: 'IN' | 'OUT', amount: number): LedgerRow => ({ at: '2026-12-01', account: 'CASH', direction, amount, source: 'SALE', ref_id: 1 })
const cats: CashCategory[] = [
  { id: 1, name: 'Tiền điện', direction: 'OUT', kind: 'RECURRING', is_opex: true },
  { id: 2, name: 'Thu khác', direction: 'IN', kind: 'VARIABLE', is_opex: true },
  { id: 3, name: 'Cũ', direction: 'OUT', kind: 'VARIABLE', is_opex: true, is_active: false },
]

describe('sổ quỹ', () => {
  it('số dư chạy và cuối kỳ = đầu kỳ + thu − chi', () => {
    const rows = [row('IN', 1_000_000), row('OUT', 300_000), row('IN', 50_000)]
    const v = withRunningBalance(5_000_000, rows)
    expect(v.map((r) => r.balance)).toEqual([6_000_000, 5_700_000, 5_750_000])
    expect(summarize(5_000_000, rows)).toEqual({ totalIn: 1_050_000, totalOut: 300_000, closing: 5_750_000 })
    expect(summarize(5_000_000, [])).toEqual({ totalIn: 0, totalOut: 0, closing: 5_000_000 })
  })
  it('ngày theo giờ VN (UTC+7) qua nửa đêm', () => {
    const t = Date.parse('2026-12-31T20:00:00Z') // 03:00 01/01/2027 VN
    expect(todayVN(t)).toBe('2027-01-01')
    expect(monthStartVN(t)).toBe('2027-01-01')
  })
  it('danh mục theo chiều, bỏ danh mục tắt', () => {
    expect(categoriesFor(cats, 'OUT').map((c) => c.id)).toEqual([1])
    expect(categoriesFor(cats, 'IN').map((c) => c.id)).toEqual([2])
  })
  it('validate phiếu: sai chiều, thiếu tiền', () => {
    expect(validateEntry({ direction: 'IN', categoryId: '1', amount: '0', categories: cats })).toEqual({ category_id: 'Danh mục không đúng chiều thu/chi', amount: 'Nhập số tiền lớn hơn 0' })
    expect(validateEntry({ direction: 'OUT', categoryId: '1', amount: '900000', categories: cats })).toEqual({})
  })
  it('chi định kỳ: nhãn và body theo tần suất, kẹp ngày 1–28', () => {
    expect(recurringLabel({ frequency: 'MONTHLY', day_of_month: 5 })).toBe('Hằng tháng, ngày 5')
    expect(recurringLabel({ frequency: 'WEEKLY', weekday: 0 })).toBe('Hằng tuần, Chủ nhật')
    const f = { categoryId: '1', name: ' Điện ', amount: '900000', account: 'BANK' as const, frequency: 'MONTHLY' as const, day: '31', weekday: '2', autoPost: false, isActive: true }
    expect(toRecurringInput(f)).toEqual({ category_id: 1, name: 'Điện', amount: 900000, account: 'BANK', frequency: 'MONTHLY', day_of_month: 28, auto_post: false, is_active: true })
    expect(toRecurringInput({ ...f, frequency: 'WEEKLY' }).weekday).toBe(2)
  })
  it('listOf nhận mảng trần hoặc {items}', () => {
    expect(listOf([1, 2])).toEqual([1, 2])
    expect(listOf({ items: [3] })).toEqual([3])
    expect(listOf(undefined)).toEqual([])
  })
})
