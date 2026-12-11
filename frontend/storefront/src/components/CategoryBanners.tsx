import { useEffect, useState } from 'react'
import type { CategoryBanner } from '../lib/categoryBanners'

/** Banner đầu trang danh mục: 1 khung full-width, nhiều banner thì tự xoay 5s + chấm chọn. Ảnh giữ nguyên tỉ lệ (không cắt chữ). */
export function CategoryBanners({ banners }: { banners: CategoryBanner[] }) {
  const [i, setI] = useState(0)
  const n = banners.length
  useEffect(() => setI(0), [n])
  useEffect(() => {
    if (n < 2 || matchMedia('(prefers-reduced-motion: reduce)').matches) return
    const t = setInterval(() => setI((v) => (v + 1) % n), 5000)
    return () => clearInterval(t)
  }, [n])
  if (n === 0) return null
  const b = banners[Math.min(i, n - 1)]
  return (
    <section aria-label="Chương trình theo danh mục" className="relative overflow-hidden rounded-2xl bg-brand-50" data-testid="category-banners">
      <a href={b.link_url || '/danh-muc'} className="block no-underline" aria-label={b.title}>
        <img src={b.image_url ?? undefined} alt={b.title ?? ''} width={1200} height={400} decoding="async" className="block h-auto w-full" />
      </a>
      {n > 1 && (
        <div className="absolute inset-x-0 bottom-0 flex justify-center">
          {banners.map((_, k) => (
            <button key={k} type="button" aria-label={`Banner ${k + 1}`} aria-current={k === i} onClick={() => setI(k)} className="flex h-11 w-6 items-center justify-center border-0 bg-transparent p-0">
              <i className={`h-2 rounded-full transition-all ${k === i ? 'w-5 bg-white' : 'w-2 bg-white/60'}`} />
            </button>
          ))}
        </div>
      )}
    </section>
  )
}
