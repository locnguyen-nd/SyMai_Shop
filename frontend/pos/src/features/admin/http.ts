import { unwrap, type paths } from '@symai/api'
import { api } from '../../lib/api'

type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
type Raw = {
  request: (method: Method, url: string, init?: { body?: unknown; headers?: Record<string, string> }) => Promise<{ data?: unknown; error?: unknown; response: Response }>
}

/**
 * Cầu nối cho các endpoint admin mà openapi chưa mô tả schema response (CRUD marketing, báo cáo...).
 * Chạy trên cùng client có kiểu `api` (Bearer + tự refresh 401 + ApiError) — không còn fetch riêng.
 * Endpoint đã có schema (settings, users, migrate, stock-value...) hãy gọi thẳng `api.GET/PATCH/...` + `unwrap`.
 */
export async function call<T = unknown>(
  method: Method,
  path: string,
  opts: { body?: unknown; idempotencyKey?: string; headers?: Record<string, string> } = {},
): Promise<T> {
  const headers = { ...opts.headers }
  if (opts.idempotencyKey) headers['Idempotency-Key'] = opts.idempotencyKey
  const data = await unwrap((api as unknown as Raw).request(method, path, { body: opts.body, headers }))
  return data as T
}

/** Khóa đường dẫn hợp lệ theo spec — dùng cho helper có kiểu. */
export type ApiPath = keyof paths

export const errMsg = (e: unknown) => (e instanceof Error ? e.message : 'Có lỗi xảy ra')
