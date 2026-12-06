import { useEffect } from 'react'
import { Navigate } from 'react-router'
import { RequirePerm } from '../auth/guards'
import { can, homePath } from '../auth/roles'
import { useAuth } from '../auth/store'
import { StaffHome } from '../features/pin-login/StaffHome'
import { getDefaultScreen, SCREEN_PATH } from '../features/pin-login/prefs'
import { DashboardPage } from './DashboardPage'

/**
 * "/" — OWNER: Tổng quan; STAFF: màn chính 4 nút lớn (F-15).
 * Lần đầu mở "/" trong phiên, nếu người dùng đã chọn màn hình mặc định khác thì chuyển tới đó (O-05).
 */
export function HomePage() {
  const user = useAuth((s) => s.user)
  const flag = user?.id != null ? `symai.home_redirected.${user.id}` : null
  const pref = user?.id != null ? getDefaultScreen(user.id) : null
  const redirect = !!flag && !!pref && SCREEN_PATH[pref] !== '/' && sessionStorage.getItem(flag) !== '1'
  useEffect(() => {
    if (flag) sessionStorage.setItem(flag, '1')
  }, [flag])
  if (user && !can(user, 'dashboard')) return <Navigate to={homePath(user.role)} replace />
  if (redirect && pref) return <Navigate to={SCREEN_PATH[pref]} replace />
  return (
    <RequirePerm perm="dashboard">{user?.role === 'STAFF' ? <StaffHome /> : <DashboardPage />}</RequirePerm>
  )
}
