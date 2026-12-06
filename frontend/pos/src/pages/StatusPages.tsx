import { Link } from 'react-router'
import { useAuth } from '../auth/store'
import { homePath } from '../auth/roles'
import { Card, PageHeader } from '../components/Card'

export function ForbiddenPage() {
  const user = useAuth((s) => s.user)
  return (
    <Card className="mx-auto max-w-lg text-center">
      <h1 className="m-0 text-xl font-bold">Không có quyền truy cập</h1>
      <p className="text-muted">Tài khoản của bạn không được dùng chức năng này. Liên hệ chủ shop nếu cần.</p>
      <Link to={user ? homePath(user.role) : '/'} className="font-semibold text-brand-700">Về trang chính</Link>
    </Card>
  )
}

export function NotFoundPage() {
  return (
    <Card className="mx-auto max-w-lg text-center">
      <h1 className="m-0 text-xl font-bold">Không tìm thấy trang</h1>
      <Link to="/" className="font-semibold text-brand-700">Về trang chính</Link>
    </Card>
  )
}

/** Màn hình chưa hiện thực — ghi rõ task trong plan sẽ làm. */
export function PlaceholderPage({ title, task }: { title: string; task: string }) {
  return (
    <>
      <PageHeader title={title} />
      <Card>
        <p className="m-0 text-muted">Màn hình này sẽ được hiện thực ở task {task} (docs/08-plan/plan-3-weeks.md).</p>
      </Card>
    </>
  )
}
