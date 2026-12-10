import { useDeferredValue, useMemo, useState } from 'react'
import { useNavigate } from 'react-router'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { formatVND } from '../../lib/format'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { Pagination } from '../../components/Pagination'
import { usePager } from '../../lib/usePager'
import { SelectField } from '../../components/Field'
import { Icon } from '../../components/Icon'
import { useCatalogRefs } from './useCatalogRefs'
import { draftToInput, productToDraft } from './mapping'
import { BulkAssignBar } from '../labels/BulkAssignBar'
import { useLabels } from '../labels/api'
import { LabelIcon } from '@symai/ui'
import { useConfirm } from '../../components/Confirm'

type Product = Schemas['Product']

const thumbOf = (p: Product) => (p.images?.find((i) => i.w === 400) ?? p.images?.[0])?.url
const fullOf = (p: Product) => (p.images?.find((i) => i.w === 1200) ?? p.images?.[p.images.length - 1])?.url

function Thumb({ p, onView }: { p: Product; onView: (p: Product) => void }) {
  const src = thumbOf(p)
  if (!src) return <span className="grid size-12 place-items-center rounded-lg bg-line-soft text-xs text-muted" aria-label="Chưa có ảnh">—</span>
  return (
    <button type="button" aria-label={`Xem ảnh ${p.name}`} onClick={(e) => { e.stopPropagation(); onView(p) }} className="block size-12 overflow-hidden rounded-lg border border-line bg-white p-0">
      <img src={src} alt="" loading="lazy" className="size-full object-cover" />
    </button>
  )
}

const baseCols: Column<Product>[] = [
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
  const confirm = useConfirm()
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
  const qc = useQueryClient()
  const [view, setView] = useState<Product | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const toggleActive = useMutation({
    mutationFn: async (p: Product) => {
      const full = await unwrap(api.GET('/products/{id}', { params: { path: { id: p.id as number } } }))
      await unwrap(api.PUT('/products/{id}', { params: { path: { id: p.id as number } }, body: { ...draftToInput(productToDraft(full)), is_active: p.is_active === false } }))
    },
    onSuccess: () => { setErr(null); void qc.invalidateQueries({ queryKey: ['products'] }) },
    onError: (e) => setErr((e as Error).message),
  })
  const editable = can(user, 'productsEdit')
  const rowActions = (p: Product) => (
    <Button
      variant="ghost"
      loading={toggleActive.isPending && toggleActive.variables?.id === p.id}
      onClick={() => {
        const off = p.is_active !== false
        void confirm(off
          ? { title: `Xóa "${p.name}" khỏi danh sách bán?`, message: 'Sản phẩm chuyển sang "Ngừng bán"; lịch sử đơn và tồn kho vẫn giữ nguyên, có thể bán lại bất cứ lúc nào.', confirmLabel: 'Xóa', tone: 'danger' }
          : { title: `Bán lại "${p.name}"?`, confirmLabel: 'Bán lại' }).then((ok) => { if (ok) toggleActive.mutate(p) })
      }}
    >
      {p.is_active === false ? 'Bán lại' : 'Xóa'}
    </Button>
  )
  const cols = useMemo<Column<Product>[]>(() => [
    { key: 'img', header: 'Ảnh', card: 'hidden', cell: (p) => <Thumb p={p} onView={setView} /> },
    ...baseCols,
  ], [])

  const pager = usePager(JSON.stringify([dq, brand, category, status, stock, labelCode]))
  const query = useQuery({
    queryKey: ['products', { q: dq, brand, category, status, stock, labelCode, cursor: pager.cursor, limit: pager.limit }],
    queryFn: () =>
      unwrap(
        api.GET('/products', {
          params: {
            query: {
              q: dq || undefined,
              brand_id: brand ? Number(brand) : undefined,
              category_id: category ? Number(category) : undefined,
              is_active: status ? status === 'active' : undefined,
              in_stock: stock ? stock === 'in' : undefined,
              label: labelCode || undefined,
              cursor: pager.cursor,
              limit: pager.limit,
            },
          },
        }),
      ),
    placeholderData: keepPreviousData,
  })

  const rows = query.data?.items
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
        <div className="mb-3 grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-[minmax(260px,2fr)_repeat(5,minmax(0,1fr))]">
          <label className="relative block sm:col-span-2 xl:col-span-1">
            <span className="sr-only">Tìm sản phẩm</span>
            <Icon name="search" className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted" />
            <input
              type="search"
              value={q}
              onChange={(e) => setQ(e.target.value)}
              placeholder="Tìm tên hoặc SKU"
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
        {err && <p role="alert" className="mb-3 mt-0 text-red-800">{err}</p>}
        {canAssign && <BulkAssignBar productIds={[...selected]} onDone={() => setSelected(new Set())} />}
        <DataTable
          label="Danh sách sản phẩm"
          rows={rows}
          columns={cols}
          actions={editable ? rowActions : undefined}
          rowKey={(p) => p.id ?? p.sku ?? ''}
          onRowClick={(p) => void navigate(`/products/${p.id}`)}
          selection={canAssign && labelList.data ? { selected, onToggle: toggleOne, onToggleAll: toggleAll, rowLabel: (p) => `Chọn ${p.name}` } : undefined}
          loading={query.isLoading}
          error={query.error}
          onRetry={() => void query.refetch()}
          empty={dq ? `Không tìm thấy “${dq}”` : filtered ? 'Không có sản phẩm khớp bộ lọc' : 'Chưa có sản phẩm'}
        />
        <Pagination pager={pager} count={rows?.length ?? 0} nextCursor={query.data?.next_cursor} loading={query.isFetching} />
      </Card>
      {view && (
        <dialog
          ref={(d) => { if (d && !d.open) d.showModal?.() }}
          aria-label={`Ảnh ${view.name}`}
          onClose={() => setView(null)}
          onClick={(e) => e.target === e.currentTarget && setView(null)}
          className="m-auto max-h-[90dvh] max-w-[min(92vw,720px)] rounded-card bg-white p-3 backdrop:bg-ink/60"
        >
          <img src={fullOf(view)} alt={view.name} className="max-h-[78dvh] w-full rounded-lg object-contain" />
          <div className="mt-2 flex items-center justify-between gap-3"><b>{view.name}</b><Button variant="secondary" onClick={() => setView(null)}>Đóng</Button></div>
        </dialog>
      )}
    </>
  )
}
