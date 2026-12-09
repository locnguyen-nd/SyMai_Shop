import { useEffect, useState, type ReactNode } from 'react'
import { Link, useLocation, useNavigate, useParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { Badge, Card, CardHeader, ErrorState, PageHeader, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { LabelPicker } from '../labels/LabelPicker'
import { ProductGiftFlags } from '../gifts/ProductGiftFlags'
import { BatchesSection, ImagesSection } from './ProductExtras'
import { UnitsEditor } from './UnitsEditor'
import { IMAGE_SIZES, resizeToWebp } from './image'
import { draftToInput, productToDraft } from './mapping'
import { useCatalogRefs } from './useCatalogRefs'
import { slugSku, uniqueSku } from './sku'
import {
  AGE_OPTIONS, emptyProduct, normalizeFieldErrors, validateProduct, type FieldErrors, type ProductDraft,
} from './units'

type Product = Schemas['Product']

function Check({ label, checked, onChange }: { label: ReactNode; checked: boolean; onChange: (v: boolean) => void }) {
  return (
    <label className="flex min-h-11 items-center gap-2">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="size-5 accent-brand-700" />
      {label}
    </label>
  )
}

const toggle = (list: string[], v: string, on: boolean) => (on ? [...list, v] : list.filter((x) => x !== v))

/** Resize + presign + PUT cho từng ảnh đã chọn. Ném lỗi đầu tiên gặp. */
async function uploadImages(productId: number, files: File[]) {
  for (const file of files) {
    const blobs = await Promise.all(IMAGE_SIZES.map(async (size) => [size, await resizeToWebp(file, size)] as const))
    const { uploads } = await unwrap(
      api.POST('/products/{id}/images/presign', {
        params: { path: { id: productId } },
        body: { content_type: 'image/webp', sizes: [...IMAGE_SIZES] },
      }),
    )
    for (const up of uploads ?? []) {
      const blob = blobs.find(([s]) => s === up.size)?.[1]
      if (!blob || !up.put_url) continue
      const res = await fetch(up.put_url, { method: 'PUT', headers: { 'Content-Type': 'image/webp' }, body: blob })
      if (!res.ok) throw new Error(`Tải ảnh lên thất bại (HTTP ${res.status})`)
    }
  }
}

function ProductForm({ product, notice }: { product?: Product; notice?: string }) {
  const user = useAuth((s) => s.user)
  const editable = can(user, 'productsEdit')
  const navigate = useNavigate()
  const qc = useQueryClient()
  const refs = useCatalogRefs()
  const [draft, setDraft] = useState<ProductDraft>(() => (product ? productToDraft(product) : emptyProduct()))
  const [errors, setErrors] = useState<FieldErrors>({})
  const [files, setFiles] = useState<File[]>([])
  const [message, setMessage] = useState<{ tone: 'ok' | 'error'; text: string } | null>(notice ? { tone: 'ok', text: notice } : null)
  const [skuTouched, setSkuTouched] = useState(!!product)
  const set = <K extends keyof ProductDraft>(k: K, v: ProductDraft[K]) => setDraft((d) => ({ ...d, [k]: v }))

  // SP mới: gợi ý mã hàng duy nhất từ tên cho tới khi người dùng tự gõ mã.
  useEffect(() => {
    if (skuTouched) return
    const base = slugSku(draft.name)
    if (!base) return
    let off = false
    const t = setTimeout(() => {
      void unwrap(api.GET('/products', { params: { query: { q: base, limit: 200 } } }))
        .then((r) => !off && setDraft((d) => ({ ...d, sku: uniqueSku(base, (r.items ?? []).map((x) => x.sku ?? '')) })))
        .catch(() => !off && setDraft((d) => ({ ...d, sku: base })))
    }, 350)
    return () => { off = true; clearTimeout(t) }
  }, [draft.name, skuTouched])

  const save = useMutation({
    mutationFn: async (d: ProductDraft) => {
      const input = draftToInput(d)
      let id = product?.id
      if (id) await unwrap(api.PUT('/products/{id}', { params: { path: { id } }, body: input }))
      else id = (await unwrap(api.POST('/products', { body: input }))).id
      if (!id) throw new Error('Máy chủ không trả id sản phẩm')
      let imageError: string | undefined
      try {
        await uploadImages(id, files)
      } catch (e) {
        imageError = e instanceof Error ? e.message : 'Tải ảnh thất bại'
      }
      const fresh = await unwrap(api.GET('/products/{id}', { params: { path: { id } } }))
      return { id, imageError, fresh }
    },
    onSuccess: async ({ id, imageError, fresh }) => {
      qc.setQueryData(['product', id], fresh)
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['products'] }),
        qc.invalidateQueries({ queryKey: ['catalog-refs'] }),
        qc.invalidateQueries({ queryKey: ['inventory', 'batches', id] }),
      ])
      setDraft(productToDraft(fresh))
      setErrors({})
      setFiles(imageError ? files : [])
      const text = imageError ? `Đã lưu sản phẩm nhưng ${imageError}` : 'Đã lưu sản phẩm'
      if (!product) void navigate(`/products/${id}`, { replace: true, state: { notice: text } })
      else setMessage({ tone: imageError ? 'error' : 'ok', text })
    },
    onError: (e) => {
      if (e instanceof ApiError && (e.status === 409 || e.status === 422)) {
        const fe = normalizeFieldErrors(e.fieldErrors)
        setErrors(fe)
        setMessage({ tone: 'error', text: Object.keys(fe).length ? 'Vui lòng sửa các mục báo lỗi bên dưới.' : e.message })
      } else setMessage({ tone: 'error', text: e instanceof Error ? e.message : 'Lưu thất bại' })
    },
  })

  const submit = (e: React.FormEvent) => {
    e.preventDefault()
    const fe = validateProduct(draft)
    setErrors(fe)
    if (Object.keys(fe).length) return setMessage({ tone: 'error', text: `Có ${Object.keys(fe).length} mục chưa hợp lệ, vui lòng kiểm tra lại.` })
    setMessage(null)
    save.mutate(draft)
  }

  const actions = (
    <>
      <Button variant="secondary" onClick={() => void navigate('/products')}>{editable ? 'Hủy' : 'Quay lại'}</Button>
      {editable && <Button type="submit" form="product-form" loading={save.isPending}>Lưu</Button>}
    </>
  )

  return (
    <>
      <Link to="/products" className="mb-2 inline-flex min-h-11 items-center text-brand-700 no-underline">← Sản phẩm</Link>
      <PageHeader
        title={product ? product.name : 'Thêm sản phẩm'}
        subtitle={product && (
          <span className="inline-flex flex-wrap gap-2">
            <Badge tone={product.is_active === false ? 'neutral' : 'success'}>{product.is_active === false ? 'Ngừng bán' : 'Đang bán'}</Badge>
            <Badge tone="brand">{product.is_web_visible === false ? 'Ẩn trên web' : 'Hiện trên web'}</Badge>
          </span>
        )}
        actions={<div className="hidden gap-2 md:flex">{actions}</div>}
      />
      {message && (
        <div
          role={message.tone === 'error' ? 'alert' : 'status'}
          className={`mb-4 rounded-card border p-3 ${message.tone === 'error' ? 'border-red-200 bg-red-50 text-red-800' : 'border-emerald-200 bg-emerald-50 text-emerald-800'}`}
        >
          {message.text}
        </div>
      )}
      <form id="product-form" onSubmit={submit} noValidate>
        <fieldset disabled={!editable || save.isPending} className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0 md:gap-5">
          <Card>
            <CardHeader title="Thông tin chung" />
            <FormGrid cols={3}>
              <TextField label="Mã hàng (SKU)" required value={draft.sku} onChange={(e) => { setSkuTouched(!!product || !!e.target.value); set('sku', e.target.value) }} error={errors.sku} autoComplete="off" hint={product ? undefined : skuTouched ? 'Mã tự nhập. Xóa trống để hệ thống gợi ý lại từ tên.' : 'Tự gợi ý từ tên sản phẩm, không trùng mã đang có; có thể sửa'} />
              <TextField label="Tên sản phẩm" required full value={draft.name} onChange={(e) => set('name', e.target.value)} error={errors.name} />
              <SelectField label="Thương hiệu" value={draft.brandId} onChange={(e) => set('brandId', e.target.value)} error={errors.brand_id}>
                <option value="">— Chưa chọn —</option>
                {refs.brands.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
              </SelectField>
              <SelectField label="Nhóm hàng" value={draft.categoryId} onChange={(e) => set('categoryId', e.target.value)} error={errors.category_id}>
                <option value="">— Chưa chọn —</option>
                {refs.categories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
              </SelectField>
              <TextField label="Size / quy cách" value={draft.sizeLabel} onChange={(e) => set('sizeLabel', e.target.value)} placeholder="800g, M58…" />
              <TextField
                label="Đơn vị gốc (tồn kho)"
                required
                value={draft.baseUnitName}
                onChange={(e) => set('baseUnitName', e.target.value)}
                error={errors.base_unit_name}
                placeholder="Lon, Bịch…"
              />
              <TextField
                label="Tồn tối thiểu"
                inputMode="numeric"
                value={draft.minStock}
                onChange={(e) => set('minStock', e.target.value.replace(/\D/g, ''))}
                error={errors.min_stock}
                hint={draft.baseUnitName ? `Tính theo ${draft.baseUnitName}` : undefined}
              />
              <SelectField
                label="Theo dõi HSD"
                value={draft.trackExpiry ? '1' : '0'}
                onChange={(e) => set('trackExpiry', e.target.value === '1')}
              >
                <option value="1">Có: bắt buộc nhập lô/HSD khi nhập hàng</option>
                <option value="0">Không</option>
              </SelectField>
            </FormGrid>
            <fieldset className="m-0 mt-4 min-w-0 border-0 p-0">
              <legend className="mb-1 text-sm font-medium text-ink-2">Độ tuổi của bé</legend>
              <div className="flex flex-wrap gap-x-5">
                {AGE_OPTIONS.map((o) => (
                  <Check key={o.value} label={o.label} checked={draft.ageRanges.includes(o.value)} onChange={(v) => set('ageRanges', toggle(draft.ageRanges, o.value, v))} />
                ))}
              </div>
            </fieldset>
          </Card>

          <UnitsEditor units={draft.units} baseUnitName={draft.baseUnitName} errors={errors} onChange={(u) => set('units', u)} />
          <ImagesSection existing={product?.images ?? []} files={files} onFiles={setFiles} />
          {product?.id && (
            <BatchesSection
              productId={product.id}
              units={(product.units ?? []).map((u) => ({ name: u.name ?? '', factor: u.factor ?? 1 }))}
            />
          )}
          <div className="flex gap-2 md:hidden">
            <div className="flex w-full gap-2 [&>*]:flex-1">{actions}</div>
          </div>
        </fieldset>
      </form>
      <div className="mt-4 md:mt-5"><LabelPicker product={product} /></div>
      {product?.id && <div className="mt-4 md:mt-5"><ProductGiftFlags key={`${product.id}-${String((product as { promo_excluded?: boolean }).promo_excluded)}-${String((product as { is_gift_only?: boolean }).is_gift_only)}`} product={product} editable={editable} /></div>}
    </>
  )
}

/** Form SP: /products/new (tạo) và /products/:id (xem; sửa nếu OWNER). */
export function ProductFormPage() {
  const { id } = useParams()
  const location = useLocation()
  const notice = (location.state as { notice?: string } | null)?.notice
  const pid = id ? Number(id) : undefined
  const q = useQuery({
    queryKey: ['product', pid],
    enabled: pid !== undefined,
    queryFn: () => unwrap(api.GET('/products/{id}', { params: { path: { id: pid! } } })),
  })
  if (pid === undefined) return <ProductForm key="new" />
  if (q.isLoading) return <Spinner />
  if (q.error || !q.data) return <ErrorState error={q.error ?? new Error('Không tìm thấy sản phẩm')} onRetry={() => void q.refetch()} />
  return <ProductForm key={q.data.id} product={q.data} notice={notice} />
}
