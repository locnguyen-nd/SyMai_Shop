import { http, HttpResponse } from 'msw'
import { API, requireAuth } from './util'

/** Mock thông báo (openapi 0.6.x): ticket SSE, Web Push, tin thử. `/events/stream` không mock (POS tắt SSE khi chạy mock). */
const subscriptions = new Map<string, { endpoint: string; user_agent?: string }>()

export const notifyHandlers = [
  http.post(`${API}/events/ticket`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    return HttpResponse.json(
      { ticket: `mock-ticket-${Date.now()}`, expires_at: new Date(Date.now() + 60_000).toISOString() },
      { status: 201 },
    )
  }),
  http.get(`${API}/push/vapid-key`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    // khóa công khai P-256 mẫu (65 byte, base64url) chỉ để mock
    return HttpResponse.json({ public_key: 'BEl62iUYgUivxIkv69yViEuiBIa-Ib9-SkvMeAtA3LFgDzkrxZJjSgSnfckjBJuBkr3qBUYIHBQFLXYp5Nksh8U' })
  }),
  http.post(`${API}/push/subscriptions`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const b = (await request.json()) as { endpoint: string; user_agent?: string }
    subscriptions.set(b.endpoint, { endpoint: b.endpoint, user_agent: b.user_agent })
    return new HttpResponse(null, { status: 201 })
  }),
  http.delete(`${API}/push/subscriptions`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    subscriptions.delete(new URL(request.url).searchParams.get('endpoint') ?? '')
    return new HttpResponse(null, { status: 204 })
  }),
  http.post(`${API}/notifications/test`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json([
      { channel: 'zalo_bot', ok: false, error: 'Chưa ghép Zalo Bot' },
      { channel: 'webpush', ok: subscriptions.size > 0, error: subscriptions.size > 0 ? null : 'Chưa có thiết bị đăng ký' },
      { channel: 'sse', ok: true, error: null },
    ])
  }),
]
