import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { server } from '@symai/api/mock/node'
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { useAuth } from '../../auth/store'
import type { CartLine } from './cartStore'
import { calcTotals } from './money'
import { PaymentModal, type PaySession } from './PaymentModal'

// openapi-fetch giữ bản fetch gốc từ lúc tạo client → bọc để đi qua MSW.
vi.mock('../../lib/api', async () => {
  const { createApiClient } = await import('@symai/api')
  return { api: createApiClient({ baseUrl: 'http://localhost/v1', fetch: (r) => globalThis.fetch(r) }) }
})

beforeAll(() => {
  // jsdom chưa có showModal.
  HTMLDialogElement.prototype.showModal = function () {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function () {
    this.removeAttribute('open')
  }
})

const line: CartLine = {
  lid: 'l1', unit_id: 101, product_id: 1, product_name: 'Sữa Meiji số 0 800g', unit_name: 'Lon', factor: 1,
  price: 520000, qty: 1, discount: 0, units: [], nearest_expiry: null, available_base_qty: 8,
}
const session = (id: number): PaySession => ({
  id, mode: 'CASH', lines: [line], customer: null, orderDiscount: 0, note: '', totals: calcTotals([line], 0),
})
const order = { id: 1, code: 'SM2612060012', total: 520000, change_amount: 0, payments: [{ method: 'CASH', amount: 520000 }], items: [], created_at: new Date().toISOString() }

function renderModal(s: PaySession) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const onPaid = vi.fn()
  const ui = (sess: PaySession) => (
    <QueryClientProvider client={qc}>
      <PaymentModal session={sess} onPaid={onPaid} onClose={() => {}} onPriceChanged={() => {}} />
    </QueryClientProvider>
  )
  const view = render(ui(s))
  return { ...view, onPaid, reopen: (sess: PaySession) => view.rerender(ui(sess)) }
}

beforeEach(() => {
  useAuth.setState({ status: 'authenticated', token: 'mock.2.1', user: { id: 2, username: 'staff', full_name: 'Nhân viên Lan', role: 'STAFF', max_discount_pct: 5 } })
})

describe('PaymentModal — Idempotency-Key', () => {
  it('lỗi mạng → bấm Thử lại dùng LẠI cùng key; mở modal mới → key mới', async () => {
    const keys: (string | null)[] = []
    let n = 0
    server.use(
      http.post('*/v1/pos/orders', ({ request }) => {
        keys.push(request.headers.get('Idempotency-Key'))
        return ++n === 1 ? HttpResponse.error() : HttpResponse.json(order, { status: 201 })
      }),
    )
    const user = userEvent.setup()
    const { onPaid, reopen } = renderModal(session(1))
    await user.click(screen.getByRole('button', { name: /Hoàn tất/ }))
    expect(await screen.findByText(/không bị tạo trùng/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /Thử lại/ }))
    await waitFor(() => expect(onPaid).toHaveBeenCalledTimes(1))
    expect(keys).toHaveLength(2)
    expect(keys[0]).toBeTruthy()
    expect(keys[1]).toBe(keys[0])

    // mở modal mới (session id mới) → key mới
    reopen(session(2))
    await user.click(await screen.findByRole('button', { name: /Hoàn tất/ }))
    await waitFor(() => expect(keys).toHaveLength(3))
    expect(keys[2]).not.toBe(keys[0])
  }, 30_000)

  it('lỗi nghiệp vụ (đơn chắc chắn chưa tạo) → lần bấm sau dùng key mới', async () => {
    const keys: (string | null)[] = []
    server.use(
      http.post('*/v1/pos/orders', ({ request }) => {
        keys.push(request.headers.get('Idempotency-Key'))
        if (keys.length === 1)
          return HttpResponse.json(
            { type: 'x', title: 'Không đủ tồn kho', status: 409, code: 'INSUFFICIENT_STOCK', meta: { product_id: 1, requested: 1, available: 0 } },
            { status: 409, headers: { 'Content-Type': 'application/problem+json' } },
          )
        return HttpResponse.json(order, { status: 201 })
      }),
    )
    const user = userEvent.setup()
    renderModal(session(1))
    await user.click(screen.getByRole('button', { name: /Hoàn tất/ }))
    expect(await screen.findByText(/Không đủ tồn kho/)).toBeInTheDocument()
    expect(screen.getByText(/Sữa Meiji số 0 800g: cần 1, chỉ còn 0/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /Hoàn tất/ }))
    await waitFor(() => expect(keys).toHaveLength(2))
    expect(keys[1]).not.toBe(keys[0])
  })

  it('body gửi lên đúng: unit_price, payments tổng = total, cash_received', async () => {
    let body: unknown
    server.use(
      http.post('*/v1/pos/orders', async ({ request }) => {
        body = await request.json()
        return HttpResponse.json(order, { status: 201 })
      }),
    )
    const user = userEvent.setup()
    renderModal(session(1))
    await user.type(screen.getByLabelText('Tiền khách đưa'), '600000')
    await user.click(screen.getByRole('button', { name: /Hoàn tất/ }))
    await waitFor(() => expect(body).toBeTruthy())
    expect(body).toMatchObject({
      items: [{ unit_id: 101, qty: 1, unit_price: 520000, discount_amount: 0 }],
      order_discount: 0,
      payments: [{ method: 'CASH', amount: 520000, cash_received: 600000 }],
    })
  })
})

describe('PaymentModal — hóa đơn điện tử', () => {
  it('ON_REQUEST: bật xuất HĐ + nhập MST → body có einvoice; MST sai chặn nút Hoàn tất', async () => {
    server.use(
      http.get('*/v1/settings/public', () => HttpResponse.json({ einvoice_mode: 'ON_REQUEST' })),
      http.get('*/v1/orders/:id/einvoice', () => HttpResponse.json({ current: { id: 1, status: 'PENDING' } })),
    )
    let body: Record<string, unknown> | null = null
    server.use(http.post('*/v1/pos/orders', async ({ request }) => { body = (await request.json()) as Record<string, unknown>; return HttpResponse.json(order, { status: 201 }) }))
    const user = userEvent.setup()
    renderModal(session(10))
    await user.click(await screen.findByRole('checkbox', { name: /Xuất hóa đơn điện tử/ }))
    await user.type(screen.getByLabelText(/Mã số thuế/), '123')
    expect(await screen.findByText(/MST gồm 10 hoặc 13/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Hoàn tất/ })).toBeDisabled()
    await user.clear(screen.getByLabelText(/Mã số thuế/))
    await user.type(screen.getByLabelText(/Mã số thuế/), '0312345678')
    await user.type(screen.getByLabelText(/Tên đơn vị/), 'Cty An Phát')
    await user.click(screen.getByRole('button', { name: /Hoàn tất/ }))
    await waitFor(() => expect(body).not.toBeNull())
    expect(body!.einvoice).toEqual({ wanted: true, buyer_name: 'Cty An Phát', tax_code: '0312345678' })
  }, 30_000)

  it('OFF: không hiện tùy chọn và không gửi einvoice', async () => {
    server.use(http.get('*/v1/settings/public', () => HttpResponse.json({ einvoice_mode: 'OFF' })))
    let body: Record<string, unknown> | null = null
    server.use(http.post('*/v1/pos/orders', async ({ request }) => { body = (await request.json()) as Record<string, unknown>; return HttpResponse.json(order, { status: 201 }) }))
    const user = userEvent.setup()
    renderModal(session(11))
    await user.click(await screen.findByRole('button', { name: /Hoàn tất/ }))
    await waitFor(() => expect(body).not.toBeNull())
    expect(screen.queryByTestId('einvoice-box')).toBeNull()
    expect(body).not.toHaveProperty('einvoice')
  }, 30_000)
})

describe('PaymentModal — chờ chuyển khoản', () => {
  it('CK thuần: khi server báo tiền đã về thì tự hoàn tất đơn với order_ref của QR', async () => {
    let body: { order_ref?: string; payments?: { method: string; amount: number }[] } | undefined
    let polls = 0
    server.use(
      http.post('*/v1/pos/vietqr', () =>
        HttpResponse.json({ ref: 'SM2612120022', expires_at: new Date(Date.now() + 1800_000).toISOString(), payload: '000201', image_url: '', bank_bin: '970436', account_no: '0123', account_name: 'SY MAI', amount: 520000, content: 'SM2612120022' }),
      ),
      http.get('*/v1/pos/vietqr/SM2612120022/status', () => {
        polls++
        return HttpResponse.json({ ref: 'SM2612120022', amount: 520000, received: polls >= 2 ? 520000 : 0, paid: polls >= 2 })
      }),
      http.post('*/v1/pos/orders', async ({ request }) => {
        body = (await request.json()) as typeof body
        return HttpResponse.json({ ...order, payments: [{ method: 'BANK_TRANSFER', amount: 520000 }] }, { status: 201 })
      }),
    )
    const user = userEvent.setup()
    const { onPaid } = renderModal({ ...session(9), mode: 'BANK' })
    await user.click(await screen.findByRole('tab', { name: /Chuyển khoản/ }).catch(() => screen.getByRole('tab', { selected: true })))
    await waitFor(() => expect(onPaid).toHaveBeenCalledTimes(1), { timeout: 15_000 })
    expect(body?.order_ref).toBe('SM2612120022')
    expect(body?.payments?.[0]).toMatchObject({ method: 'BANK_TRANSFER', amount: 520000 })
    expect(polls).toBeGreaterThanOrEqual(2)
  }, 30_000)
})
