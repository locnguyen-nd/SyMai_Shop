import { ApiError, type Problem } from '@symai/api'
import { env } from '../../lib/env'
import { useAuth } from '../../auth/store'

/**
 * Gọi các endpoint admin mà schema.d.ts (v0.5) chưa mô tả đủ (settings, users, CRUD marketing, migrate...).
 * Cùng quy ước với client chính: Bearer token, tự refresh 1 lần khi 401, lỗi chuẩn hoá thành ApiError.
 */
export async function call<T = unknown>(
  method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE',
  path: string,
  opts: { body?: unknown; idempotencyKey?: string; headers?: Record<string, string> } = {},
): Promise<T> {
  const send = async (token: string | null) => {
    const headers: Record<string, string> = { ...opts.headers }
    if (opts.body !== undefined) headers['Content-Type'] = 'application/json'
    if (token) headers.Authorization = `Bearer ${token}`
    if (opts.idempotencyKey) headers['Idempotency-Key'] = opts.idempotencyKey
    return fetch(env.apiBase + path, {
      method,
      headers,
      credentials: 'include',
      body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
    })
  }
  let res: Response
  try {
    res = await send(useAuth.getState().token)
    if (res.status === 401 && !path.startsWith('/auth/pin')) {
      const t = await useAuth.getState().refresh()
      if (t) res = await send(t)
    }
  } catch (e) {
    throw new ApiError(0, { title: 'Không kết nối được máy chủ', detail: String(e) })
  }
  if (!res.ok) {
    const p = (await res.json().catch(() => ({}))) as Partial<Problem>
    throw new ApiError(res.status, p)
  }
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

export const errMsg = (e: unknown) => (e instanceof Error ? e.message : 'Có lỗi xảy ra')
