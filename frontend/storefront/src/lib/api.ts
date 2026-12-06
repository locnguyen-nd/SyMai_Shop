import { createApiClient, newIdempotencyKey, unwrap, ApiError } from '@symai/api'
import { API_URL } from './config'
import type { StoreOrderResult } from './types'

const client = createApiClient({ baseUrl: API_URL })
let mockReady: Promise<void> | null = null

/** Trình duyệt + MODE=mock: bật MSW service worker (Vite loại bỏ khối này khỏi bản build thật). */
async function ensureMock() {
  if (import.meta.env.MODE !== 'mock') return
  mockReady ??= (async () => {
    const { worker } = await import('@symai/api/mock/browser')
    await worker.start({ onUnhandledFrame: 'bypass', quiet: true })
  })()
  await mockReady
}

export interface OrderPayload {
  turnstile_token: string
  name: string
  phone: string
  fulfillment: 'DELIVERY' | 'PICKUP'
  address?: string
  payment_method: 'COD' | 'BANK_TRANSFER'
  items: { unit_id: number; qty: number }[]
  note?: string
  voucher_code?: string
  points_redeem?: number
  redeem_token?: string
}

export async function createOrder(body: OrderPayload, idempotencyKey: string): Promise<StoreOrderResult> {
  await ensureMock()
  return (await unwrap(
    client.POST('/store/orders', { body, params: { header: { 'Idempotency-Key': idempotencyKey } } }),
  )) as StoreOrderResult
}

export async function lookupOrder(code: string, phoneLast4: string) {
  await ensureMock()
  return (await unwrap(
    client.GET('/store/orders/lookup', { params: { query: { code, phone_last4: phoneLast4 } } }),
  )) as unknown as {
    code: string
    status: string
    total?: number
    items?: { unit_id: number; name?: string; qty: number; price?: number }[]
  }
}

/** unit_id thiếu hàng từ 409 OUT_OF_STOCK (meta.shortages). */
export function shortagesOf(e: unknown): { unit_id: number; available: number }[] {
  if (!(e instanceof ApiError) || e.code !== 'OUT_OF_STOCK') return []
  const s = (e.problem?.meta as { shortages?: { unit_id: number; available?: number }[] } | undefined)?.shortages
  return (s ?? []).map((x) => ({ unit_id: x.unit_id, available: x.available ?? 0 }))
}

export { newIdempotencyKey, ApiError }

/** TODO(F-04): gắn widget Cloudflare Turnstile thật với PUBLIC_TURNSTILE_SITEKEY. Mock dùng token giả. */
export async function getTurnstileToken(): Promise<string> {
  if (import.meta.env.MODE === 'mock' || !import.meta.env.PUBLIC_TURNSTILE_SITEKEY) return 'mock-turnstile-token'
  return 'TODO_TURNSTILE_TOKEN'
}

export async function validateVoucher(code: string, phone: string, items: { unit_id: number; qty: number }[]) {
  await ensureMock()
  return unwrap(client.POST('/store/vouchers/validate', { body: { code, phone, items } }))
}

export async function loyaltyLookup(phone: string, orderCode: string) {
  await ensureMock()
  return unwrap(
    client.POST('/store/loyalty/lookup', { body: { phone, order_code: orderCode, turnstile_token: await getTurnstileToken() } }),
  )
}
