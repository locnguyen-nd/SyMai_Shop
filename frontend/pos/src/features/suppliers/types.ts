export interface Aging {
  d0_30: number
  d31_60: number
  over_60: number
}
export interface SupplierRow {
  id: number
  code: string
  name: string
  phone: string | null
  address: string | null
  debt_balance: number
  aging?: Aging
}
export interface LedgerEntry {
  type: 'OPENING' | 'RECEIPT' | 'PAYMENT' | 'RETURN' | 'ADJUST'
  amount: number
  ref_code: string | null
  note?: string | null
  created_at: string
}
export interface DebtDetail {
  /** Backend không trả; giữ tùy chọn cho mock. */
  supplier?: SupplierRow
  balance: number
  aging: Aging
  entries: LedgerEntry[]
}
export const ENTRY_LABEL: Record<LedgerEntry['type'], string> = {
  OPENING: 'Nợ đầu kỳ',
  RECEIPT: 'Nhập hàng',
  PAYMENT: 'Trả nợ',
  RETURN: 'Trả hàng NCC',
  ADJUST: 'Điều chỉnh',
}
