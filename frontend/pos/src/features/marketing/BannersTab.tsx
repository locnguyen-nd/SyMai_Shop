import { Badge } from '../../components/Card'
import type { Column } from '../../components/DataTable'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatDate } from '../../lib/format'
import { isoToLocalInput, localInputToIso } from '../admin/ui'
import { CrudTab } from './crud'
import { ImageKeyField } from './fields'

interface Banner extends Record<string, unknown> {
  id?: number
  title: string
  subtitle: string | null
  image_key: string
  image_url?: string | null
  sort_order?: number
  is_active?: boolean
  link_url: string | null
  placement: string
  starts_at: string | null
  ends_at: string | null
}
const PLACEMENT: Record<string, string> = { HOME_HERO: 'Trang chủ — hero', HOME_STRIP: 'Trang chủ — dải', PROMO_PAGE: 'Trang khuyến mãi', CATEGORY: 'Danh mục' }

const columns: Column<Banner>[] = [
  { key: 't', header: 'Tiêu đề', card: 'title', cell: (r) => r.title },
  { key: 'p', header: 'Vị trí', card: 'subtitle', cell: (r) => PLACEMENT[r.placement] ?? r.placement },
  { key: 'a', header: 'Bật', cell: (r) => (r.is_active === false ? <Badge tone="neutral">Tắt</Badge> : <Badge tone="success">Bật</Badge>) },
  { key: 'd', header: 'Hiển thị', cell: (r) => (r.starts_at || r.ends_at ? `${formatDate(r.starts_at)} → ${formatDate(r.ends_at)}` : <Badge tone="success">Luôn hiển thị</Badge>) },
]

export function BannersTab() {
  return (
    <CrudTab<Banner>
      name="banners" title="Banner" idKey="id" addLabel="Thêm banner" columns={columns}
      blank={() => ({ title: '', subtitle: null, image_key: '', link_url: null, sort_order: 0, is_active: true, placement: 'HOME_HERO', starts_at: null, ends_at: null })}
      canSave={(v) => !!v.title.trim() && !!v.image_key.trim()}
      toInput={(v) => ({ title: v.title.trim(), subtitle: v.subtitle, image_key: v.image_key, link_url: v.link_url, placement: v.placement, sort_order: v.sort_order ?? 0, starts_at: v.starts_at, ends_at: v.ends_at, is_active: v.is_active ?? true })}
      form={({ value: v, set }) => (
        <FormGrid>
          <TextField label="Tiêu đề" required value={v.title} onChange={(e) => set({ title: e.target.value })} />
          <TextField label="Phụ đề" value={v.subtitle ?? ''} onChange={(e) => set({ subtitle: e.target.value || null })} />
          <ImageKeyField purpose="banner" label="Ảnh banner" required value={v.image_key} previewUrl={v.image_url} onChange={(image_key) => set({ image_key })} />
          <TextField label="Thứ tự" inputMode="numeric" value={String(v.sort_order ?? 0)} onChange={(e) => set({ sort_order: Number(e.target.value.replace(/\D/g, '')) || 0 })} />
          <SelectField label="Trạng thái" value={v.is_active === false ? 'off' : 'on'} onChange={(e) => set({ is_active: e.target.value === 'on' })}>
            <option value="on">Đang bật</option>
            <option value="off">Tắt</option>
          </SelectField>
          <TextField label="Liên kết" inputMode="url" value={v.link_url ?? ''} onChange={(e) => set({ link_url: e.target.value || null })} />
          <SelectField label="Vị trí" value={v.placement} onChange={(e) => set({ placement: e.target.value })}>
            {Object.entries(PLACEMENT).map(([k, l]) => <option key={k} value={k}>{l}</option>)}
          </SelectField>
          <TextField label="Bắt đầu" type="datetime-local" value={isoToLocalInput(v.starts_at)} onChange={(e) => set({ starts_at: localInputToIso(e.target.value) })} />
          <TextField label="Kết thúc" type="datetime-local" value={isoToLocalInput(v.ends_at)} onChange={(e) => set({ ends_at: localInputToIso(e.target.value) })} />
        </FormGrid>
      )}
    />
  )
}
