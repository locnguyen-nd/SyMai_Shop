import { useState } from 'react'
import { Link } from 'react-router'
import { useInfiniteQuery } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatDateTime, formatVND } from '../../lib/format'
import { useMinWidth } from '../../lib/useMediaQuery'
import { Badge, EmptyState, ErrorState, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { cx } from '../../components/cx'
import { orderKeys, type Order } from './api'
import { FULFILLMENT_LABEL, KANBAN, STATUS_LABEL, type OrderStatus } from './logic'

function OrderCard({ o }: { o: Order }) {
  return (
    <Link
      to={`/orders/${o.id}`}
      className="block min-h-11 rounded-card border border-line bg-white p-3 no-underline hover:border-brand-600"
      data-testid="kanban-card"
    >
      <div className="flex items-start gap-2">
        <b className="min-w-0 flex-1 truncate text-ink">{o.code}</b>
        <span className="font-semibold text-ink">{formatVND(o.total, true)}</span>
      </div>
      <div className="mt-1 truncate text-sm text-ink-2">{o.customer?.name ?? 'Khách lẻ'} · {o.customer?.phone ?? '—'}</div>
      <div className="mt-2 flex flex-wrap items-center gap-2 text-sm text-muted">
        <Badge tone={o.fulfillment === 'PICKUP' ? 'warning' : 'neutral'}>{o.fulfillment ? FULFILLMENT_LABEL[o.fulfillment] : ''}</Badge>
        {o.payment_status === 'PAID' && <Badge tone="success">Đã TT</Badge>}
        <span>{formatDateTime(o.created_at)}</span>
      </div>
    </Link>
  )
}

const COLUMN_PAGE = 25

/** Một cột kanban = một truy vấn theo trạng thái, phân trang cursor; 'Xem thêm' nạp trang kế. */
function useColumn(status: OrderStatus) {
  const q = useInfiniteQuery({
    queryKey: [...orderKeys.all, 'kanban', status],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam }) =>
      unwrap(api.GET('/orders', { params: { query: { channel: 'WEB', status, cursor: pageParam, limit: COLUMN_PAGE } } })),
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    refetchInterval: 15_000,
  })
  const items: Order[] = q.data?.pages.flatMap((p) => p.items ?? []) ?? []
  /** Số đơn đã nạp; có dấu + khi còn trang kế. */
  const countLabel = `${items.length}${q.hasNextPage ? '+' : ''}`
  return { status, q, items, countLabel }
}

function MoreButton({ col }: { col: ReturnType<typeof useColumn> }) {
  if (!col.q.hasNextPage) return null
  return (
    <Button variant="secondary" loading={col.q.isFetchingNextPage} onClick={() => void col.q.fetchNextPage()}>Xem thêm</Button>
  )
}

/** Kanban đơn web: ≥ md các cột cạnh nhau; < md tab cuộn ngang theo trạng thái. */
export function Kanban() {
  const isMd = useMinWidth('md')
  const [tab, setTab] = useState<OrderStatus>('NEW')
  // KANBAN cố định 5 cột → gọi hook tường minh từng cột (đúng thứ tự hook).
  const cols = [useColumn(KANBAN[0]), useColumn(KANBAN[1]), useColumn(KANBAN[2]), useColumn(KANBAN[3]), useColumn(KANBAN[4])]
  const by = (s: OrderStatus) => cols.find((c) => c.status === s)!
  const failed = cols.find((c) => c.q.error && !c.q.data)
  if (cols.every((c) => c.q.isLoading)) return <Spinner />
  if (failed) return <ErrorState error={failed.q.error} onRetry={() => void failed.q.refetch()} />

  if (!isMd) {
    return (
      <div>
        <div role="tablist" aria-label="Trạng thái đơn web" className="-mx-4 flex gap-2 overflow-x-auto px-4 pb-2">
          {KANBAN.map((s) => (
            <button
              key={s}
              role="tab"
              type="button"
              aria-selected={tab === s}
              onClick={() => setTab(s)}
              className={cx(
                'inline-flex min-h-11 shrink-0 items-center gap-2 rounded-full border px-4 text-[15px] font-semibold',
                tab === s ? 'border-brand-700 bg-brand-700 text-white' : 'border-line bg-white text-ink-2',
              )}
            >
              {STATUS_LABEL[s]}
              <span className={cx('rounded-full px-1.5 text-sm', tab === s ? 'bg-white/25' : 'bg-line-soft')}>{by(s).countLabel}</span>
            </button>
          ))}
        </div>
        <div role="tabpanel" className="mt-2 flex flex-col gap-2">
          {by(tab).items.length === 0 ? <EmptyState>Không có đơn</EmptyState> : by(tab).items.map((o) => <OrderCard key={o.id} o={o} />)}
          <MoreButton col={by(tab)} />
        </div>
      </div>
    )
  }

  return (
    <div className="grid grid-cols-5 gap-3 max-lg:overflow-x-auto max-lg:[grid-template-columns:repeat(5,minmax(220px,1fr))]">
      {KANBAN.map((s) => (
        <section key={s} aria-label={STATUS_LABEL[s]} className="flex min-w-0 flex-col gap-2 rounded-card bg-surface/70 p-2">
          <h3 className="m-0 flex items-center gap-2 px-1 text-[15px] font-semibold">
            {STATUS_LABEL[s]}
            <span className="rounded-full bg-white px-2 text-sm text-ink-2">{by(s).countLabel}</span>
          </h3>
          {by(s).items.map((o) => <OrderCard key={o.id} o={o} />)}
          {by(s).items.length === 0 && <p className="m-0 p-3 text-center text-sm text-muted">Trống</p>}
          <MoreButton col={by(s)} />
        </section>
      ))}
    </div>
  )
}
