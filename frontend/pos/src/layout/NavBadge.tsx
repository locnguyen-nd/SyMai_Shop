import { useNewWebOrderCount } from '../features/orders/api'
import { useQuery } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../lib/api'
import { einvoiceKeys } from '../features/einvoice/api'
import { useUnmatched } from '../features/unmatched/api'

function Pill({ n, label }: { n: number; label: string }) {
  if (n <= 0) return null
  return (
    <span
      aria-label={`${n} ${label}`}
      data-testid="nav-badge"
      className="ml-auto inline-flex min-w-6 items-center justify-center rounded-full bg-red-700 px-1.5 text-sm font-bold text-white"
    >
      {n > 99 ? '99+' : n}
    </span>
  )
}

function OrdersBadge() {
  return <Pill n={useNewWebOrderCount().data ?? 0} label="đơn web mới" />
}
function UnmatchedBadge() {
  return <Pill n={useUnmatched().data?.length ?? 0} label="giao dịch CK chưa gán" />
}

function EinvoiceBadge() {
  const r = useQuery({ queryKey: einvoiceKeys.report, queryFn: () => unwrap(api.GET('/reports/einvoice')), refetchInterval: 60_000, retry: false })
  return <Pill n={(r.data?.by_status?.NEEDS_ACTION ?? 0) + (r.data?.by_status?.FAILED ?? 0)} label="hóa đơn cần xử lý" />
}

/** Huy hiệu số đếm trên menu (đơn web NEW poll 15s; CK chưa gán). */
export function NavBadge({ to }: { to: string }) {
  if (to === '/orders') return <OrdersBadge />
  if (to === '/unmatched-transfers') return <UnmatchedBadge />
  if (to === '/einvoices') return <EinvoiceBadge />
  return null
}
