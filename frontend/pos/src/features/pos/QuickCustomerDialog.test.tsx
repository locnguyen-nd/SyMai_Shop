import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { server } from '@symai/api/mock/node'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { QuickCustomerDialog } from './QuickCustomerDialog'

vi.mock('../../lib/api', async () => {
  const { createApiClient } = await import('@symai/api')
  return { api: createApiClient({ baseUrl: 'http://localhost/v1', fetch: (r) => globalThis.fetch(r) }) }
})

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function () { this.setAttribute('open', '') }
  HTMLDialogElement.prototype.close = function () { this.removeAttribute('open') }
})

function setup(initialText: string) {
  const onCreated = vi.fn()
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  render(
    <QueryClientProvider client={qc}>
      <QuickCustomerDialog open initialText={initialText} onClose={() => undefined} onCreated={onCreated} />
    </QueryClientProvider>,
  )
  return onCreated
}

describe('QuickCustomerDialog', () => {
  it('điền sẵn SĐT khi đang gõ số, tạo khách rồi trả khách vừa tạo', async () => {
    let body: unknown
    server.use(http.post('*/v1/customers', async ({ request }) => {
      body = await request.json()
      return HttpResponse.json({ id: 77, code: 'KH000077', name: 'Chị Hoa', phone: '84912345678', debt_balance: 0, debt_limit: 0, total_spent: 0, created_at: new Date().toISOString() }, { status: 201 })
    }))
    const onCreated = setup('0912345678')
    expect(screen.getByLabelText(/Số điện thoại/)).toHaveValue('0912345678')
    await userEvent.type(screen.getByLabelText(/Tên khách/), 'Chị Hoa')
    await userEvent.click(screen.getByRole('button', { name: /Lưu và chọn khách/ }))
    await waitFor(() => expect(onCreated).toHaveBeenCalled())
    expect(body).toEqual({ name: 'Chị Hoa', phone: '0912345678' })
    expect(onCreated.mock.calls[0][0].id).toBe(77)
  })

  it('điền sẵn tên khi đang gõ chữ; thiếu SĐT thì báo lỗi, không gọi API', async () => {
    const onCreated = setup('Hoa')
    expect(screen.getByLabelText(/Tên khách/)).toHaveValue('Hoa')
    await userEvent.click(screen.getByRole('button', { name: /Lưu và chọn khách/ }))
    expect(await screen.findByText(/SĐT gồm 10 số/)).toBeInTheDocument()
    expect(onCreated).not.toHaveBeenCalled()
  })

  it('SĐT đã có khách khác: báo lỗi tại ô SĐT', async () => {
    server.use(http.post('*/v1/customers', () => HttpResponse.json({ type: 'x', title: 'Số điện thoại đã tồn tại', status: 409, code: 'PHONE_EXISTS' }, { status: 409, headers: { 'Content-Type': 'application/problem+json' } })))
    setup('0912345678')
    await userEvent.type(screen.getByLabelText(/Tên khách/), 'A')
    await userEvent.click(screen.getByRole('button', { name: /Lưu và chọn khách/ }))
    expect(await screen.findByText(/đã có khách khác/)).toBeInTheDocument()
  })
})
