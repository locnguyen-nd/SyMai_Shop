import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { ScanReview, needsReview, summaryText, type ScanLine, type ScanResult } from './ScanReview'

vi.mock('../../lib/api', async () => {
  const { createApiClient } = await import('@symai/api')
  return { api: createApiClient({ baseUrl: 'http://localhost/v1', fetch: (r) => globalThis.fetch(r) }) }
})

const line = (p: Partial<ScanLine>): ScanLine => ({ line_no: 1, raw_name: 'x', qty: 1, unit_text: null, unit_cost: 1000, product_id: null, product_name: null, status: 'UNMATCHED', warnings: [], ...p })

describe('ScanReview', () => {
  it('đếm dòng chưa khớp và nhận biết cần xem lại', () => {
    const ls = [line({}), line({ line_no: 2, status: 'MATCHED' })]
    expect(summaryText(ls)).toBe('Đã đọc 2 dòng, 1 dòng chưa khớp sản phẩm.')
    expect(needsReview(ls)).toBe(true)
    expect(needsReview([line({ status: 'MATCHED' })])).toBe(false)
    expect(needsReview([line({ status: 'MATCHED', warnings: ['QTY_SCALED'] })])).toBe(true)
    expect(needsReview([line({ status: 'MATCHED', warnings: ['EXPIRY_SUGGESTED'] })])).toBe(false)
  })

  it('hiện dòng chưa khớp kèm ô tìm sản phẩm và cảnh báo số liệu', () => {
    const scan: ScanResult = { id: 3, receipt_id: 27, lines: [line({ raw_name: '20125-lon sua tu 7 nga', qty: 2, unit_cost: 17870, warnings: ['QTY_SCALED'] })] }
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ScanReview scan={scan} onChange={() => undefined} onOpen={() => undefined} />
      </QueryClientProvider>,
    )
    expect(screen.getByText('Đã đọc 1 dòng, 1 dòng chưa khớp sản phẩm.')).toBeInTheDocument()
    expect(screen.getByText('Chưa khớp')).toBeInTheDocument()
    expect(screen.getByLabelText('Tìm sản phẩm cho dòng 1')).toBeInTheDocument()
    expect(screen.getByText(/tự chia 1000/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Tạo sản phẩm mới/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Mở phiếu nháp' })).toBeEnabled()
  })
})
