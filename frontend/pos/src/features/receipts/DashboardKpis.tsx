import { useQuery } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatVND } from '../../lib/format'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { ErrorState } from '../../components/Card'
import { isMissingEndpoint } from '../../lib/apiState'

const vnDate = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' })

function Kpi({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="min-w-0 rounded-card border border-line bg-white p-3 md:p-4" data-testid="kpi">
      <p className="m-0 text-sm text-muted">{label}</p>
      <p className="m-0 mt-1 text-xl font-bold break-words md:text-2xl">{value}</p>
      {hint && <p className="m-0 mt-0.5 text-sm text-muted">{hint}</p>}
    </div>
  )
}

/** 4 KPI hôm nay: doanh thu, số đơn, lãi gộp (chỉ OWNER), đơn web chờ. Điện thoại 2 cột, từ md 4 cột. */
export function DashboardKpis() {
  const user = useAuth((s) => s.user)
  const allowed = can(user, 'reports')
  const today = vnDate.format(new Date())
  const sales = useQuery({
    queryKey: ['reports', 'sales', 'kpi', today],
    enabled: allowed,
    queryFn: () => unwrap(api.GET('/reports/sales', { params: { query: { from: today, to: today, group_by: 'channel' } } })),
  })
  const web = useQuery({
    queryKey: ['orders', 'web-new'],
    enabled: allowed,
    queryFn: () => unwrap(api.GET('/orders', { params: { query: { channel: 'WEB', status: 'NEW', limit: 200 } } })),
  })
  if (!allowed) return null
  // API báo cáo chưa có (404): vẫn hiện khung KPI với "—" thay vì lỗi đỏ.
  const salesMissing = isMissingEndpoint(sales.error)
  if (sales.error && !salesMissing) return <ErrorState error={sales.error} onRetry={() => void sales.refetch()} />

  const rows = sales.data?.rows ?? []
  const sum = (k: 'revenue' | 'orders' | 'gross_profit') => rows.reduce((s, r) => s + (r[k] ?? 0), 0)
  const loading = !sales.data && !salesMissing
  const dash = '…'
  const na = salesMissing ? '—' : undefined
  return (
    <div className="grid grid-cols-2 gap-3 md:grid-cols-4 md:gap-4" aria-label="Chỉ số hôm nay" role="region">
      <Kpi label="Doanh thu hôm nay" value={na ?? (loading ? dash : `${formatVND(sum('revenue'))}đ`)} hint={salesMissing ? 'Chưa có dữ liệu báo cáo' : undefined} />
      <Kpi label="Số đơn" value={na ?? (loading ? dash : String(sum('orders')))} hint={loading || salesMissing ? undefined : rows.map((r) => `${r.key} ${r.orders}`).join(' · ')} />
      {can(user, 'viewProfit') && <Kpi label="Lãi gộp" value={na ?? (loading ? dash : `${formatVND(sum('gross_profit'))}đ`)} />}
      <Kpi label="Đơn web chờ" value={web.data ? String(web.data.items?.length ?? 0) : isMissingEndpoint(web.error) ? '—' : dash} hint="Trạng thái NEW" />
    </div>
  )
}
