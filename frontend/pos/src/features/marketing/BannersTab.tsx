import { Badge } from '../../components/Card'
import type { Column } from '../../components/DataTable'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatDate } from '../../lib/format'
import { isoToLocalInput, localInputToIso } from '../admin/ui'
import { CrudTab } from './crud'
import { ImageField } from './fields'

interface Banner extends Record<string, unknown> {
  id?: number
  title: string
  subtitle: string | null
  image_url: string
  link_url: string | null
  placement: string
  starts_at: string | null
  ends_at: string | null
}
const PLACEMENT: Record<string, string> = { HOME_HERO: 'Trang chủ — hero', HOME_STRIP: 'Trang chủ — dải', PROMO_PAGE: 'Trang khuyến mãi', CATEGORY: 'Danh mục' }

const columns: Column<Banner>[] = [
  { key: 't', header: 'Tiêu đề', card: 'title', cell: (r) => r.title },
  { key: 'p', header: 'Vị trí', card: 'subtitle', cell: (r) => PLACEMENT[r.placement] ?? r.placement },
  { key: 'd', header: 'Hiển thị', cell: (r) => (r.starts_at || r.ends_at ? `${formatDate(r.starts_at)} → ${formatDate(r.ends_at)}` : <Badge tone="success">Luôn hiển thị</Badge>) },
]

export function BannersTab() {
  return (
    <CrudTab<Banner>
      name="banners" title="Banner" idKey="id" addLabel="Thêm banner" columns={columns}
      blank={() => ({ title: '', subtitle: null, image_url: '', link_url: null, placement: 'HOME_HERO', starts_at: null, ends_at: null })}
      canSave={(v) => !!v.title.trim() && !!v.image_url.trim()}
      form={({ value: v, set }) => (
        <FormGrid>
          <TextField label="Tiêu đề" required value={v.title} onChange={(e) => set({ title: e.target.value })} />
          <TextField label="Phụ đề" value={v.subtitle ?? ''} onChange={(e) => set({ subtitle: e.target.value || null })} />
          <ImageField label="Ảnh banner" required value={v.image_url} onChange={(image_url) => set({ image_url })} />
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
