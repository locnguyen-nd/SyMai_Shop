import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { server } from '@symai/api/mock/node'
import { describe, expect, it, vi } from 'vitest'
import { OrderRoute } from './OrderByCode'

vi.mock('../../lib/api', async () => {
  const { createApiClient } = await import('@symai/api')
  return { api: createApiClient({ baseUrl: 'http://localhost/v1', fetch: (r) => globalThis.fetch(r) }) }
})
vi.mock('./OrderDetailPage', () => ({ OrderDetailPage: () => <div>CHI-TIET</div> }))

function Where() {
  return <div data-testid="loc">{useLocation().pathname}</div>
}

function setup(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/orders/:ref" element={<><OrderRoute /><Where /></>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('OrderRoute', () => {
  it('id số hiển thị thẳng chi tiết đơn', async () => {
    setup('/orders/15')
    expect(await screen.findByText('CHI-TIET')).toBeInTheDocument()
  })

  it('mã đơn được tra rồi chuyển sang /orders/:id', async () => {
    server.use(http.get('*/v1/orders/lookup', () => HttpResponse.json([{ id: 99, code: 'SM2612120004' }, { id: 5, code: 'SM2612120040' }])))
    setup('/orders/SM2612120004')
    expect(await screen.findByText('CHI-TIET')).toBeInTheDocument()
    expect(screen.getByTestId('loc')).toHaveTextContent('/orders/99')
  })

  it('mã không tồn tại hiển thị trang không tìm thấy', async () => {
    server.use(http.get('*/v1/orders/lookup', () => HttpResponse.json([])))
    setup('/orders/SM0000000000')
    expect(await screen.findByText(/không tìm thấy|404/i)).toBeInTheDocument()
  })
})
