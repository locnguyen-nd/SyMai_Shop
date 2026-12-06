import { HttpResponse } from 'msw'
import type { components } from '../schema'
import { users } from './data'

type S = components['schemas']

/** Tiện ích dùng chung cho mọi file mock theo domain. */
export const API = '*/v1'

/** Phiên đăng nhập mock (thay cho cookie refresh httpOnly mà MSW không mô phỏng được). */
export const SESSION_KEY = 'symai.mock.session'
const memory = new Map<string, string>()
export const store = {
  get: (k: string) => (typeof localStorage !== 'undefined' ? localStorage.getItem(k) : memory.get(k) ?? null),
  set: (k: string, v: string) => (typeof localStorage !== 'undefined' ? localStorage.setItem(k, v) : memory.set(k, v)),
  del: (k: string) => (typeof localStorage !== 'undefined' ? localStorage.removeItem(k) : memory.delete(k)),
}

export function problem(status: number, code: S['Problem']['code'], title: string, extra: Partial<S['Problem']> = {}) {
  return HttpResponse.json<S['Problem']>(
    { type: `https://api.symaishop.vn/errors/${code.toLowerCase()}`, title, status, code, ...extra },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  )
}

export function tokenFor(userId: number) {
  return `mock.${userId}.${Date.now()}`
}

export function currentUser(request: Request) {
  const m = request.headers.get('Authorization')?.match(/^Bearer mock\.(\d+)\./)
  return m ? users.find((u) => u.id === Number(m[1])) : undefined
}

export function requireAuth(request: Request, roles?: string[]) {
  const u = currentUser(request)
  if (!u) return { error: problem(401, 'UNAUTHORIZED', 'Chưa đăng nhập') }
  if (roles && !roles.includes(u.role)) return { error: problem(403, 'FORBIDDEN', 'Không đủ quyền') }
  return { user: u }
}

export function hideCost<T extends { unit_cost?: number }>(rows: T[], role: string): T[] {
  return role === 'CASHIER' ? rows.map(({ unit_cost: _c, ...r }) => r as T) : rows
}

export function page<T>(items: T[], url: URL) {
  const limit = Math.min(Number(url.searchParams.get('limit') ?? 50), 200)
  const start = Number(url.searchParams.get('cursor') ?? 0)
  const slice = items.slice(start, start + limit)
  return { items: slice, next_cursor: start + limit < items.length ? String(start + limit) : null }
}

