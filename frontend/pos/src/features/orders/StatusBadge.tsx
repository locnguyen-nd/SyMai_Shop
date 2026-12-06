import { Badge } from '../../components/Card'
import { STATUS_LABEL, STATUS_TONE, type OrderStatus } from './logic'

export function StatusBadge({ status }: { status?: OrderStatus }) {
  if (!status) return null
  return <Badge tone={STATUS_TONE[status]}>{STATUS_LABEL[status]}</Badge>
}
