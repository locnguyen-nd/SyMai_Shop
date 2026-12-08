import { useEffect, useRef, useState } from 'react'
import { createGiftApi, type CartQuote } from '@symai/api'
import { api } from '../../lib/api'
import { quoteKeyOf, quoteLinesOf } from './giftLogic'

const giftApi = createGiftApi(api)
const EMPTY: CartQuote = { lines: [], gifts: [], hints: [], warnings: [], subtotal: 0, discount_amount: 0, total: 0 }
const DEBOUNCE_MS = 200

/**
 * POST /pos/quote mỗi khi giỏ đổi (debounce 200ms): quà, gợi ý, cảnh báo hết quà.
 * Lỗi → giữ kết quả cũ (checkout vẫn đúng vì server tự tính lại quà); `failed` để hiện nhắc nhẹ.
 */
export function usePosQuote(lines: { unit_id: number; qty: number }[]) {
  const key = quoteKeyOf(lines)
  const [quote, setQuote] = useState<CartQuote>(EMPTY)
  const [loading, setLoading] = useState(false)
  const [failed, setFailed] = useState(false)
  const latest = useRef(key)
  latest.current = key

  useEffect(() => {
    if (!key) {
      setQuote(EMPTY)
      setLoading(false)
      return
    }
    const ctl = new AbortController()
    setLoading(true)
    const t = setTimeout(async () => {
      try {
        const q = await giftApi.posQuote(quoteLinesOf(lines), ctl.signal)
        if (latest.current === key) {
          setQuote(q)
          setFailed(false)
        }
      } catch {
        if (!ctl.signal.aborted) setFailed(true)
      } finally {
        if (!ctl.signal.aborted) setLoading(false)
      }
    }, DEBOUNCE_MS)
    return () => {
      clearTimeout(t)
      ctl.abort()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])

  return { quote, loading, failed }
}
