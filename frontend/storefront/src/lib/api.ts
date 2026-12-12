import { createApiClient, createCampaignApi, createGiftApi, newIdempotencyKey, unwrap, ApiError, type CartQuote } from '@symai/api'
import type { CheckResult, MyNumberPrize, MyWheelPrizes, PublicCampaign, SpinResult, TakeNumberInput, TakeNumberResult, WinnersResult } from '@symai/api'
import { API_URL } from './config'
import type { StoreOrderResult } from './types'
import { normalizeLookup, shortagesOf, type LookupResult } from './problem'

const client = createApiClient({ baseUrl: API_URL, credentials: 'omit' })
const giftApi = createGiftApi(client)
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
  einvoice?: { wanted: boolean; buyer_name?: string; tax_code?: string; address?: string; email?: string }
}

export async function createOrder(body: OrderPayload, idempotencyKey: string): Promise<StoreOrderResult> {
  await ensureMock()
  return (await unwrap(
    client.POST('/store/orders', { body, params: { header: { 'Idempotency-Key': idempotencyKey } } }),
  )) as StoreOrderResult
}

/** POST /store/cart/quote: quà, gợi ý, cảnh báo cho giỏ hiện tại (không cần đăng nhập). */
export async function quoteCart(items: { unit_id: number; qty: number }[], signal?: AbortSignal): Promise<CartQuote> {
  await ensureMock()
  return giftApi.storeQuote(items, signal)
}

export async function lookupOrder(code: string, phoneLast4: string): Promise<LookupResult> {
  await ensureMock()
  const raw = await unwrap(client.GET('/store/orders/lookup', { params: { query: { code, phone_last4: phoneLast4 } } }))
  return normalizeLookup(raw)
}

/** Chế độ xuất hóa đơn hiệu lực (OFF | ON_REQUEST | ALL) từ /settings/public. Lỗi mạng = OFF (ẩn form). */
export async function getEinvoiceMode(): Promise<'OFF' | 'ON_REQUEST' | 'ALL'> {
  try {
    await ensureMock()
    const r = await fetch(`${API_URL}/settings/public`, { credentials: 'omit' })
    if (!r.ok) return 'OFF'
    const m = ((await r.json()) as { einvoice_mode?: string }).einvoice_mode
    return m === 'ON_REQUEST' || m === 'ALL' ? m : 'OFF'
  } catch {
    return 'OFF'
  }
}

export { shortagesOf }

export { newIdempotencyKey, ApiError }

/** Cloudflare Turnstile (C-07): widget ẩn, chỉ hiện khi Cloudflare cần khách tương tác. Mock/không có sitekey → token giả. */
interface TurnstileApi {
  render: (el: HTMLElement, opts: Record<string, unknown>) => string
  remove: (id: string) => void
}
declare global {
  interface Window {
    turnstile?: TurnstileApi
  }
}
let tsScript: Promise<void> | null = null
const turnstileEnabled = () => import.meta.env.MODE !== 'mock' && !!import.meta.env.PUBLIC_TURNSTILE_SITEKEY

function loadTurnstile(): Promise<void> {
  tsScript ??= new Promise<void>((resolve, reject) => {
    if (window.turnstile) return resolve()
    const s = document.createElement('script')
    s.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
    s.async = true
    s.onload = () => resolve()
    s.onerror = () => {
      tsScript = null
      reject(new Error('TURNSTILE_LOAD'))
    }
    document.head.append(s)
  })
  return tsScript
}
/** Tải sẵn script khi khách vào trang đặt hàng để bấm "Đặt hàng" không phải chờ. */
export function preloadTurnstile() {
  if (turnstileEnabled()) void loadTurnstile().catch(() => {})
}

async function requestTurnstileToken(): Promise<string> {
  await loadTurnstile()
  return new Promise<string>((resolve, reject) => {
    const box = document.createElement('div')
    box.setAttribute('data-testid', 'turnstile-box')
    box.style.cssText = 'position:fixed;inset:auto 0 5rem 0;z-index:60;display:none;justify-content:center'
    document.body.append(box)
    let id = ''
    const done = (fn: () => void) => {
      clearTimeout(timer)
      if (id) window.turnstile?.remove(id)
      box.remove()
      fn()
    }
    const timer = setTimeout(() => done(() => reject(new Error('TURNSTILE_TIMEOUT'))), 30_000)
    id = window.turnstile!.render(box, {
      sitekey: import.meta.env.PUBLIC_TURNSTILE_SITEKEY,
      appearance: 'interaction-only',
      language: 'vi',
      callback: (t: string) => done(() => resolve(t)),
      'error-callback': (code?: string) => {
        console.warn('Turnstile error', code)
        done(() => reject(new Error(`TURNSTILE_ERROR:${code ?? ''}`)))
        return true
      },
      'expired-callback': () => done(() => reject(new Error('TURNSTILE_EXPIRED'))),
      'before-interactive-callback': () => (box.style.display = 'flex'),
      'after-interactive-callback': () => (box.style.display = 'none'),
    })
  })
}

/**
 * Token Turnstile dùng 1 lần, sống 300s. Lấy trước khi khách bấm "Đặt hàng" (lúc vào trang đặt hàng)
 * để bấm là gửi đơn ngay, không phải chờ Cloudflare chấm điểm ở thời điểm bấm.
 */
const TOKEN_TTL_MS = 240_000
let cachedToken: { p: Promise<string>; at: number } | null = null

/** Bắt đầu lấy sẵn token (bỏ qua nếu đã có token còn hạn). Gọi lại sau khi token đã bị dùng. */
export function prefetchTurnstileToken() {
  if (!turnstileEnabled()) return
  if (cachedToken && Date.now() - cachedToken.at < TOKEN_TTL_MS) return
  const entry = { p: requestTurnstileToken(), at: Date.now() }
  cachedToken = entry
  entry.p.catch(() => {
    if (cachedToken === entry) cachedToken = null
  })
}

export async function getTurnstileToken(): Promise<string> {
  if (!turnstileEnabled()) return 'mock-turnstile-token'
  const c = cachedToken
  cachedToken = null // dùng 1 lần
  if (c && Date.now() - c.at < TOKEN_TTL_MS) {
    try {
      return await c.p
    } catch {
      /* lấy sẵn thất bại: xin token mới bên dưới */
    }
  }
  return requestTurnstileToken()
}

export async function validateVoucher(code: string, phone: string | undefined, items: { unit_id: number; qty: number }[]) {
  await ensureMock()
  return unwrap(client.POST('/store/vouchers/validate', { body: { code, phone, items } }))
}

export async function loyaltyLookup(phone: string, orderCode: string) {
  await ensureMock()
  return unwrap(
    client.POST('/store/loyalty/lookup', { body: { phone, order_code: orderCode, turnstile_token: await getTurnstileToken() } }),
  )
}

// ---------------------------------------------------------------- Chương trình A/B (vòng quay, quay lấy số)
const campaigns = createCampaignApi(client)

/** Chương trình đang chạy (WHEEL, NUMBER) và NUMBER đã công bố gần đây. */
export async function fetchActiveCampaigns(): Promise<PublicCampaign[]> {
  await ensureMock()
  return (await campaigns.active()).items ?? []
}
export async function takeNumber(id: number, body: Omit<TakeNumberInput, 'turnstile_token'>): Promise<TakeNumberResult> {
  await ensureMock()
  return campaigns.takeNumber(id, { ...body, turnstile_token: await getTurnstileToken() })
}
export async function fetchWinners(id: number): Promise<WinnersResult> {
  await ensureMock()
  return campaigns.winners(id)
}
export async function myNumber(id: number, phone: string): Promise<MyNumberPrize> {
  await ensureMock()
  return campaigns.myNumber(id, phone)
}
export async function myWheelPrizes(id: number, phone: string): Promise<MyWheelPrizes> {
  await ensureMock()
  return campaigns.myWheel(id, phone)
}
export async function checkSpins(id: number, phone: string): Promise<CheckResult> {
  await ensureMock()
  return campaigns.check(id, { phone, turnstile_token: await getTurnstileToken() })
}
export async function spinWheel(id: number, phone: string, idempotencyKey: string): Promise<SpinResult> {
  await ensureMock()
  return campaigns.spin(id, { phone, turnstile_token: await getTurnstileToken() }, idempotencyKey)
}
