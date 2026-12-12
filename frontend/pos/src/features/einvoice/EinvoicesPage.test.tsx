import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { http, HttpResponse } from 'msw'
import { server } from '@symai/api/mock/node'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useAuth } from '../../auth/store'
import { EinvoicesPage } from './EinvoicesPage'
import { buyerErrors } from './BuyerFields'

vi.mock('../../lib/api', async () => {
  const { createApiClient } = await import('@symai/api')
  return { api: createApiClient({ baseUrl: 'http://localhost/v1', fetch: (r) => globalThis.fetch(r) }) }
})

beforeEach(() => {
  useAuth.setState({ status: 'authenticated', token: 'mock.1.1', user: { id: 1, username: 'owner', full_name: 'Chủ shop', role: 'OWNER', max_discount_pct: 100 } })
})

describe('buyerErrors', () => {
  it('MST rỗng hợp lệ; sai độ dài lỗi; có MST phải có tên', () => {
    expect(buyerErrors({ name: '', tax_code: '', address: '', email: '' })).toEqual({})
    expect(buyerErrors({ name: 'A', tax_code: '123', address: '', email: '' }).tax_code).toBeTruthy()
    expect(buyerErrors({ name: '', tax_code: '0312345678', address: '', email: '' }).name).toBeTruthy()
    expect(buyerErrors({ name: 'A', tax_code: '0312345678123', address: '', email: 'x' }).email).toBeTruthy()
  })
})

describe('EinvoicesPage', () => {
  it('liệt kê, cảnh báo cần xử lý và thử lại hóa đơn lỗi', async () => {
    const items = [
      { id: 7, order_id: 70, order_code: 'SM0070', kind: 'ISSUE', status: 'NEEDS_ACTION', total_amount: 100000, buyer: { name: 'Cty X', tax_code: '0312345678' }, last_error: 'MST sai', created_at: new Date().toISOString() },
      { id: 8, order_id: 80, order_code: 'SM0080', kind: 'ISSUE', status: 'ISSUED', invoice_no: '5', series: 'C27TYY', total_amount: 50000, buyer: {}, created_at: new Date().toISOString() },
    ]
    let retried = 0
    server.use(
      http.get('*/v1/einvoices', () => HttpResponse.json({ items, next_cursor: null })),
      http.get('*/v1/reports/einvoice', () => HttpResponse.json({ by_status: { NEEDS_ACTION: 1, ISSUED: 1 }, issued_by_day: [], mode: 'ALL', enabled: true, quota_remaining: 50 })),
      http.post('*/v1/einvoices/7/retry', () => { retried++; return HttpResponse.json({ ...items[0], status: 'PENDING' }, { status: 202 }) }),
    )
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(<QueryClientProvider client={qc}><MemoryRouter><EinvoicesPage /></MemoryRouter></QueryClientProvider>)
    expect(await screen.findByText(/1 hóa đơn cần xử lý/)).toBeInTheDocument()
    expect(screen.getByText(/sắp hết/)).toBeInTheDocument()
    await userEvent.click((await screen.findAllByRole('button', { name: 'Thử lại' }))[0])
    await waitFor(() => expect(retried).toBe(1))
  })
})
