import { useRef } from 'react'
import { useQuery } from '@tanstack/react-query'
import { listOf } from '../../lib/listOf'
import { Badge } from '../../components/Card'
import { Button } from '../../components/Button'
import type { Column } from '../../components/DataTable'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatDateTime } from '../../lib/format'
import { call } from '../admin/http'
import { isoToLocalInput, localInputToIso } from '../admin/ui'
import { CrudTab } from './crud'
import { ImageKeyField, useUnitOptions } from './fields'
import { Markdown } from './markdown'

type Status = 'DRAFT' | 'SCHEDULED' | 'PUBLISHED' | 'ARCHIVED'
interface Post extends Record<string, unknown> {
  slug: string
  title: string
  excerpt: string | null
  cover_key?: string | null
  cover_url: string | null
  status: Status
  published_at: string | null
  body_md: string
  product_ids: number[]
  /** openapi 0.7.2: danh mục bài viết (GET /admin/post-categories). */
  category_id?: number | null
}
const STATUS: Record<Status, { label: string; tone: 'neutral' | 'warning' | 'success' }> = {
  DRAFT: { label: 'Nháp', tone: 'neutral' },
  SCHEDULED: { label: 'Lên lịch', tone: 'warning' },
  PUBLISHED: { label: 'Đã đăng', tone: 'success' },
  ARCHIVED: { label: 'Lưu trữ', tone: 'neutral' },
}
interface PostWithId extends Post { id?: number }

/** Lưu bài: PUT/POST theo schema input; "Lên lịch" = lưu nháp rồi POST /publish với publish_at. */
async function savePost(v: PostWithId, isNew: boolean) {
  const body = {
    slug: v.slug, title: v.title.trim(), excerpt: v.excerpt, cover_key: v.cover_key ?? null, body_md: v.body_md,
    status: v.status === 'SCHEDULED' ? 'DRAFT' : v.status, product_ids: v.product_ids, category_id: v.category_id ?? null,
  }
  const saved = isNew ? await call<{ id: number }>('POST', '/admin/posts', { body }) : await call<{ id: number }>('PUT', `/admin/posts/${v.id}`, { body })
  if (v.status === 'SCHEDULED') await call('POST', `/admin/posts/${saved.id ?? v.id}/publish`, { body: { publish_at: v.published_at } })
  return saved
}

export const slugify = (s: string) =>
  s.toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/đ/g, 'd').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '')

const columns: Column<PostWithId>[] = [
  { key: 't', header: 'Tiêu đề', card: 'title', cell: (r) => r.title },
  { key: 's', header: 'Trạng thái', card: 'aside', cell: (r) => <Badge tone={STATUS[r.status].tone}>{STATUS[r.status].label}</Badge> },
  { key: 'c', header: 'Đường dẫn', card: 'subtitle', cell: (r) => r.slug },
  { key: 'p', header: 'Đăng lúc', cell: (r) => formatDateTime(r.published_at) },
]

export function PostsTab() {
  const ta = useRef<HTMLTextAreaElement>(null)
  const opts = useUnitOptions().data ?? []
  const cats = useQuery({ queryKey: ['admin', 'post-categories'], retry: false, queryFn: async () => listOf(await call<{ id: number; name: string }[] | { items: { id: number; name: string }[] }>('GET', '/admin/post-categories')) })
  const products = [...new Map(opts.map((o) => [o.product_id, o.product_name])).entries()]
  return (
    <CrudTab<PostWithId>
      name="posts" title="Bài viết" idKey="id" wide saver={savePost} addLabel="Viết bài mới" columns={columns}
      blank={() => ({ slug: '', title: '', excerpt: null, cover_key: null, cover_url: null, status: 'DRAFT', published_at: null, body_md: '', product_ids: [] })}
      canSave={(v) => !!v.title.trim() && !!v.slug.trim() && (v.status !== 'SCHEDULED' || !!v.published_at)}
      form={({ value: v, set, isNew }) => (
        <div className="flex flex-col gap-4">
          <FormGrid>
            <TextField label="Tiêu đề" required value={v.title} onChange={(e) => set({ title: e.target.value, ...(isNew ? { slug: slugify(e.target.value) } : {}) })} />
            <TextField label="Slug (đường dẫn)" required readOnly={!isNew} value={v.slug} onChange={(e) => set({ slug: slugify(e.target.value) })} />
            <TextField label="Mô tả ngắn" full value={v.excerpt ?? ''} onChange={(e) => set({ excerpt: e.target.value || null })} />
            <ImageKeyField purpose="post" label="Ảnh bìa" value={v.cover_key} previewUrl={v.cover_url} onChange={(cover_key) => set({ cover_key })} />
            {(cats.data?.length ?? 0) > 0 && (
              <SelectField label="Danh mục" value={v.category_id ?? ''} onChange={(e) => set({ category_id: e.target.value ? Number(e.target.value) : null })}>
                <option value="">— Không chọn —</option>
                {cats.data!.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
              </SelectField>
            )}
            <SelectField label="Trạng thái" value={v.status} onChange={(e) => set({ status: e.target.value as Status })}>
              {(Object.keys(STATUS) as Status[]).filter((s) => s !== 'ARCHIVED' || v.status === 'ARCHIVED' || !isNew).map((s) => <option key={s} value={s}>{STATUS[s].label}</option>)}
            </SelectField>
            {v.status === 'SCHEDULED' && (
              <TextField label="Giờ đăng" type="datetime-local" required value={isoToLocalInput(v.published_at)} onChange={(e) => set({ published_at: localInputToIso(e.target.value) })} />
            )}
            <SelectField label="Gắn sản phẩm" value="" onChange={(e) => { const id = Number(e.target.value); if (id && !v.product_ids.includes(id)) set({ product_ids: [...v.product_ids, id] }) }}>
              <option value="">— Thêm sản phẩm —</option>
              {products.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
            </SelectField>
          </FormGrid>
          {v.product_ids.length > 0 && (
            <ul className="m-0 flex list-none flex-wrap gap-2 p-0" aria-label="Sản phẩm đã gắn">
              {v.product_ids.map((id) => (
                <li key={id}>
                  <button type="button" className="min-h-11 rounded-full border border-line bg-brand-50 px-3 text-sm" onClick={() => set({ product_ids: v.product_ids.filter((x) => x !== id) })} aria-label={`Bỏ ${products.find(([p]) => p === id)?.[1] ?? id}`}>
                    {products.find(([p]) => p === id)?.[1] ?? `SP #${id}`} ✕
                  </button>
                </li>
              ))}
            </ul>
          )}
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <div className="flex min-w-0 flex-col gap-2">
              <label htmlFor="post-md" className="text-sm font-medium text-ink-2">Nội dung (Markdown)</label>
              <textarea
                id="post-md" ref={ta} rows={12} value={v.body_md} onChange={(e) => set({ body_md: e.target.value })}
                className="min-h-48 w-full rounded-[10px] border border-line p-3 font-mono text-[15px] focus:border-brand-600 focus:outline-none focus:ring-2 focus:ring-brand-100"
              />
              <div className="flex flex-wrap gap-2">
                <Button variant="secondary" onClick={() => set({ body_md: v.body_md + '\n\n## Tiêu đề phụ\n' })}>+ Tiêu đề</Button>
                <Button variant="secondary" onClick={() => set({ body_md: v.body_md + ' **đậm** ' })}>+ Đậm</Button>
                <Button variant="secondary" onClick={() => set({ body_md: v.body_md + '\n- mục\n- mục\n' })}>+ Danh sách</Button>
              </div>
            </div>
            <div className="min-w-0">
              <p className="mb-2 text-sm font-medium text-ink-2">Xem trước</p>
              <div className="min-h-48 rounded-card border border-line bg-surface/40 p-3"><Markdown source={v.body_md} /></div>
            </div>
          </div>
        </div>
      )}
    />
  )
}
