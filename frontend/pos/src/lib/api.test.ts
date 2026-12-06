import { describe, expect, it } from 'vitest'
import { ApiError, createApiClient, unwrap } from '@symai/api'
import { useAuth } from '../auth/store'

const BASE = 'http://localhost/v1'

describe('client API + auth', () => {
  it('đăng nhập sai → ApiError 401 UNAUTHORIZED (problem+json)', async () => {
    const c = createApiClient({ baseUrl: BASE })
    const err = await unwrap(c.POST('/auth/login', { body: { username: 'owner', password: 'x' } })).catch((e) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err.status).toBe(401)
    expect(err.code).toBe('UNAUTHORIZED')
  })

  it('401 → tự refresh 1 lần rồi gửi lại request', async () => {
    // Có phiên (mock lưu theo localStorage) nhưng token hiện tại không hợp lệ.
    const c0 = createApiClient({ baseUrl: BASE })
    await unwrap(c0.POST('/auth/login', { body: { username: 'manager', password: 'demo1234' } }))
    let token: string | null = 'token-het-han'
    let refreshed = 0
    const c = createApiClient({
      baseUrl: BASE,
      auth: {
        getToken: () => token,
        refresh: async () => {
          refreshed++
          const r = await c0.POST('/auth/refresh')
          token = (r.data as unknown as { access_token: string }).access_token
          return token
        },
      },
    })
    const data = await unwrap(c.GET('/products', { params: { query: { q: 'meiji' } } }))
    expect(refreshed).toBe(1)
    expect(data.items?.length).toBeGreaterThan(0)
  })

  it('refresh thất bại → gọi onSessionExpired', async () => {
    let expired = false
    const c = createApiClient({
      baseUrl: BASE,
      auth: { getToken: () => 'x', refresh: async () => null, onSessionExpired: () => (expired = true) },
    })
    const err = await unwrap(c.GET('/products')).catch((e) => e)
    expect(err.status).toBe(401)
    expect(expired).toBe(true)
  })

  it('store: login → authenticated; bootstrap sau reload dùng refresh', async () => {
    useAuth.setState({ status: 'loading', user: null, token: null })
    await useAuth.getState().login('kho', 'demo1234')
    expect(useAuth.getState().user?.role).toBe('WAREHOUSE')
    useAuth.setState({ status: 'loading', user: null, token: null }) // giả lập F5
    await useAuth.getState().bootstrap()
    expect(useAuth.getState().status).toBe('authenticated')
    expect(useAuth.getState().user?.username).toBe('kho')
    await useAuth.getState().logout()
    await useAuth.getState().bootstrap()
    expect(useAuth.getState().status).toBe('anonymous')
  })
})
