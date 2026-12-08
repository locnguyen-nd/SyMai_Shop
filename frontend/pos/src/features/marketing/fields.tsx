import { useQuery } from '@tanstack/react-query'
import { TextField } from '../../components/Field'
import { call } from '../admin/http'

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

/** Khóa ảnh R2 (image_key/cover_key). Chưa có API upload ảnh chung nên nhập khóa đã có (vd. từ bảng media) — xem trước bằng URL backend trả về. */
export function ImageKeyField({ label, value, previewUrl, onChange, required }: { label: string; value: string | null | undefined; previewUrl?: string | null; onChange: (v: string) => void; required?: boolean }) {
  return (
    <div className="flex flex-col gap-2 sm:col-span-full">
      <TextField label={label} required={required} value={value ?? ''} onChange={(e) => onChange(e.target.value.trim())} placeholder="banners/ten-anh.webp" hint="Khóa tệp trên R2 (chưa có API tải ảnh lên cho banner/bài viết)" />
      {previewUrl && <img src={previewUrl} alt="" className="max-h-24 w-auto self-start rounded-lg border border-line" />}
    </div>
  )
}
