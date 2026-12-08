import { Badge } from '../../components/Card'
import { Button } from '../../components/Button'
import type { Column } from '../../components/DataTable'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatDateTime, formatVND } from '../../lib/format'
import { isoToLocalInput, localInputToIso, toNum } from '../admin/ui'
import { CrudTab } from './crud'
import { useUnitOptions, type UnitOption } from './fields'

interface Item {
  unit_id: number
  product_name: string
  unit_name: string
  price: number
  sale_price: number | null
  qty_limit: number | null
  per_order_limit?: number | null
  sold_qty: number
  gift: { unit_id: number; name: string; qty: number } | null
}
interface Promo extends Record<string, unknown> {
  id?: number
  name: string
  type: 'ITEM_PRICE' | 'FLASH_SALE' | 'GIFT' | 'BUNDLE'
  description: string | null
  slug?: string
  priority?: number
  is_active?: boolean
  status?: 'SCHEDULED' | 'ACTIVE' | 'ENDED' | 'DISABLED'
  has_orders?: boolean
  starts_at: string
  ends_at: string
  items: Item[]
}
const TYPE = { ITEM_PRICE: 'Giá khuyến mãi', GIFT: 'Tặng quà', BUNDLE: 'Combo', FLASH_SALE: 'Flash sale' }

const STATUS_LABEL = { SCHEDULED: 'Sắp diễn ra', ACTIVE: 'Đang chạy', ENDED: 'Đã kết thúc', DISABLED: 'Đã tắt' } as const

/** Body theo schema input (backend cấm trường lạ như id/status/product_name). */
function toInput(v: Promo, flash: boolean) {
  if (flash) {
    return {
      name: v.name.trim(), starts_at: v.starts_at, ends_at: v.ends_at,
      items: v.items.map((i) => ({ unit_id: i.unit_id, sale_price: i.sale_price, qty_limit: i.qty_limit, ...(i.per_order_limit ? { per_customer_limit: i.per_order_limit } : {}) })),
    }
  }
  return {
    name: v.name.trim(), type: v.type, description: v.description, starts_at: v.starts_at, ends_at: v.ends_at,
    ...(v.priority != null ? { priority: v.priority } : {}), is_active: v.is_active ?? true,
    items: v.items.map((i) => (v.type === 'GIFT'
      ? { unit_id: i.unit_id, qty_limit: i.qty_limit, per_order_limit: i.per_order_limit ?? null, gift_unit_id: i.gift?.unit_id, gift_qty: i.gift?.qty ?? 1 }
      : { unit_id: i.unit_id, sale_price: i.sale_price, qty_limit: i.qty_limit, per_order_limit: i.per_order_limit ?? null })),
  }
}

const toItem = (o: UnitOption): Item => ({ unit_id: o.unit_id, product_name: o.product_name, unit_name: o.unit_name, price: o.price, sale_price: null, qty_limit: null, sold_qty: 0, gift: null })

function UnitSelect({ label, value, options, onPick }: { label: string; value: number | undefined; options: UnitOption[]; onPick: (o: UnitOption) => void }) {
  return (
    <SelectField label={label} value={value ?? ''} onChange={(e) => { const o = options.find((x) => x.unit_id === Number(e.target.value)); if (o) onPick(o) }}>
      <option value="">— Chọn sản phẩm —</option>
      {options.map((o) => <option key={o.unit_id} value={o.unit_id}>{o.product_name} · {o.unit_name} ({formatVND(o.price)})</option>)}
    </SelectField>
  )
}

const columns = (flash: boolean): Column<Promo>[] => [
  { key: 'n', header: 'Chương trình', card: 'title', cell: (r) => r.name },
  { key: 't', header: 'Loại', card: 'aside', cell: (r) => <Badge tone={r.type === 'FLASH_SALE' ? 'danger' : 'brand'}>{TYPE[r.type]}</Badge> },
  { key: 's', header: 'Trạng thái', cell: (r) => (r.status ? <Badge tone={r.status === 'ACTIVE' ? 'success' : r.status === 'DISABLED' || r.status === 'ENDED' ? 'neutral' : 'warning'}>{STATUS_LABEL[r.status]}</Badge> : '—') },
  { key: 'w', header: 'Thời gian', card: 'subtitle', cell: (r) => `${formatDateTime(r.starts_at)} → ${formatDateTime(r.ends_at)}` },
  { key: 'i', header: flash ? 'Sản phẩm / suất' : 'Số mục', cell: (r) => (flash ? `${r.items[0]?.product_name ?? '—'} · ${r.items[0]?.sold_qty ?? 0}/${r.items[0]?.qty_limit ?? '∞'}` : r.items.length) },
]

/** Khuyến mãi (giá KM/quà/combo) và Flash sale (1 form gọn: SP, giá, số suất, giờ). */
export function PromotionsTab({ flash }: { flash: boolean }) {
  const opts = useUnitOptions().data ?? []
  const blank = (): Promo => ({
    name: '', type: flash ? 'FLASH_SALE' : 'ITEM_PRICE', description: null,
    starts_at: new Date(Date.now() + 3600_000).toISOString(), ends_at: new Date(Date.now() + 25 * 3600_000).toISOString(), items: [],
  })
  return (
    <CrudTab<Promo>
      key={flash ? 'flash' : 'promo'}
      name={flash ? 'flash-sales' : 'promotions'} title={flash ? 'Flash sale' : 'Khuyến mãi'} idKey="id" wide addLabel={flash ? 'Thêm flash sale' : 'Thêm khuyến mãi'}
      columns={columns(flash)} blank={blank} toInput={(v) => toInput(v, flash)}
      filter={(r) => (flash ? r.type === 'FLASH_SALE' : r.type !== 'FLASH_SALE')}
      canSave={(v) => !!v.name.trim() && v.items.length > 0 && v.items.every((i) => (v.type === 'GIFT' ? !!i.gift : i.sale_price != null && i.sale_price >= 0 && i.sale_price < i.price)) && v.ends_at > v.starts_at && (!flash || (v.items[0].qty_limit ?? 0) > 0)}
      form={({ value: v, set }) => {
        const setItem = (i: number, p: Partial<Item>) => set({ items: v.items.map((it, j) => (j === i ? { ...it, ...p } : it)) })
        return (
          <div className="flex flex-col gap-4">
            <FormGrid>
              <TextField label="Tên chương trình" required value={v.name} onChange={(e) => set({ name: e.target.value })} />
              {!flash && (
                <SelectField label="Loại" value={v.type} onChange={(e) => set({ type: e.target.value as Promo['type'] })}>
                  {(['ITEM_PRICE', 'GIFT', 'BUNDLE'] as const).map((k) => <option key={k} value={k}>{TYPE[k]}</option>)}
                </SelectField>
              )}
              <TextField label="Bắt đầu" type="datetime-local" value={isoToLocalInput(v.starts_at)} onChange={(e) => set({ starts_at: localInputToIso(e.target.value) ?? v.starts_at })} />
              <TextField label="Kết thúc" type="datetime-local" value={isoToLocalInput(v.ends_at)} onChange={(e) => set({ ends_at: localInputToIso(e.target.value) ?? v.ends_at })} error={v.ends_at <= v.starts_at ? 'Phải sau thời điểm bắt đầu' : undefined} />
            </FormGrid>
            {(flash ? [0] : v.items.map((_, i) => i).concat(v.type === 'BUNDLE' || v.items.length === 0 ? [v.items.length] : [])).map((i) => {
              const it = v.items[i]
              return (
                <fieldset key={i} className="m-0 rounded-card border border-line p-3">
                  <legend className="px-1 text-sm font-semibold">{flash ? 'Sản phẩm flash sale' : `Mục ${i + 1}`}</legend>
                  <FormGrid cols={3}>
                    <UnitSelect label="Sản phẩm · đơn vị" value={it?.unit_id} options={opts} onPick={(o) => set({ items: it ? v.items.map((x, j) => (j === i ? { ...toItem(o), sale_price: x.sale_price, qty_limit: x.qty_limit } : x)) : [...v.items, toItem(o)] })} />
                    {it && (
                      <>
                        <TextField label={`Giá KM (VND) — giá gốc ${formatVND(it.price)}`} inputMode="numeric" value={it.sale_price == null ? '' : String(it.sale_price)} onChange={(e) => setItem(i, { sale_price: toNum(e.target.value) || null })} error={it.sale_price != null && it.sale_price >= it.price ? 'Giá KM phải thấp hơn giá gốc' : undefined} />
                        <TextField label={flash ? 'Số suất' : 'Giới hạn số lượng'} inputMode="numeric" value={it.qty_limit == null ? '' : String(it.qty_limit)} hint={flash ? undefined : 'Để trống = không giới hạn'} onChange={(e) => setItem(i, { qty_limit: toNum(e.target.value) || null })} />
                      </>
                    )}
                  </FormGrid>
                  {it && v.type === 'GIFT' && (
                    <FormGrid>
                      <UnitSelect label="Quà tặng" value={it.gift?.unit_id} options={opts} onPick={(o) => setItem(i, { gift: { unit_id: o.unit_id, name: o.product_name, qty: it.gift?.qty ?? 1 } })} />
                      <TextField label="Số lượng quà" inputMode="numeric" value={String(it.gift?.qty ?? 1)} onChange={(e) => it.gift && setItem(i, { gift: { ...it.gift, qty: toNum(e.target.value) || 1 } })} />
                    </FormGrid>
                  )}
                  {it && !flash && <Button variant="ghost" onClick={() => set({ items: v.items.filter((_, j) => j !== i) })}>Bỏ mục</Button>}
                </fieldset>
              )
            })}
          </div>
        )
      }}
    />
  )
}
