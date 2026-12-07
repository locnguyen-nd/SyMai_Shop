import { useStore } from '@nanostores/react'
import { useEffect, useState } from 'react'
import { cart } from './cart'

/** Hook: `ready` = đã hydrate ở client (tránh lệch HTML SSG, nơi giỏ luôn rỗng). */
export function useCart() {
  const lines = useStore(cart)
  const [ready, setReady] = useState(false)
  useEffect(() => setReady(true), [])
  return { lines: ready ? lines : [], ready }
}
