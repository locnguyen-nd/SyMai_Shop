import { Link } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatDateTime, formatVND } from '../../lib/format'
import { Badge, Card, CardHeader } from '../../components/Card'
import { DataTable, type Column } from '../../components/DataTable'
import { CHANNEL_LABEL, STATUS_LABEL, type OrderStatus } from './logic'
import type { Order } from './api'

const TONE: Partial<Record<OrderStatus, 'neutral' | 'danger' | 'warning' | 'success' | 'brand'>> = { NEW: 'danger', COMPLETED: 'success', CANCELLED: 'neutral' }

/** Các đơn mới nhất (POS và web) cho trang Tổng quan; tự làm mới 30 giây. */
export function RecentOrders() {
  const q = useQuery({
    queryKey: ['orders', 'recent'],
    queryFn: () => unwrap(api.GET('/orders', { params: { query: { limit: 8 } } })),
    refetchInterval: 30_000,
  })
  const cols: Column<Order>[] = [
    { key: 'code', header: 'Mã đơn', card: 'title', cell: (o) => <Link to={`/orders/${o.id}`} className="font-semibold text-brand-800">{o.code}</Link> },
    { key: 'ch', header: 'Kênh', card: 'subtitle', cell: (o) => CHANNEL_LABEL[(o.channel ?? 'POS') as keyof typeof CHANNEL_LABEL] ?? o.channel },
    { key: 'cu', header: 'Khách', cell: (o) => o.customer?.name ?? 'Khách lẻ' },
    { key: 'st', header: 'Trạng thái', cell: (o) => <Badge tone={TONE[o.status as OrderStatus] ?? 'warning'}>{STATUS_LABEL[o.status as OrderStatus] ?? o.status}</Badge> },
    { key: 'tm', header: 'Lúc', cell: (o) => formatDateTime(o.created_at) },
    { key: 'tt', header: 'Tổng tiền', align: 'right', card: 'aside', cell: (o) => <b>{formatVND(o.total, true)}</b> },
  ]
  return (
    <Card>
      <CardHeader title="Đơn bán gần đây" actions={<Link to="/orders" className="text-sm font-semibold text-brand-800">Xem tất cả</Link>} />
      <DataTable label="Đơn bán gần đây" rows={q.data?.items} columns={cols} rowKey={(o) => o.id!} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty="Chưa có đơn nào" />
    </Card>
  )
}
