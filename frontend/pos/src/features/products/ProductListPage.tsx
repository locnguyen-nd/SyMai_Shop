import { useDeferredValue, useMemo, useState } from 'react'
import { useNavigate } from 'react-router'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { formatVND } from '../../lib/format'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { SelectField } from '../../components/Field'
import { Icon } from '../../components/Icon'
import { useCatalogRefs } from './useCatalogRefs'
import { BulkAssignBar } from '../labels/BulkAssignBar'
import { useLabels } from '../labels/api'
import { LabelIcon } from '@symai/ui'

type Product = Schemas['Product']

const cols: Column<Product>[] = [
  { key: 'name', header: 'Sản phẩm', cell: (p) => p.name, card: 'title' },
  { key: 'sku', header: 'SKU', cell: (p) => p.sku, card: 'subtitle' },
  {
    key: 'labels',
    header: 'Nhãn',
    card: 'hidden',
    cell: (p) => (p.labels?.length ? <span className="inline-flex gap-1">{p.labels.map((l) => <LabelIcon key={l.code} label={l} size={24} variant="soft" />)}</span> : <span className="text-muted">—</span>),
  },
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
    key: 'status',
    header: 'Trạng thái',
    cell: (p) => (p.is_active === false ? <Badge>Ngừng bán</Badge> : <Badge tone="brand">Đang bán</Badge>),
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

/** Danh sách SP (F-02): tìm không dấu, lọc hãng/nhóm/trạng thái/còn-hết; nút Thêm SP chỉ OWNER. */
export function ProductListPage() {
  const user = useAuth((s) => s.user)
  const navigate = useNavigate()
  const refs = useCatalogRefs()
  const [q, setQ] = useState('')
  const [brand, setBrand] = useState('')
  const [category, setCategory] = useState('')
  const [status, setStatus] = useState('')
  const [stock, setStock] = useState('')
  const [labelCode, setLabelCode] = useState('')
  const [selected, setSelected] = useState<Set<number>>(new Set())
  const canAssign = can(user, 'labels')
  const labelList = useLabels(canAssign)
  const dq = useDeferredValue(q.trim())

  const query = useQuery({
    queryKey: ['products', { q: dq, brand, category, status }],
    queryFn: () =>
      unwrap(
        api.GET('/products', {
          params: {
            query: {
              q: dq || undefined,
              brand_id: brand ? Number(brand) : undefined,
              category_id: category ? Number(category) : undefined,
              is_active: status ? status === 'active' : undefined,
              limit: 200,
            },
          },
        }),
      ),
    placeholderData: keepPreviousData,
  })

  const rows = useMemo(() => {
    const items = query.data?.items
    if (!items || (!stock && !labelCode)) return items
    return items
      .filter((p) => !stock || ((p.stock?.on_hand ?? 0) > 0) === (stock === 'in'))
      .filter((p) => !labelCode || (p.labels ?? []).some((l) => l.code === labelCode))
  }, [query.data, stock, labelCode])
  const filtered = !!(dq || brand || category || status || stock || labelCode)
  const toggleOne = (p: Product) => setSelected((s) => { const n = new Set(s); if (n.has(p.id!)) n.delete(p.id!); else n.add(p.id!); return n })
  const toggleAll = () => setSelected((s) => (rows?.length && rows.every((p) => s.has(p.id!)) ? new Set() : new Set((rows ?? []).map((p) => p.id!))))

  return (
    <>
      <PageHeader
        title="Sản phẩm"
        actions={can(user, 'productsEdit') && <><Button variant="secondary" onClick={() => void navigate('/products/groups')}>Nhóm size</Button><Button onClick={() => void navigate('/products/new')}>+ Thêm sản phẩm</Button></>}
      />
      <Card>
        <div className="mb-3 grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-6">
          <label className="relative block sm:col-span-2 xl:col-span-1">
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
          <SelectField label="Hãng" value={brand} onChange={(e) => setBrand(e.target.value)}>
            <option value="">Tất cả hãng</option>
            {refs.brands.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
          </SelectField>
          <SelectField label="Nhóm hàng" value={category} onChange={(e) => setCategory(e.target.value)}>
            <option value="">Tất cả nhóm</option>
            {refs.categories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </SelectField>
          <SelectField label="Trạng thái" value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="">Tất cả</option>
            <option value="active">Đang bán</option>
            <option value="inactive">Ngừng bán</option>
          </SelectField>
          {canAssign && labelList.data && (
            <SelectField label="Nhãn" value={labelCode} onChange={(e) => { setLabelCode(e.target.value); setSelected(new Set()) }}>
              <option value="">Tất cả nhãn</option>
              {labelList.data.map((l) => <option key={l.id} value={l.code}>{l.name}</option>)}
            </SelectField>
          )}
          <SelectField label="Tồn kho" value={stock} onChange={(e) => setStock(e.target.value)}>
            <option value="">Tất cả</option>
            <option value="in">Còn hàng</option>
            <option value="out">Hết hàng</option>
          </SelectField>
        </div>
        {canAssign && <BulkAssignBar productIds={[...selected]} onDone={() => setSelected(new Set())} />}
        <DataTable
          label="Danh sách sản phẩm"
          rows={rows}
          columns={cols}
          rowKey={(p) => p.id ?? p.sku ?? ''}
          onRowClick={(p) => void navigate(`/products/${p.id}`)}
          selection={canAssign && labelList.data ? { selected, onToggle: toggleOne, onToggleAll: toggleAll, rowLabel: (p) => `Chọn ${p.name}` } : undefined}
          loading={query.isLoading}
          error={query.error}
          onRetry={() => void query.refetch()}
          empty={dq ? `Không tìm thấy “${dq}”` : filtered ? 'Không có sản phẩm khớp bộ lọc' : 'Chưa có sản phẩm'}
        />
      </Card>
    </>
  )
}
