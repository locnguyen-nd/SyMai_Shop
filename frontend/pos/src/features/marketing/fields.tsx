import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { TextField } from '../../components/Field'
import { call, errMsg } from '../admin/http'
import { resizeToWebp } from '../products/image'

export interface UnitOption {
  unit_id: number
  product_id: number
  product_name: string
  unit_name: string
  price: number
}

/** Danh sách "Sản phẩm · đơn vị" để chọn khi tạo KM/flash sale. */
export function useUnitOptions() {
  return useQuery({
    queryKey: ['admin', 'unit-options'],
    staleTime: 60_000,
    queryFn: async () => {
      const r = await call<{ items: { id: number; name: string; units?: { id: number; name: string; price: number }[] }[] }>('GET', '/products?limit=200')
      return r.items.flatMap((p) => (p.units ?? []).map((u): UnitOption => ({ unit_id: u.id, product_id: p.id, product_name: p.name, unit_name: u.name, price: u.price })))
    },
  })
}

export function readAsDataUrl(file: File): Promise<string> {
  return new Promise((res, rej) => {
    const r = new FileReader()
    r.onload = () => res(String(r.result))
    r.onerror = () => rej(r.error)
    r.readAsDataURL(file)
  })
}

/** URL ảnh hoặc chọn file (mock: đọc thành data URL; bản thật upload qua presigned R2 như ảnh sản phẩm). */
export function ImageField({ label, value, onChange, required }: { label: string; value: string | null | undefined; onChange: (v: string) => void; required?: boolean }) {
  return (
    <div className="flex flex-col gap-2 sm:col-span-full">
      <TextField label={label} required={required} inputMode="url" value={value ?? ''} onChange={(e) => onChange(e.target.value)} placeholder="https://… hoặc chọn ảnh bên dưới" />
      <input
        type="file"
        accept="image/png,image/jpeg,image/webp"
        aria-label={`${label} — chọn tệp`}
        className="min-h-11 text-sm file:mr-3 file:min-h-11 file:rounded-[10px] file:border file:border-line file:bg-white file:px-4"
        onChange={async (e) => {
          const f = e.target.files?.[0]
          if (f) onChange(await readAsDataUrl(f))
        }}
      />
      {value && /^(https?:|data:image\/)/.test(value) && <img src={value} alt="" className="max-h-24 w-auto self-start rounded-lg border border-line" />}
    </div>
  )
}

/** Presigned PUT cho ảnh banner/bài viết (openapi 0.7.2: POST /admin/uploads/presign). Ảnh được thu nhỏ về WebP cạnh dài ≤ 1600 trước khi tải. */
async function uploadMarketingImage(file: File, purpose: 'banner' | 'post'): Promise<string> {
  const blob = await resizeToWebp(file, 1600)
  const p = await call<{ key: string; put_url: string; content_type?: string }>('POST', '/admin/uploads/presign', { body: { purpose, content_type: 'image/webp', size: blob.size } })
  const res = await fetch(p.put_url, { method: 'PUT', headers: { 'Content-Type': 'image/webp' }, body: blob })
  if (!res.ok) throw new Error(`Tải ảnh lên thất bại (${res.status})`)
  return p.key
}

/** Khóa ảnh R2 (image_key/cover_key): chọn ảnh để tải lên, hoặc dán khóa đã có. */
export function ImageKeyField({ label, value, previewUrl, onChange, required, purpose }: { label: string; value: string | null | undefined; previewUrl?: string | null; onChange: (v: string) => void; required?: boolean; purpose: 'banner' | 'post' }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()
  const [local, setLocal] = useState<string>()
  const pick = async (file: File | undefined) => {
    if (!file) return
    setBusy(true)
    setError(undefined)
    try {
      const key = await uploadMarketingImage(file, purpose)
      setLocal(URL.createObjectURL(file))
      onChange(key)
    } catch (e) {
      setError(errMsg(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="flex flex-col gap-2 sm:col-span-full">
      <TextField label={label} required={required} value={value ?? ''} onChange={(e) => onChange(e.target.value.trim())} placeholder={purpose === 'banner' ? 'banners/ten-anh.webp' : 'posts/ten-anh.webp'} hint="Chọn ảnh bên dưới để tự tải lên, hoặc dán khóa R2 đã có" />
      <label className="inline-flex min-h-11 w-fit cursor-pointer items-center rounded-[10px] border border-line bg-white px-4 font-semibold text-ink-2 hover:bg-brand-50">
        {busy ? 'Đang tải ảnh…' : 'Chọn ảnh tải lên'}
        <input type="file" accept="image/*" className="sr-only" disabled={busy} onChange={(e) => { void pick(e.target.files?.[0]); e.target.value = '' }} />
      </label>
      {error && <p role="alert" className="m-0 text-sm text-red-700">{error}</p>}
      {(local ?? previewUrl) && <img src={local ?? previewUrl ?? ''} alt="" className="max-h-24 w-auto self-start rounded-lg border border-line" />}
    </div>
  )
}
