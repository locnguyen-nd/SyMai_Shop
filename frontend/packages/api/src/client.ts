import createClient, { type Middleware } from 'openapi-fetch'
import type { components, paths } from './schema'

export type Schemas = components['schemas']
export type Problem = Schemas['Problem']
export type ProblemCode = Problem['code']

/** Lỗi API chuẩn hoá từ application/problem+json (RFC 9457). */
export class ApiError extends Error {
  readonly status: number
  readonly code: ProblemCode | 'NETWORK_ERROR' | 'UNKNOWN'
  readonly problem?: Problem

  constructor(status: number, problem?: Partial<Problem>) {
    super(problem?.detail || problem?.title || `HTTP ${status}`)
    this.name = 'ApiError'
    this.status = status
    this.code = (problem?.code as ProblemCode) ?? (status === 0 ? 'NETWORK_ERROR' : 'UNKNOWN')
    this.problem = problem as Problem | undefined
  }

  /** Lỗi theo field (VALIDATION_ERROR) → map field → message. */
  get fieldErrors(): Record<string, string> {
    const out: Record<string, string> = {}
    for (const e of this.problem?.errors ?? []) if (e.field) out[e.field] = e.message ?? ''
    return out
  }
}

export interface AuthHooks {
  /** Access token hiện tại (giữ trong bộ nhớ, không lưu localStorage). */
  getToken(): string | null
  /** Gọi /auth/refresh; trả token mới hoặc null nếu session hết hạn. */
  refresh(): Promise<string | null>
  /** Gọi khi refresh thất bại → app chuyển về màn đăng nhập. */
  onSessionExpired?(): void
}

export interface ApiClientOptions {
  baseUrl: string
  auth?: AuthHooks
  fetch?: typeof fetch
  /** Mặc định 'include' (cookie refresh_token của admin/POS). Storefront gọi API khác origin không dùng cookie → 'omit'. */
  credentials?: RequestCredentials
}

const NO_AUTH_RETRY = ['/auth/login', '/auth/refresh', '/auth/logout']

export function createApiClient(opts: ApiClientOptions) {
  const client = createClient<paths>({
    baseUrl: opts.baseUrl,
    credentials: opts.credentials ?? 'include', // cookie refresh_token httpOnly
    fetch: opts.fetch,
  })
  const pending = new Map<string, Request>()

  const auth: Middleware = {
    onRequest({ request, id }) {
      const token = opts.auth?.getToken()
      if (token) request.headers.set('Authorization', `Bearer ${token}`)
      if (opts.auth) pending.set(id, request.clone())
      return request
    },
    async onResponse({ response, id, request }) {
      const original = pending.get(id)
      pending.delete(id)
      if (response.status !== 401 || !opts.auth || !original) return response
      if (NO_AUTH_RETRY.some((p) => new URL(request.url).pathname.endsWith(p))) return response
      const token = await opts.auth.refresh()
      if (!token) {
        opts.auth.onSessionExpired?.()
        return response
      }
      original.headers.set('Authorization', `Bearer ${token}`)
      return (opts.fetch ?? fetch)(original)
    },
    onError({ id }) {
      pending.delete(id)
    },
  }
  client.use(auth)
  return client
}

export type ApiClient = ReturnType<typeof createApiClient>

/**
 * Bóc kết quả openapi-fetch: trả data hoặc ném ApiError.
 * Dùng: `const p = await unwrap(api.GET('/products/{id}', { params: { path: { id } } }))`
 */
export async function unwrap<T>(
  call: Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<T> {
  let res
  try {
    res = await call
  } catch (e) {
    throw new ApiError(0, { title: 'Không kết nối được máy chủ', detail: String(e) })
  }
  if (res.error !== undefined || !res.response.ok) {
    const p = (typeof res.error === 'object' && res.error) || {}
    throw new ApiError(res.response.status, p as Partial<Problem>)
  }
  return res.data as T
}

/** UUID v4 cho header Idempotency-Key. */
export function newIdempotencyKey(): string {
  return crypto.randomUUID()
}
