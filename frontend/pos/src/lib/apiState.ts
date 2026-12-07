import { ApiError } from '@symai/api'

/** Backend chưa có endpoint (404/405/501) — UI hiển thị fallback thay vì báo lỗi đỏ. */
export function isMissingEndpoint(e: unknown): boolean {
  return e instanceof ApiError && (e.status === 404 || e.status === 405 || e.status === 501) && e.code !== 'FORBIDDEN'
}
