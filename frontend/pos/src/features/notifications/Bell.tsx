import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { ApiError } from '@symai/api'
import { Icon } from '../../components/Icon'
import { Button } from '../../components/Button'
import { cx } from '../../components/cx'
import { useAuth } from '../../auth/store'
import { CHANNEL_LABEL, currentSubscription, disablePush, enablePush, pushSupport, sendTestNotification, type PushSupport } from './push'
import { useBell } from './store'

/** Chuông thông báo: đơn web mới / CK / cảnh báo từ SSE, bật tắt thông báo đẩy của thiết bị, OWNER gửi tin thử. */
export function Bell({ className }: { className?: string }) {
  const { items, unread, connected, markRead } = useBell()
  const isOwner = useAuth((s) => s.user?.role === 'OWNER')
  const [open, setOpen] = useState(false)
  const support: PushSupport = pushSupport()
  const [subscribed, setSubscribed] = useState(false)
  const [msg, setMsg] = useState('')
  const [busy, setBusy] = useState(false)
  const nav = useNavigate()
  const box = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    markRead()
    void currentSubscription().then((s) => setSubscribed(!!s)).catch(() => setSubscribed(false))
    const away = (e: MouseEvent) => !box.current?.contains(e.target as Node) && setOpen(false)
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    document.addEventListener('mousedown', away)
    document.addEventListener('keydown', esc)
    return () => {
      document.removeEventListener('mousedown', away)
      document.removeEventListener('keydown', esc)
    }
  }, [open, markRead])

  async function run(fn: () => Promise<void>) {
    setBusy(true)
    setMsg('')
    try {
      await fn()
    } catch (e) {
      setMsg(e instanceof ApiError || e instanceof Error ? e.message : 'Có lỗi xảy ra')
    } finally {
      setBusy(false)
    }
  }
  const togglePush = () =>
    run(async () => {
      if (subscribed) await disablePush()
      else await enablePush()
      setSubscribed(!subscribed)
      setMsg(subscribed ? 'Đã tắt thông báo đẩy trên thiết bị này.' : 'Đã bật thông báo đẩy trên thiết bị này.')
    })
  const test = () =>
    run(async () => {
      const r = await sendTestNotification()
      setMsg(r.map((c) => `${CHANNEL_LABEL[c.channel ?? ''] ?? c.channel}: ${c.ok ? 'OK' : (c.error ?? 'lỗi')}`).join(' · ') || 'Chưa có kênh nào bật.')
    })

  return (
    <div ref={box} className={cx('relative', className)}>
      <button
        type="button"
        aria-label={unread ? `Thông báo, ${unread} chưa xem` : 'Thông báo'}
        aria-expanded={open}
        data-testid="bell"
        onClick={() => setOpen((o) => !o)}
        className="relative inline-flex size-11 items-center justify-center rounded-lg text-ink-2 hover:bg-brand-50"
      >
        <Icon name="bell" size={22} />
        {unread > 0 && (
          <span data-testid="bell-unread" className="absolute right-1 top-1 inline-flex min-w-5 items-center justify-center rounded-full bg-red-700 px-1 text-xs font-bold text-white">
            {unread > 9 ? '9+' : unread}
          </span>
        )}
        <span aria-hidden className={cx('absolute bottom-2 right-2 size-2 rounded-full', connected ? 'bg-emerald-500' : 'bg-line')} />
      </button>
      {open && (
        <div role="dialog" aria-label="Thông báo" className="absolute right-0 z-40 mt-1 w-80 max-w-[calc(100vw-1rem)] rounded-card border border-line bg-white p-3 shadow-lg">
          <b>Thông báo</b>
          <ul className="m-0 mt-2 max-h-72 list-none overflow-y-auto p-0">
            {items.length === 0 && <li className="py-3 text-muted">Chưa có thông báo mới.</li>}
            {items.map((i) => (
              <li key={i.id}>
                <button
                  type="button"
                  disabled={!i.to}
                  onClick={() => { setOpen(false); if (i.to) void nav(i.to) }}
                  className="flex min-h-11 w-full flex-col items-start rounded-lg px-2 py-1 text-left hover:bg-brand-50 disabled:hover:bg-transparent"
                >
                  <span>{i.title}</span>
                  <span className="text-sm text-muted">{new Date(i.at).toLocaleTimeString('vi-VN', { hour: '2-digit', minute: '2-digit' })}</span>
                </button>
              </li>
            ))}
          </ul>
          <div className="mt-2 flex flex-col gap-2 border-t border-line pt-2">
            {support === 'unsupported' ? (
              <p className="m-0 text-sm text-muted">Trình duyệt này không hỗ trợ thông báo đẩy (iPhone: thêm app vào Màn hình chính trước).</p>
            ) : support === 'denied' ? (
              <p className="m-0 text-sm text-muted">Thông báo đang bị chặn. Mở cài đặt trình duyệt để cho phép.</p>
            ) : (
              <Button variant="secondary" loading={busy} onClick={() => void togglePush()}>
                {subscribed ? 'Tắt thông báo đẩy' : 'Bật thông báo đẩy'}
              </Button>
            )}
            {isOwner && <Button variant="ghost" loading={busy} onClick={() => void test()}>Gửi tin thử</Button>}
            {msg && <p role="status" className="m-0 text-sm text-ink-2">{msg}</p>}
          </div>
        </div>
      )}
    </div>
  )
}
