import { useStore } from '@nanostores/react'
import { useEffect, useState } from 'react'
import type { Product } from '../lib/types'
import { MAX_COMPARE, compareList, toggleCompare } from '../lib/compare'
import { showToast } from '../lib/toast'

/** Nút "So sánh" (tối đa 3 SP). `variant="icon"` cho góc ảnh card; `"text"` cho trang chi tiết. */
export function CompareToggle({ product, variant = 'icon' }: { product: Product; variant?: 'icon' | 'text' }) {
  const list = useStore(compareList)
  const [ready, setReady] = useState(false)
  useEffect(() => setReady(true), [])
  const on = ready && list.some((x) => x.slug === product.slug)
  const click = () => {
    const r = toggleCompare(product)
    if (r === 'full') showToast(`Chỉ so sánh tối đa ${MAX_COMPARE} sản phẩm. Bỏ bớt một sản phẩm rồi thêm lại.`)
    else if (r === 'added') showToast('Đã thêm vào so sánh')
  }
  if (variant === 'text')
    return (
      <button type="button" aria-pressed={on} onClick={click} className={`chip ${on ? '' : 'bg-white'}`} data-testid="compare-toggle">
        {on ? '✓ Đang so sánh' : '⇄ So sánh'}
      </button>
    )
  return (
    <button
      type="button"
      aria-pressed={on}
      aria-label={on ? `Bỏ ${product.name} khỏi so sánh` : `So sánh ${product.name}`}
      onClick={click}
      data-testid="compare-toggle"
      className={`absolute bottom-1.5 right-1.5 z-10 grid h-11 w-11 place-items-center rounded-full border-0 text-lg shadow ${on ? 'bg-brand-700 text-white' : 'bg-white/90 text-ink-2'}`}
    >
      ⇄
    </button>
  )
}
