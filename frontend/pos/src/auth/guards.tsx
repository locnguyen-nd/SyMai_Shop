import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router'
import { Spinner } from '../components/Card'
import { can, type Permission } from './roles'
import { useAuth } from './store'

/** Chặn route khi chưa đăng nhập → /login?next=… */
export function RequireAuth({ children }: { children: ReactNode }) {
  const status = useAuth((s) => s.status)
  const location = useLocation()
  if (status === 'loading') return <Spinner label="Đang kiểm tra đăng nhập…" />
  if (status === 'anonymous') {
    const next = location.pathname + location.search
    return <Navigate to={`/login${next !== '/' ? `?next=${encodeURIComponent(next)}` : ''}`} replace />
  }
  return <>{children}</>
}

/** Chặn route theo quyền (chỉ là lớp UI; server vẫn trả 403). */
export function RequirePerm({ perm, children }: { perm: Permission; children: ReactNode }) {
  const user = useAuth((s) => s.user)
  if (!can(user, perm)) return <Navigate to="/403" replace />
  return <>{children}</>
}
