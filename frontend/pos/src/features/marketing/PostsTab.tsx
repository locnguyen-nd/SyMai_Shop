import { useRef } from 'react'
import { Badge } from '../../components/Card'
import { Button } from '../../components/Button'
import type { Column } from '../../components/DataTable'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatDateTime } from '../../lib/format'
import { isoToLocalInput, localInputToIso } from '../admin/ui'
import { CrudTab } from './crud'
import { ImageField, readAsDataUrl, useUnitOptions } from './fields'
import { Markdown } from './markdown'

type Status = 'DRAFT' | 'SCHEDULED' | 'PUBLISHED'
interface Post extends Record<string, unknown> {
  slug: string
  title: string
  excerpt: string | null
  cover_url: string | null
  category: { slug: string; name: string }
  status: Status
  published_at: string | null
  body_md: string
  product_ids: number[]
}
const STATUS: Record<Status, { label: string; tone: 'neutral' | 'warning' | 'success' }> = {
  DRAFT: { label: 'Nháp', tone: 'neutral' },
  SCHEDULED: { label: 'Lên lịch', tone: 'warning' },
  PUBLISHED: { label: 'Đã đăng', tone: 'success' },
}
const CATEGORIES = [{ slug: 'cham-soc', name: 'Chăm sóc bé' }, { slug: 'tin-tuc', name: 'Tin tức' }, { slug: 'khuyen-mai', name: 'Khuyến mãi' }]

export const slugify = (s: string) =>
  s.toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/đ/g, 'd').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '')

const columns: Column<Post>[] = [
  { key: 't', header: 'Tiêu đề', card: 'title', cell: (r) => r.title },
  { key: 's', header: 'Trạng thái', card: 'aside', cell: (r) => <Badge tone={STATUS[r.status].tone}>{STATUS[r.status].label}</Badge> },
  { key: 'c', header: 'Chuyên mục', card: 'subtitle', cell: (r) => r.category.name },
  { key: 'p', header: 'Đăng lúc', cell: (r) => formatDateTime(r.published_at) },
]

export function PostsTab() {
  const ta = useRef<HTMLTextAreaElement>(null)
  const opts = useUnitOptions().data ?? []
  const products = [...new Map(opts.map((o) => [o.product_id, o.product_name])).entries()]
  return (
    <CrudTab<Post>
      name="posts" title="Bài viết" idKey="slug" wide addLabel="Viết bài mới" columns={columns}
      blank={() => ({ slug: '', title: '', excerpt: null, cover_url: null, category: CATEGORIES[0], status: 'DRAFT', published_at: null, body_md: '', product_ids: [] })}
      canSave={(v) => !!v.title.trim() && !!v.slug.trim() && (v.status !== 'SCHEDULED' || !!v.published_at)}
      form={({ value: v, set, isNew }) => (
        <div className="flex flex-col gap-4">
          <FormGrid>
            <TextField label="Tiêu đề" required value={v.title} onChange={(e) => set({ title: e.target.value, ...(isNew ? { slug: slugify(e.target.value) } : {}) })} />
            <TextField label="Slug (đường dẫn)" required readOnly={!isNew} value={v.slug} onChange={(e) => set({ slug: slugify(e.target.value) })} />
            <TextField label="Mô tả ngắn" full value={v.excerpt ?? ''} onChange={(e) => set({ excerpt: e.target.value || null })} />
            <ImageField label="Ảnh bìa" value={v.cover_url} onChange={(cover_url) => set({ cover_url })} />
            <SelectField label="Chuyên mục" value={v.category.slug} onChange={(e) => set({ category: CATEGORIES.find((c) => c.slug === e.target.value) ?? CATEGORIES[0] })}>
              {CATEGORIES.map((c) => <option key={c.slug} value={c.slug}>{c.name}</option>)}
            </SelectField>
            <SelectField label="Trạng thái" value={v.status} onChange={(e) => set({ status: e.target.value as Status })}>
              {(Object.keys(STATUS) as Status[]).map((s) => <option key={s} value={s}>{STATUS[s].label}</option>)}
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
                <label className="inline-flex min-h-11 cursor-pointer items-center rounded-[10px] border border-line bg-white px-4 text-[15px] font-semibold text-ink-2">
                  + Ảnh
                  <input type="file" accept="image/png,image/jpeg,image/webp" className="sr-only" aria-label="Chèn ảnh vào bài"
                    onChange={async (e) => { const f = e.target.files?.[0]; if (f) set({ body_md: `${v.body_md}\n\n![${f.name}](${await readAsDataUrl(f)})\n` }) }} />
                </label>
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
