import type { Schemas } from '@symai/api'

/**
 * Đặt hàng NCC (O-15) — MOCK: backend chưa có. Spec chỉ khai PurchaseOrderInput; kiểu PO trả về
 * (code, status, supplier_name, items[] có tên SP/ĐVT, received_base_qty...) là giả định của FE theo schema.sql
 * (purchase_orders/purchase_order_items) — cần plan bổ sung schema response vào openapi.
 */
export type PurchaseOrderInput = Schemas['PurchaseOrderInput']
export type PoStatus = 'DRAFT' | 'SENT' | 'PARTIAL' | 'RECEIVED' | 'CANCELLED'

export interface PoItem {
  id?: number
  product_id: number
  product_name: string
  unit_id: number
  unit_name: string
  factor?: number
  qty: number
  base_qty?: number
  est_unit_cost: number | null
  received_base_qty?: number
  /** Chỉ có ở kết quả gợi ý (from-low-stock): để chủ shop hiểu vì sao gợi ý số này. */
  on_hand?: number
  sold_30d?: number
  on_order?: number
}
export interface PurchaseOrder {
  id: number
  code: string
  supplier_id: number
  supplier_name: string
  status: PoStatus
  expected_date: string | null
  note: string | null
  sent_at: string | null
  created_at: string
  items: PoItem[]
}
export interface SendResult {
  text: string
  pdf_url: string
}
export interface ReceiptDraft {
  id: number
  code?: string
}

export const PO_STATUS_LABEL: Record<PoStatus, string> = {
  DRAFT: 'Nháp', SENT: 'Đã gửi', PARTIAL: 'Nhận một phần', RECEIVED: 'Đã nhận đủ', CANCELLED: 'Đã hủy',
}
