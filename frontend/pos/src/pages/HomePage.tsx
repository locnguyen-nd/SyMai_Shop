import { Navigate } from 'react-router'
import { RequirePerm } from '../auth/guards'
import { can, homePath } from '../auth/roles'
import { useAuth } from '../auth/store'
import { DashboardPage } from './DashboardPage'

/** "/" — Tổng quan nếu có quyền, ngược lại chuyển về trang chính của role (vd. thu ngân → POS). */
export function HomePage() {
  const user = useAuth((s) => s.user)
  if (user && !can(user, 'dashboard')) return <Navigate to={homePath(user.role)} replace />
  return (
    <RequirePerm perm="dashboard">
      <DashboardPage />
    </RequirePerm>
  )
}
