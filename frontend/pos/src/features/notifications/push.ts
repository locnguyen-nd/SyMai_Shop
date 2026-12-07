import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { urlBase64ToUint8Array } from './logic'

export type PushSupport = 'unsupported' | 'denied' | 'default' | 'granted'

export function pushSupport(): PushSupport {
  if (typeof window === 'undefined' || !('serviceWorker' in navigator) || !('PushManager' in window) || !('Notification' in window)) return 'unsupported'
  return Notification.permission
}

async function registration() {
  return navigator.serviceWorker.ready
}

export async function currentSubscription(): Promise<PushSubscription | null> {
  if (pushSupport() === 'unsupported') return null
  return (await registration()).pushManager.getSubscription()
}

/** Xin quyền thông báo, đăng ký PushManager bằng VAPID key của BE rồi lưu ở POST /push/subscriptions. */
export async function enablePush(): Promise<void> {
  if (pushSupport() === 'unsupported') throw new Error('Trình duyệt này không hỗ trợ thông báo đẩy.')
  const perm = await Notification.requestPermission()
  if (perm !== 'granted') throw new Error('Bạn chưa cho phép thông báo trong trình duyệt.')
  const { public_key } = await unwrap(api.GET('/push/vapid-key'))
  if (!public_key) throw new Error('Máy chủ chưa cấu hình khóa VAPID.')
  const reg = await registration()
  const sub = (await reg.pushManager.getSubscription()) ?? (await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: urlBase64ToUint8Array(public_key) }))
  const j = sub.toJSON()
  if (!j.endpoint || !j.keys?.p256dh || !j.keys.auth) throw new Error('Đăng ký thông báo không hợp lệ.')
  await unwrap(api.POST('/push/subscriptions', { body: { endpoint: j.endpoint, keys: { p256dh: j.keys.p256dh, auth: j.keys.auth }, user_agent: navigator.userAgent.slice(0, 200) } }))
}

export async function disablePush(): Promise<void> {
  const sub = await currentSubscription()
  if (!sub) return
  await unwrap(api.DELETE('/push/subscriptions', { params: { query: { endpoint: sub.endpoint } } }))
  await sub.unsubscribe()
}

export interface ChannelResult {
  channel?: string
  ok?: boolean
  error?: string | null
}
/** OWNER: gửi tin thử qua mọi kênh đã bật. */
export async function sendTestNotification(): Promise<ChannelResult[]> {
  return unwrap(api.POST('/notifications/test'))
}

export const CHANNEL_LABEL: Record<string, string> = { zalo_bot: 'Zalo Bot', webpush: 'Thông báo đẩy', sse: 'Chuông trong app' }
