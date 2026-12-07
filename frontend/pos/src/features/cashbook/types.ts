import type { Schemas } from '@symai/api'

/**
 * Sổ quỹ (O-13) — MOCK: backend chưa có. Spec chỉ khai CashEntry/CashEntryInput/RecurringExpenseInput;
 * các kiểu dưới đây là giả định của FE cho response chưa có schema (cần plan bổ sung vào openapi).
 */
export type CashEntryInput = Schemas['CashEntryInput']
export type CashEntry = Schemas['CashEntry']
export type RecurringInput = Schemas['RecurringExpenseInput']

export type Direction = 'IN' | 'OUT'
export type Account = 'CASH' | 'BANK'
export type EntryStatus = 'POSTED' | 'PENDING' | 'CANCELLED'

export interface CashCategory {
  id: number
  name: string
  direction: Direction
  kind: 'RECURRING' | 'VARIABLE'
  is_opex: boolean
  is_active?: boolean
}
export interface Recurring extends RecurringInput {
  id: number
  next_run_date: string
}
export interface LedgerRow {
  at: string
  account: Account
  direction: Direction
  amount: number
  source: string
  ref_id: number | null
}
export interface CashbookReport {
  account?: Account
  from: string
  to: string
  opening_balance: number
  closing_balance: number
  rows: LedgerRow[]
}
export interface NetProfitMonth {
  month: string
  gross_profit: number
  other_income: number
  opex: number
  net_profit: number
}

export const SOURCE_LABEL: Record<string, string> = {
  SALE: 'Bán hàng',
  DEBT_PAYMENT: 'Khách trả nợ',
  SUPPLIER_PAYMENT: 'Trả NCC',
  CASH_ENTRY: 'Thu/chi sổ quỹ',
}
export const ACCOUNT_LABEL: Record<Account, string> = { CASH: 'Tiền mặt', BANK: 'Ngân hàng' }
export const STATUS_LABEL: Record<EntryStatus, string> = { POSTED: 'Đã ghi', PENDING: 'Chờ xác nhận', CANCELLED: 'Đã hủy' }
