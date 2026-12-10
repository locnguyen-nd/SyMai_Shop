import { useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { errMsg } from '../admin/http'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { TextField } from '../../components/Field'
import { Modal } from '../pos/Modal'

type Group = Schemas['ProductGroup']
interface Variant { product_id: number; name: string; values: Record<string, string> }
interface Draft { id?: number; name: string; keys: string; variants: Variant[] }

const keysOf = (s: string) => s.split(',').map((k) => k.trim()).filter(Boolean)

/** Nhóm biến thể / size (O-14): một mã cha gom nhiều SP theo size, quy cách… OWNER. */
export function ProductGroupsPage() {
  const qc = useQueryClient()
  const [q, setQ] = useState('')
  const [edit, setEdit] = useState<Draft | null>(null)
  const list = useQuery({ queryKey: ['product-groups', q], queryFn: () => unwrap(api.GET('/product-groups', { params: { query: { q: q || undefined } } })) })

  const cols: Column<Group>[] = [
    { key: 'n', header: 'Nhóm', card: 'title', cell: (g) => g.name },
    { key: 'k', header: 'Thuộc tính', cell: (g) => (g.attribute_keys ?? []).join(', ') },
    { key: 'c', header: 'Số biến thể', align: 'right', card: 'aside', cell: (g) => <Badge tone="brand">{g.variant_count ?? 0}</Badge> },
  ]
  const open = (g: Group) => setEdit({
    id: g.id, name: g.name ?? '', keys: (g.attribute_keys ?? ['size']).join(', '),
    variants: (g.variants ?? []).map((v) => ({ product_id: v.product_id!, name: v.name ?? '', values: v.variant_values ?? {} })),
  })

  return (
    <div>
      <PageHeader
        title="Nhóm size / biến thể"
        subtitle="Gom nhiều sản phẩm cùng loại (vd. bỉm Size S/M/L) thành một mã cha trên website"
        actions={<><Link to="/products" className="inline-flex min-h-11 items-center rounded-[10px] border border-line px-4 font-semibold text-ink-2 no-underline">Về sản phẩm</Link><Button onClick={() => setEdit({ name: '', keys: 'size', variants: [] })}>+ Tạo nhóm</Button></>}
      />
      <Card>
        <div className="mb-3 sm:max-w-sm"><TextField label="Tìm nhóm" value={q} onChange={(e) => setQ(e.target.value)} /></div>
        <DataTable label="Nhóm biến thể" rows={list.data?.items} columns={cols} rowKey={(g) => g.id!} onRowClick={open} loading={list.isLoading} error={list.error} onRetry={() => void list.refetch()} empty="Chưa có nhóm nào" />
      </Card>
      {edit && <GroupDialog draft={edit} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); void qc.invalidateQueries({ queryKey: ['product-groups'] }) }} />}
    </div>
  )
}

function GroupDialog({ draft, onClose, onSaved }: { draft: Draft; onClose: () => void; onSaved: () => void }) {
  const [d, setD] = useState(draft)
  const [find, setFind] = useState('')
  const keys = keysOf(d.keys)
  const found = useQuery({
    queryKey: ['group-find', find], enabled: find.trim().length >= 2,
    queryFn: () => unwrap(api.GET('/products', { params: { query: { q: find.trim(), limit: 8 } } })),
  })
  const save = useMutation({
    mutationFn: () => {
      const body = {
        name: d.name.trim(), attribute_keys: keys.length ? keys : ['size'],
        variants: d.variants.map((v) => ({ product_id: v.product_id, variant_values: Object.fromEntries(keys.map((k) => [k, (v.values[k] ?? '').trim()]).filter(([, x]) => x)) })),
      }
      return d.id
        ? unwrap(api.PATCH('/product-groups/{id}', { params: { path: { id: d.id } }, body }))
        : unwrap(api.POST('/product-groups', { body }))
    },
    onSuccess: onSaved,
  })
  const setVal = (pid: number, k: string, v: string) => setD({ ...d, variants: d.variants.map((x) => (x.product_id === pid ? { ...x, values: { ...x.values, [k]: v } } : x)) })

  return (
    <Modal open title={d.id ? 'Sửa nhóm' : 'Tạo nhóm'} onClose={onClose} wide>
      <div className="flex flex-col gap-3">
        <h2 className="m-0 text-xl font-bold">{d.id ? 'Sửa nhóm' : 'Tạo nhóm'}</h2>
        <TextField label="Tên nhóm (mã cha)" required value={d.name} onChange={(e) => setD({ ...d, name: e.target.value })} />
        <TextField label="Thuộc tính, cách nhau dấu phẩy" value={d.keys} onChange={(e) => setD({ ...d, keys: e.target.value })} hint="Ví dụ: size hoặc size, quy cách" />
        <div>
          <TextField label="Thêm sản phẩm vào nhóm" placeholder="Gõ tên hoặc mã sản phẩm" value={find} onChange={(e) => setFind(e.target.value)} />
          {(found.data?.items?.length ?? 0) > 0 && (
            <ul aria-label="Kết quả" className="m-0 mt-1 list-none rounded-card border border-line bg-white p-1">
              {found.data!.items!.filter((p) => !d.variants.some((v) => v.product_id === p.id)).map((p) => (
                <li key={p.id}>
                  <button type="button" className="min-h-11 w-full rounded-lg px-3 text-left hover:bg-brand-50" onClick={() => { setD({ ...d, variants: [...d.variants, { product_id: p.id!, name: p.name ?? '', values: {} }] }); setFind('') }}>
                    {p.name}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {d.variants.map((v) => (
            <li key={v.product_id} className="rounded-card border border-line-soft p-3">
              <div className="mb-2 flex items-center gap-2">
                <b className="flex-1">{v.name}</b>
                <Button variant="ghost" className="text-red-700" onClick={() => setD({ ...d, variants: d.variants.filter((x) => x.product_id !== v.product_id) })}>Bỏ</Button>
              </div>
              <div className="grid grid-cols-2 gap-2">
                {keys.map((k) => <TextField key={k} label={k} value={v.values[k] ?? ''} onChange={(e) => setVal(v.product_id, k, e.target.value)} />)}
              </div>
            </li>
          ))}
        </ul>
        {save.isError && <p role="alert" className="m-0 text-red-700">{errMsg(save.error)}</p>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Đóng</Button>
          <Button loading={save.isPending} disabled={d.name.trim().length < 2} onClick={() => save.mutate()}>Lưu nhóm</Button>
        </div>
      </div>
    </Modal>
  )
}
