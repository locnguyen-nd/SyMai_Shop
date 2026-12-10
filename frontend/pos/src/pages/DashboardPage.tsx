import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../lib/api'
import { formatDate } from '../lib/format'
import { Badge, Card, CardHeader, PageHeader } from '../components/Card'
import { DataTable, type Column } from '../components/DataTable'
import { cx } from '../components/cx'
import { RecentOrders } from '../features/orders/RecentOrders'
import { DashboardKpis } from '../features/receipts/DashboardKpis'

type Bucket = 'LT_90' | 'LT_180' | 'EXPIRED'
type NearExpiry = Schemas['Batch'] & { bucket?: Bucket; days_left?: number }
type LowStock = { product_id?: number; name?: string; available_base_qty?: number; min_stock?: number }

const BUCKETS: { key: Bucket; label: string; active: string }[] = [
  { key: 'LT_90', label: 'Dưới 90 ngày', active: 'bg-red-700 text-white border-red-700' },
  { key: 'LT_180', label: 'Dưới 180 ngày', active: 'bg-amber-500 text-white border-amber-500' },
  { key: 'EXPIRED', label: 'Đã hết hạn', active: 'bg-ink-2 text-white border-ink-2' },
]

const expiryCols: Column<NearExpiry>[] = [
  { key: 'name', header: 'Sản phẩm', cell: (r) => r.product_name, card: 'title' },
  { key: 'batch', header: 'Số lô', cell: (r) => r.batch_code, card: 'subtitle' },
  { key: 'exp', header: 'HSD', cell: (r) => formatDate(r.expiry_date) },
  { key: 'qty', header: 'Tồn', cell: (r) => r.qty_on_hand, align: 'right' },
  {
    key: 'days',
    header: 'Còn lại',
    align: 'right',
    card: 'aside',
    cell: (r) =>
      (r.days_left ?? 0) < 0 ? (
        <Badge tone="neutral">Hết hạn</Badge>
      ) : (
        <Badge tone={(r.days_left ?? 0) < 90 ? 'danger' : 'warning'}>{r.days_left} ngày</Badge>
      ),
  },
]

const lowCols: Column<LowStock>[] = [
  { key: 'name', header: 'Sản phẩm', cell: (r) => r.name, card: 'title' },
  { key: 'qty', header: 'Tồn khả dụng', cell: (r) => r.available_base_qty, align: 'right', card: 'aside' },
  { key: 'min', header: 'Tồn tối thiểu', cell: (r) => r.min_stock, align: 'right' },
]

/** Bản khung (F-01/F-13a) — KPI và biểu đồ hoàn thiện ở F-02/F-06 khi có /reports. */
export function DashboardPage() {
  const [bucket, setBucket] = useState<Bucket>('LT_90')
  const q = useQuery({
    queryKey: ['inventory', 'alerts'],
    queryFn: () => unwrap(api.GET('/inventory/alerts')),
  })
  const near = (q.data?.near_expiry ?? []) as NearExpiry[]
  const count = (b: Bucket) => near.filter((n) => n.bucket === b).length

  return (
    <>
      <PageHeader title="Tổng quan hôm nay" subtitle={formatDate(new Date().toISOString())} />
      <div className="flex flex-col gap-4 md:gap-5">
        <DashboardKpis />
        <RecentOrders />
        <Card>
          <CardHeader title="Lô hàng cận date">
            <div role="tablist" aria-label="Lọc theo hạn" className="flex w-full gap-1.5 overflow-x-auto sm:w-auto">
              {BUCKETS.map((b) => (
                <button
                  key={b.key}
                  role="tab"
                  type="button"
                  aria-selected={bucket === b.key}
                  onClick={() => setBucket(b.key)}
                  className={cx(
                    'min-h-11 shrink-0 rounded-full border px-3 text-sm font-semibold',
                    bucket === b.key ? b.active : 'border-line bg-white text-ink-2',
                  )}
                >
                  {b.label} · {count(b.key)}
                </button>
              ))}
            </div>
          </CardHeader>
          <DataTable
            label="Lô hàng cận date"
            rows={q.data ? near.filter((n) => n.bucket === bucket) : undefined}
            columns={expiryCols}
            rowKey={(r) => r.id ?? `${r.product_id}-${r.batch_code}`}
            loading={q.isLoading}
            error={q.error}
            onRetry={() => void q.refetch()}
            empty="Không có lô nào trong nhóm này"
          />
        </Card>
        <Card>
          <CardHeader title="Sắp hết hàng" />
          <DataTable
            label="Sản phẩm sắp hết hàng"
            rows={q.data?.low_stock as LowStock[] | undefined}
            columns={lowCols}
            rowKey={(r) => r.product_id ?? r.name ?? ''}
            loading={q.isLoading}
            error={q.error}
            onRetry={() => void q.refetch()}
            empty="Không có sản phẩm dưới tồn tối thiểu"
          />
        </Card>
      </div>
    </>
  )
}
