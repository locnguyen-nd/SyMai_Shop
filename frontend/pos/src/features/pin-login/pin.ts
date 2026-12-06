import { ApiError, type Problem } from '@symai/api'
import { env } from '../../lib/env'
import type { User } from '../../auth/roles'

export const PIN_MIN = 4
export const PIN_MAX = 6

/** Thêm 1 chữ số vào PIN đang nhập (tối đa 6, bỏ ký tự không phải số). */
export function appendPin(cur: string, key: string): string {
  return /^\d$/.test(key) && cur.length < PIN_MAX ? cur + key : cur
}
export const pinReady = (pin: string) => pin.length >= PIN_MIN && pin.length <= PIN_MAX

export interface StaffEntry { id: number; full_name: string; role?: string }

async function parse<T>(res: Response): Promise<T> {
  if (!res.ok) throw new ApiError(res.status, (await res.json().catch(() => ({}))) as Partial<Problem>)
  return (await res.json()) as T
}

export async function fetchStaffList(deviceToken: string): Promise<StaffEntry[]> {
  return parse(await fetch(`${env.apiBase}/auth/pin/staff-list`, { headers: { 'X-Device-Token': deviceToken } }))
}

export async function pinLogin(userId: number, pin: string, deviceToken: string) {
  return parse<{ access_token: string; user: User }>(
    await fetch(`${env.apiBase}/auth/pin`, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ user_id: userId, pin, device_token: deviceToken }),
    }),
  )
}

/** 423 LOCKED: sai quá số lần → khóa; UI phải vô hiệu bàn phím. */
export const isLocked = (e: unknown) => e instanceof ApiError && e.status === 423
