import { create } from 'zustand'
import { ApiError, createApiClient, unwrap } from '@symai/api'
import { env } from '../lib/env'
import type { User } from './roles'

type Status = 'loading' | 'authenticated' | 'anonymous'

interface AuthState {
  status: Status
  user: User | null
  /** Access token 15 phút — chỉ giữ trong bộ nhớ; refresh token nằm ở cookie httpOnly. */
  token: string | null
  bootstrap(): Promise<void>
  login(username: string, password: string): Promise<User>
  logout(): Promise<void>
  refresh(): Promise<string | null>
  clear(): void
}

// Client riêng cho /auth (không gắn middleware refresh để tránh vòng lặp).
const authApi = createApiClient({ baseUrl: env.apiBase })

let inflight: Promise<string | null> | null = null

export const useAuth = create<AuthState>((set, get) => ({
  status: 'loading',
  user: null,
  token: null,

  async bootstrap() {
    const token = await get().refresh()
    if (!token) set({ status: 'anonymous', user: null, token: null })
  },

  async login(username, password) {
    const res = await unwrap(authApi.POST('/auth/login', { body: { username, password } }))
    const user = res.user as User
    set({ status: 'authenticated', user, token: res.access_token ?? null })
    return user
  },

  async logout() {
    const token = get().token
    try {
      await authApi.POST('/auth/logout', { headers: token ? { Authorization: `Bearer ${token}` } : {} })
    } finally {
      get().clear()
    }
  },

  refresh() {
    // Gộp các lần refresh đồng thời (nhiều request cùng nhận 401) thành 1 lời gọi.
    inflight ??= (async () => {
      try {
        const res = await authApi.POST('/auth/refresh')
        if (!res.response.ok) return null
        const data = res.data as { access_token?: string; user?: User } | undefined
        if (!data?.access_token) return null
        set({ status: 'authenticated', token: data.access_token, user: data.user ?? get().user })
        return data.access_token
      } catch {
        return null
      } finally {
        inflight = null
      }
    })()
    return inflight
  },

  clear() {
    set({ status: 'anonymous', user: null, token: null })
  },
}))

export { ApiError }
