import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { server } from '@symai/api/mock/node'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { ReceiptData } from '../../components/receipt/receiptData'
import { ReceiptActions } from './ReceiptActions'

vi.mock('../../lib/api', async () => {
  const { createApiClient } = await import('@symai/api')
  return { api: createApiClient({ baseUrl: 'http://localhost/v1', fetch: (r) => globalThis.fetch(r) }) }
})
vi.mock('../../lib/env', () => ({ env: { apiBase: 'http://localhost/v1' } }))

const data: ReceiptData = {
  code: 'SM2612120001', createdAt: '2026-12-12T03:00:00Z', cashier: 'Hương', customerName: 'Lan',
  lines: [{ name: 'Sữa Meiji 0', unit: 'Lon', qty: 1, unitPrice: 520000, discount: 0, lineTotal: 520000 }],
  subtotal: 520000, discount: 0, total: 520000, cashReceived: 600000, change: 80000, transfer: 0, debt: 0, debtBefore: null, debtAfter: null,
}

const PNG = Uint8Array.from(atob('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=='), (c) => c.charCodeAt(0))

function setup(extra: Partial<Parameters<typeof ReceiptActions>[0]> = {}) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const onPrint = vi.fn()
  const onPaper = vi.fn()
  render(
    <QueryClientProvider client={qc}>
      <ReceiptActions orderId={7} data={data} paper="K80" onPaper={onPaper} onPrint={onPrint} printMsg={null} {...extra} />
    </QueryClientProvider>,
  )
  return { onPrint, onPaper }
}

afterEach(() => {
  vi.restoreAllMocks()
  // Web Share là thuộc tính của navigator dùng chung giữa các test: luôn trả về trạng thái không hỗ trợ.
  Object.assign(navigator, { share: undefined, canShare: undefined })
})

describe('ReceiptActions', () => {
  it('hiện ảnh xem trước từ server, nút In gọi onPrint, đổi khổ giấy', async () => {
    server.use(http.get('*/v1/orders/7/receipt', ({ request }) => {
      expect(new URL(request.url).searchParams.get('format')).toBe('png')
      return new HttpResponse(PNG, { headers: { 'Content-Type': 'image/png' } })
    }))
    const { onPrint, onPaper } = setup()
    expect(await screen.findByTestId('receipt-preview', {}, { timeout: 5000 })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: /In hóa đơn K80/ }))
    expect(onPrint).toHaveBeenCalled()
    await userEvent.click(screen.getByRole('button', { name: 'K58' }))
    expect(onPaper).toHaveBeenCalledWith('K58')
  })

  it('server lỗi thì xem trước bằng bản dựng ở client; Lưu PDF báo lỗi rõ', async () => {
    server.use(http.get('*/v1/orders/7/receipt', () => new HttpResponse(null, { status: 500 })))
    setup()
    expect(await screen.findByTestId('receipt', {}, { timeout: 5000 })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Lưu PDF' }))
    await waitFor(() => expect(screen.getByText(/Không tạo được file hóa đơn/)).toBeInTheDocument(), { timeout: 5000 })
  })

  it('Chia sẻ dùng Web Share API khi hỗ trợ file', async () => {
    server.use(http.get('*/v1/orders/7/receipt', () => new HttpResponse(PNG, { headers: { 'Content-Type': 'image/png' } })))
    const share = vi.fn().mockResolvedValue(undefined)
    Object.assign(navigator, { share, canShare: () => true })
    setup()
    await screen.findByTestId('receipt-preview', {}, { timeout: 5000 })
    await userEvent.click(screen.getByRole('button', { name: 'Chia sẻ' }))
    await waitFor(() => expect(share).toHaveBeenCalled(), { timeout: 5000 })
    expect(share.mock.calls[0][0].files[0].name).toBe('hoa-don-SM2612120001.png')
  })
})
