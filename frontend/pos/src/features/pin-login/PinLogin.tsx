import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { ApiError } from '@symai/api'
import { useAuth } from '../../auth/store'
import { homePath, ROLE_LABEL, type Role } from '../../auth/roles'
import { Button } from '../../components/Button'
import { cx } from '../../components/cx'
import { clearDeviceToken } from './device'
import { appendPin, fetchStaffList, isLocked, pinLogin, pinReady, PIN_MAX, type StaffEntry } from './pin'
import { landingFor } from './prefs'

const KEYS = ['1', '2', '3', '4', '5', '6', '7', '8', '9']
const keyCls = 'min-h-16 rounded-2xl border border-line bg-white text-2xl font-bold text-ink active:bg-brand-50 disabled:opacity-40'

/** Đăng nhập nhanh bằng PIN (O-09, F-15): chọn tên → bàn phím số lớn. */
export function PinLogin({ deviceToken, safeNext, onUsePassword, onDeviceLost }: { deviceToken: string; safeNext: string | null; onUsePassword: () => void; onDeviceLost: () => void }) {
  const navigate = useNavigate()
  const [who, setWho] = useState<StaffEntry | null>(null)
  const [pin, setPin] = useState('')
  const [error, setError] = useState<string>()
  const [locked, setLocked] = useState(false)
  const [busy, setBusy] = useState(false)
  const list = useQuery({ queryKey: ['pin-staff', deviceToken], queryFn: () => fetchStaffList(deviceToken), retry: false })

  useEffect(() => {
    if (list.error instanceof ApiError && list.error.status === 401) {
      clearDeviceToken() // thiết bị đã bị thu hồi
      onDeviceLost()
    }
  }, [list.error, onDeviceLost])

  async function submit(p = pin) {
    if (!who || !pinReady(p) || busy || locked) return
    setBusy(true)
    setError(undefined)
    try {
      const res = await pinLogin(who.id, p, deviceToken)
      useAuth.setState({ status: 'authenticated', user: res.user, token: res.access_token })
      navigate(safeNext ?? landingFor(res.user.id, homePath(res.user.role as Role)), { replace: true })
    } catch (e) {
      setPin('')
      if (isLocked(e)) {
        setLocked(true)
        setError((e as Error).message || 'Tài khoản đang bị khóa')
      } else setError(e instanceof Error ? e.message : 'Không đăng nhập được')
    } finally {
      setBusy(false)
    }
  }
  const press = (k: string) => {
    setError(undefined)
    setPin((c) => appendPin(c, k))
  }

  return (
    <div className="flex w-full max-w-sm flex-col gap-4 rounded-card border border-line bg-white p-5 shadow-sm" data-testid="pin-login">
      <div className="text-center">
        <div className="text-2xl font-bold text-brand-700">Sỹ Mai Shop</div>
        <p className="m-0 mt-1 text-muted">{who ? `Xin chào ${who.full_name}, nhập PIN` : 'Chọn tên của bạn'}</p>
      </div>
      {!who ? (
        <ul className="m-0 grid list-none grid-cols-2 gap-3 p-0" aria-label="Chọn người dùng">
          {(list.data ?? []).map((u) => (
            <li key={u.id}>
              <button type="button" onClick={() => { setWho(u); setPin(''); setError(undefined); setLocked(false) }} className="flex min-h-24 w-full flex-col items-center justify-center gap-1 rounded-2xl border border-line bg-white p-3 hover:bg-brand-50">
                <span className="flex size-12 items-center justify-center rounded-full bg-brand-100 text-xl font-bold text-brand-800" aria-hidden>{u.full_name.trim().split(/\s+/).pop()?.[0]}</span>
                <span className="text-center text-[15px] font-semibold">{u.full_name}</span>
                <span className="text-sm text-muted">{ROLE_LABEL[(u.role as Role) ?? 'STAFF']}</span>
              </button>
            </li>
          ))}
          {list.isLoading && <li className="col-span-2 text-center text-muted">Đang tải…</li>}
        </ul>
      ) : (
        <div onKeyDown={(e) => { if (/^\d$/.test(e.key)) press(e.key); else if (e.key === 'Backspace') setPin((c) => c.slice(0, -1)); else if (e.key === 'Enter') void submit() }} tabIndex={0} className="flex flex-col gap-3 outline-none">
          <div className="flex justify-center gap-3 py-2" role="img" aria-label={`Đã nhập ${pin.length} chữ số`}>
            {Array.from({ length: PIN_MAX }, (_, i) => <span key={i} className={cx('size-4 rounded-full border-2 border-brand-700', i < pin.length && 'bg-brand-700')} />)}
          </div>
          {error && <p role="alert" className="m-0 rounded-lg bg-red-50 px-3 py-2 text-center text-sm text-red-800">{error}</p>}
          <div className="grid grid-cols-3 gap-2" role="group" aria-label="Bàn phím PIN">
            {KEYS.map((k) => <button key={k} type="button" aria-label={k} disabled={locked || busy} onClick={() => press(k)} className={keyCls}>{k}</button>)}
            <button type="button" aria-label="Xóa" disabled={locked || busy} onClick={() => setPin((c) => c.slice(0, -1))} className={cx(keyCls, 'text-base')}>Xóa</button>
            <button type="button" aria-label="0" disabled={locked || busy} onClick={() => press('0')} className={keyCls}>0</button>
            <button type="button" aria-label="Vào" disabled={!pinReady(pin) || locked || busy} onClick={() => void submit()} className={cx(keyCls, 'bg-brand-700 text-base text-white active:bg-brand-800')}>Vào</button>
          </div>
          <Button variant="ghost" onClick={() => { setWho(null); setPin(''); setError(undefined) }}>Đổi người dùng</Button>
        </div>
      )}
      <Button variant="secondary" onClick={onUsePassword}>Dùng mật khẩu</Button>
    </div>
  )
}
