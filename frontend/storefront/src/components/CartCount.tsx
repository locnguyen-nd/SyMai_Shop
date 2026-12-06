import { cartCount } from '../lib/cart'
import { useStore } from '@nanostores/react'
import { useEffect, useState } from 'react'

/** Huy hiệu số món trong giỏ (island nhỏ dùng ở header + bottom nav). */
export default function CartCount() {
  const n = useStore(cartCount)
  const [ready, setReady] = useState(false)
  useEffect(() => setReady(true), [])
  if (!ready || n === 0) return null
  return (
    <span
      data-testid="cart-count"
      className="absolute right-0.5 top-0.5 min-w-5 rounded-full bg-brand-700 px-1.5 text-center text-[11px] font-semibold leading-5 text-white"
    >
      {n}
    </span>
  )
}
