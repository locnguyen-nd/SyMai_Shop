import type { Schemas } from '@symai/api'

/**
 * Sổ quỹ (O-13) — nối API thật (openapi 0.7.0). Các kiểu dưới đây thu hẹp trường optional của schema.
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
export type CashbookReport = Schemas['CashbookReport']
export interface AccountBalance { account: Account; opening: number; total_in: number; total_out: number; closing: number }
export interface SourceTotal { source: string; total_in: number; total_out: number }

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
