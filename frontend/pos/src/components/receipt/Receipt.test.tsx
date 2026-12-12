import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Receipt } from './Receipt'
import type { ReceiptData } from './receiptData'

const base: ReceiptData = {
  code: 'SM2612120022', createdAt: '2026-12-12T03:00:00Z', cashier: 'Lan', customerName: null,
  lines: [{ name: 'Sữa Meiji 0 800g', unit: 'Lon', qty: 1, unitPrice: 8000, discount: 0, lineTotal: 8000 }],
  gifts: [], subtotal: 8000, discount: 0, total: 8000, cashReceived: null, change: 0, transfer: 0, debt: 0, debtBefore: null, debtAfter: null,
} as unknown as ReceiptData

describe('Receipt gọn — 1 QR theo phương thức', () => {
  it('đơn chưa trả CK: in VietQR thanh toán, không in QR Zalo', () => {
    render(<Receipt data={{ ...base, payQr: { payload: '0002', amount: 8000, content: 'SM2612120022' } }} />)
    expect(screen.getByTestId('receipt-payqr')).toHaveTextContent('SM2612120022')
    expect(screen.queryByLabelText('QR Zalo shop')).toBeNull()
  })
  it('đã trả / tiền mặt: chỉ 1 QR Zalo, không VietQR', () => {
    render(<Receipt data={base} />)
    expect(screen.queryByTestId('receipt-payqr')).toBeNull()
    expect(screen.getAllByRole('img')).toHaveLength(1)
  })
})
