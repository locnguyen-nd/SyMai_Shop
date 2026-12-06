import { useDeferredValue, useState } from 'react'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../lib/api'
import { formatVND } from '../lib/format'
import { useAuth } from '../auth/store'
import { can } from '../auth/roles'
import { Badge, Card, PageHeader } from '../components/Card'
import { Button } from '../components/Button'
import { DataTable, type Column } from '../components/DataTable'
import { Icon } from '../components/Icon'

type Product = Schemas['Product']

const cols: Column<Product>[] = [
  { key: 'name', header: 'Sản phẩm', cell: (p) => p.name, card: 'title' },
  { key: 'sku', header: 'SKU', cell: (p) => p.sku, card: 'subtitle' },
  { key: 'brand', header: 'Hãng', cell: (p) => p.brand?.name ?? '—' },
  { key: 'cat', header: 'Nhóm', cell: (p) => p.category?.name ?? '—' },
  {
    key: 'price',
    header: 'Giá bán',
    align: 'right',
    cell: (p) => {
      const base = p.units?.find((u) => u.is_base) ?? p.units?.[0]
      return base ? `${formatVND(base.price)} / ${base.name}` : '—'
    },
  },
  {
    key: 'stock',
    header: 'Tồn',
    align: 'right',
    card: 'aside',
    cell: (p) => {
      const on = p.stock?.on_hand ?? 0
      return (
        <Badge tone={on <= 0 ? 'danger' : on < (p.min_stock ?? 0) ? 'warning' : 'success'}>
          {on} {p.base_unit_name}
        </Badge>
      )
    },
  },
]

/** Danh sách SP (khung F-13a, dùng DataTable). Form SP + đơn vị + mã vạch làm ở F-02. */
export function ProductsPage() {
  const user = useAuth((s) => s.user)
  const [q, setQ] = useState('')
  const dq = useDeferredValue(q.trim())
  const query = useQuery({
    queryKey: ['products', { q: dq }],
    queryFn: () => unwrap(api.GET('/products', { params: { query: { q: dq || undefined, limit: 50 } } })),
    placeholderData: keepPreviousData,
  })

  return (
    <>
      <PageHeader
        title="Sản phẩm"
        actions={can(user, 'productsEdit') && <Button disabled title="Làm ở F-02">+ Thêm sản phẩm</Button>}
      />
      <Card>
        <label className="relative mb-3 block">
          <span className="sr-only">Tìm sản phẩm</span>
          <Icon name="search" className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted" />
          <input
            type="search"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Tìm tên, SKU — gõ không dấu được (mej 0)"
            className="min-h-11 w-full rounded-[10px] border border-line bg-white pr-3 pl-10 focus:border-brand-600 focus:outline-none"
          />
        </label>
        <DataTable
          label="Danh sách sản phẩm"
          rows={query.data?.items}
          columns={cols}
          rowKey={(p) => p.id ?? p.sku ?? ''}
          loading={query.isLoading}
          error={query.error}
          onRetry={() => void query.refetch()}
          empty={dq ? `Không tìm thấy “${dq}”` : 'Chưa có sản phẩm'}
        />
      </Card>
    </>
  )
}
