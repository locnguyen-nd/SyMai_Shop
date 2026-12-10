import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '../../components/Button'
import { Card, CardHeader } from '../../components/Card'
import { DataTable, type Column } from '../../components/DataTable'
import { FormGrid, TextField } from '../../components/Field'
import { formatDateTime } from '../../lib/format'
import { call, errMsg } from '../admin/http'
import { Notice } from '../admin/ui'
import { Modal } from '../pos/Modal'
import { Markdown } from './markdown'

interface StaticPage { slug: string; title: string; body_md: string; updated_at: string }
const columns: Column<StaticPage>[] = [
  { key: 't', header: 'Trang', card: 'title', cell: (r) => r.title },
  { key: 's', header: 'Đường dẫn', card: 'subtitle', cell: (r) => `/${r.slug}` },
  { key: 'u', header: 'Cập nhật', cell: (r) => formatDateTime(r.updated_at) },
]

/** Trang tĩnh (giới thiệu, chính sách): sửa tiêu đề + Markdown, có xem trước. */
export function PagesTab() {
  const qc = useQueryClient()
  const [edit, setEdit] = useState<StaticPage | null>(null)
  const [ok, setOk] = useState(false)
  const q = useQuery({ queryKey: ['admin', 'pages'], queryFn: async () => { const r = await call<{ items: StaticPage[] } | StaticPage[]>('GET', '/admin/pages'); return Array.isArray(r) ? r : r.items } })
  const save = useMutation({
    mutationFn: (p: StaticPage) => call('PUT', `/admin/pages/${p.slug}`, { body: { title: p.title, body_md: p.body_md } }),
    onSuccess: () => { setEdit(null); setOk(true); void qc.invalidateQueries({ queryKey: ['admin', 'pages'] }) },
  })
  return (
    <Card>
      <CardHeader title="Trang tĩnh" />
      {ok && <div className="mb-3"><Notice tone="ok">Đã lưu</Notice></div>}
      <DataTable label="Trang tĩnh" rows={q.data} columns={columns} rowKey={(r) => r.slug} loading={q.isLoading} error={q.error} onRowClick={(r) => { save.reset(); setOk(false); setEdit(r) }} />
      <Modal open={!!edit} title="Sửa trang tĩnh" wide onClose={() => setEdit(null)}>
        {edit && (
          <form className="flex flex-col gap-4" onSubmit={(e) => { e.preventDefault(); save.mutate(edit) }}>
            <FormGrid>
              <TextField label="Tiêu đề" required value={edit.title} onChange={(e) => setEdit({ ...edit, title: e.target.value })} />
            </FormGrid>
            <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
              <div className="flex flex-col gap-2">
                <label htmlFor="page-md" className="text-sm font-medium text-ink-2">Nội dung (Markdown)</label>
                <textarea id="page-md" rows={10} value={edit.body_md} onChange={(e) => setEdit({ ...edit, body_md: e.target.value })} className="min-h-40 w-full rounded-[10px] border border-line p-3 font-mono text-[15px]" />
              </div>
              <div className="rounded-card border border-line bg-surface/40 p-3"><Markdown source={edit.body_md} /></div>
            </div>
            {save.error && <Notice tone="error">{errMsg(save.error)}</Notice>}
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setEdit(null)}>Hủy</Button>
              <Button type="submit" loading={save.isPending} disabled={!edit.title.trim()}>Lưu</Button>
            </div>
          </form>
        )}
      </Modal>
    </Card>
  )
}
