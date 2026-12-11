import { useState, type FormEvent } from 'react'
import { Navigate, useNavigate, useSearchParams } from 'react-router'
import { ApiError } from '@symai/api'
import { useAuth } from '../auth/store'
import { homePath } from '../auth/roles'
import { Button } from '../components/Button'
import { TextField } from '../components/Field'
import { env } from '../lib/env'
import { call } from '../features/admin/http'
import { PinLogin } from '../features/pin-login/PinLogin'
import { getDeviceToken, setDeviceToken } from '../features/pin-login/device'
import { landingFor } from '../features/pin-login/prefs'

export function LoginPage() {
  const { status, user, login } = useAuth()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [deviceToken, setDevice] = useState(getDeviceToken)
  const [usePassword, setUsePassword] = useState(false)
  const [trust, setTrust] = useState(false)
  const [registering, setRegistering] = useState(false)

  const next = params.get('next')
  const safeNext = next && next.startsWith('/') && !next.startsWith('//') ? next : null

  if (status === 'authenticated' && user && !registering) return <Navigate to={safeNext ?? landingFor(user.id, homePath(user.role))} replace />

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setError(undefined)
    setBusy(true)
    try {
      if (trust) setRegistering(true) // giữ màn đăng nhập cho tới khi đăng ký thiết bị xong
      const u = await login(username.trim(), password)
      if (trust && u.role === 'OWNER') {
        // Đăng ký thiết bị tin cậy 1 lần (O-09) để nhân viên dùng PIN; lỗi ở đây không chặn đăng nhập.
        try {
          const r = await call<{ device_token: string }>('POST', '/auth/devices', { body: { name: `${navigator.platform || 'Thiết bị'} ${new Date().toLocaleDateString('vi-VN')}` } })
          setDeviceToken(r.device_token)
        } catch {
          /* bỏ qua */
        }
      }
      setRegistering(false)
      navigate(safeNext ?? landingFor(u.id, homePath(u.role)), { replace: true })
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) setError('Sai tên đăng nhập hoặc mật khẩu')
      else if (err instanceof ApiError && err.status === 429) setError('Thử sai quá nhiều lần, vui lòng đợi ít phút')
      else setError(err instanceof Error ? err.message : 'Không đăng nhập được')
    } finally {
      setRegistering(false)
      setBusy(false)
    }
  }

  if (deviceToken && !usePassword)
    return (
      <main className="flex min-h-dvh items-center justify-center bg-surface p-4">
        <PinLogin deviceToken={deviceToken} safeNext={safeNext} onUsePassword={() => setUsePassword(true)} onDeviceLost={() => setDevice(null)} />
      </main>
    )

  return (
    <main className="flex min-h-dvh items-center justify-center bg-surface p-4">
      <form onSubmit={onSubmit} className="flex w-full max-w-sm flex-col gap-4 rounded-card border border-line bg-white p-6 shadow-sm" noValidate>
        <div className="text-center">
          <img src="/logo-160.webp" width={96} height={96} alt="Sỹ Mai Shop" className="mx-auto mb-1 size-24" />
          <div className="text-2xl font-bold text-brand-700">Sỹ Mai Shop</div>
          <p className="m-0 mt-1 text-muted">Đăng nhập bán hàng & quản lý</p>
        </div>
        <TextField
          label="Tên đăng nhập"
          name="username"
          autoComplete="username"
          autoCapitalize="none"
          autoFocus
          required
          value={username}
          onChange={(e) => setUsername(e.target.value)}
        />
        <TextField
          label="Mật khẩu"
          name="password"
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {!deviceToken && (
          <label className="flex min-h-11 cursor-pointer items-start gap-3 text-[15px]">
            <input type="checkbox" className="mt-1 size-5" checked={trust} onChange={(e) => setTrust(e.target.checked)} />
            <span>Tin cậy thiết bị này để nhân viên đăng nhập bằng PIN <span className="block text-sm text-muted">Chỉ chủ shop đăng ký được</span></span>
          </label>
        )}
        {error && (
          <p role="alert" className="m-0 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800">
            {error}
          </p>
        )}
        <Button type="submit" size="lg" block loading={busy} disabled={!username || !password}>
          Đăng nhập
        </Button>
        {deviceToken && (
          <Button variant="ghost" onClick={() => setUsePassword(false)}>Dùng PIN thay mật khẩu</Button>
        )}
        {env.mock && (
          <p className="m-0 text-center text-sm text-muted">
            Chế độ mock: owner / staff — mật khẩu <code>demo1234</code>
          </p>
        )}
      </form>
    </main>
  )
}
