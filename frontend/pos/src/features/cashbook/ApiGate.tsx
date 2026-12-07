import type { ReactNode } from 'react'
import { Card } from '../../components/Card'
import { isMissingEndpoint } from '../../lib/apiState'

/**
 * Backend chưa có endpoint (404/405/501) → báo "chưa hỗ trợ" thay vì lỗi đỏ.
 * Sổ quỹ và Đặt hàng NCC hiện chạy trên mock (xem Code notes TASK).
 */
export function ApiGate({ error, children }: { error: unknown; children: ReactNode }) {
  if (isMissingEndpoint(error)) {
    return (
      <Card>
        <p className="m-0 text-muted" role="status">Máy chủ chưa hỗ trợ chức năng này (backend chưa có endpoint). Dữ liệu sẽ hiện khi backend sẵn sàng.</p>
      </Card>
    )
  }
  return <>{children}</>
}
