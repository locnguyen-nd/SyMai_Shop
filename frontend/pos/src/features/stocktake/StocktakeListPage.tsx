import { errMsg } from '../admin/http'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatDateTime } from '../../lib/format'
import { Badge, Card, CardHeader, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { FormGrid, TextField } from '../../components/Field'
import { Pagination } from '../../components/Pagination'
import { usePager } from '../../lib/usePager'
import { STATUS_LABEL, STATUS_TONE, stKeys, useStocktakes, type Stocktake } from './api'

const linkBtn =
  'inline-flex min-h-11 items-center justify-center rounded-[10px] border border-line bg-white px-4 text-[15px] font-semibold text-ink-2 hover:bg-brand-50'

const cols: Column<Stocktake>[] = [
  { key: 'code', header: 'Mã phiên', cell: (s) => s.code, card: 'subtitle' },
  { key: 'name', header: 'Tên phiên', cell: (s) => s.name, card: 'title' },
  { key: 'status', header: 'Trạng thái', cell: (s) => <Badge tone={STATUS_TONE[s.status!]}>{STATUS_LABEL[s.status!]}</Badge>, card: 'aside' },
  { key: 'progress', header: 'Đã đếm', align: 'right', cell: (s) => `${s.progress?.counted ?? 0}/${s.progress?.lines ?? 0} lô` },
  { key: 'at', header: 'Snapshot', align: 'right', cell: (s) => formatDateTime(s.snapshot_at) },
]

export function StocktakeListPage() {
  const pager = usePager('stocktakes')
  const q = useStocktakes(pager.cursor, pager.limit)
  const [creating, setCreating] = useState(false)
  return (
    <>
      <PageHeader
        title="Kiểm kho"
        subtitle="Đếm hàng theo lô trên điện thoại, đối chiếu rồi mới cập nhật tồn"
        actions={!creating && <Button onClick={() => setCreating(true)}>+ Tạo phiên kiểm</Button>}
      />
      {creating && <CreateForm onClose={() => setCreating(false)} />}
      <Card>
        <DataTable
          label="Danh sách phiên kiểm kho"
          rows={q.data?.items}
          columns={cols}
          rowKey={(s) => s.id ?? s.code ?? ''}
          loading={q.isLoading}
          error={q.error}
          onRetry={() => void q.refetch()}
          empty="Chưa có phiên kiểm nào"
          actions={(s) =>
            s.status === 'COUNTING' ? (
              <>
                <Link to={`/stocktakes/${s.id}`} className={linkBtn}>Đếm</Link>
                <Link to={`/stocktakes/${s.id}/variance`} className={linkBtn}>Xem lệch</Link>
              </>
            ) : (
              <Link to={`/stocktakes/${s.id}/variance`} className={linkBtn}>Xem lệch</Link>
            )
          }
        />
        <Pagination pager={pager} count={q.data?.items?.length ?? 0} nextCursor={q.data?.next_cursor} loading={q.isFetching} />
      </Card>
    </>
  )
}

function CreateForm({ onClose }: { onClose: () => void }) {
  const nav = useNavigate()
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [all, setAll] = useState(false)
  const [cats, setCats] = useState<number[]>([])
  const [brands, setBrands] = useState<number[]>([])
  // Nhóm/hãng suy ra từ danh mục SP (spec chưa có endpoint /categories, /brands riêng cho màn này).
  const products = useQuery({
    queryKey: ['products', { scopeOptions: true }],
    queryFn: () => unwrap(api.GET('/products', { params: { query: { limit: 200 } } })),
  })
  const catOpts = new Map<number, string>()
  const brandOpts = new Map<number, string>()
  for (const p of products.data?.items ?? []) {
    if (p.category?.id != null) catOpts.set(p.category.id, p.category.name ?? '')
    if (p.brand?.id != null) brandOpts.set(p.brand.id, p.brand.name ?? '')
  }
  const create = useMutation({
    mutationFn: () =>
      unwrap(api.POST('/inventory/stocktakes', { body: { name: name.trim(), scope: all ? { all: true } : { category_ids: cats, brand_ids: brands } } })),
    onSuccess: (st) => {
      void qc.invalidateQueries({ queryKey: stKeys.list })
      nav(`/stocktakes/${st.id}`)
    },
  })
  const toggle = (arr: number[], set: (v: number[]) => void, id: number) => set(arr.includes(id) ? arr.filter((x) => x !== id) : [...arr, id])
  const noScope = !all && cats.length === 0 && brands.length === 0
  const err = create.error as (Error & { fieldErrors?: Record<string, string> }) | null

  return (
    <Card className="mb-4">
      <CardHeader title="Tạo phiên kiểm" />
      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (!name.trim() || noScope) return
          create.mutate()
        }}
        className="flex flex-col gap-4"
      >
        <FormGrid>
          <TextField label="Tên phiên" required value={name} onChange={(e) => setName(e.target.value)} placeholder="Kiểm sữa bột kệ A" error={err?.fieldErrors?.name} />
        </FormGrid>
        <fieldset className="m-0 border-0 p-0">
          <legend className="mb-1 text-sm font-medium text-ink-2">Phạm vi (chụp snapshot tồn theo lô lúc bấm Tạo)</legend>
          <div className="flex flex-wrap gap-2">
            <Check label="Toàn bộ kho" checked={all} onChange={setAll} />
            {!all && [...catOpts].map(([id, n]) => (
              <Check key={`c${id}`} label={`Nhóm: ${n}`} checked={cats.includes(id)} onChange={() => toggle(cats, setCats, id)} />
            ))}
            {!all && [...brandOpts].map(([id, n]) => (
              <Check key={`b${id}`} label={`Hãng: ${n}`} checked={brands.includes(id)} onChange={() => toggle(brands, setBrands, id)} />
            ))}
          </div>
          {err?.fieldErrors?.scope && <p role="alert" className="mt-1 text-sm text-red-700">{err.fieldErrors.scope}</p>}
        </fieldset>
        {err && !err.fieldErrors?.name && !err.fieldErrors?.scope && <p role="alert" className="m-0 text-red-800">{errMsg(err)}</p>}
        <div className="flex flex-wrap gap-2">
          <Button type="submit" loading={create.isPending} disabled={!name.trim() || noScope}>Tạo & bắt đầu đếm</Button>
          <Button variant="secondary" onClick={onClose}>Hủy</Button>
        </div>
      </form>
    </Card>
  )
}

function Check({ label, checked, onChange }: { label: string; checked: boolean; onChange: (v: boolean) => void }) {
  return (
    <label className="inline-flex min-h-11 cursor-pointer items-center gap-2 rounded-[10px] border border-line bg-white px-3 text-[15px] has-[:checked]:border-brand-600 has-[:checked]:bg-brand-50">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="size-5 accent-brand-700" />
      {label}
    </label>
  )
}
