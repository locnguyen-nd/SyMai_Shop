import { useEffect, useRef, useState } from 'react'
import type { CartQuote } from '@symai/api'
import { quoteCart } from './api'
import { QUOTE_DEBOUNCE_MS, emptyQuote, quoteItems, quoteKey } from './gifts'

/**
 * Gọi POST /store/cart/quote (debounce) mỗi khi giỏ đổi. Lỗi/mạng chậm → giữ kết quả cũ, không chặn đặt hàng
 * (server tự tính lại quà khi tạo đơn). Kết quả của yêu cầu cũ bị bỏ (AbortController + so khóa giỏ).
 */
export function useQuote(lines: { unit_id: number; qty: number }[], enabled = true) {
  const key = quoteKey(lines)
  const [quote, setQuote] = useState<CartQuote>(emptyQuote)
  const [loading, setLoading] = useState(false)
  const [failed, setFailed] = useState(false)
  const latest = useRef(key)
  latest.current = key

  useEffect(() => {
    if (!enabled) return
    if (!key) {
      setQuote(emptyQuote)
      setLoading(false)
      return
    }
    const ctl = new AbortController()
    setLoading(true)
    const t = setTimeout(async () => {
      try {
        const q = await quoteCart(quoteItems(lines), ctl.signal)
        if (latest.current === key) {
          setQuote(q)
          setFailed(false)
        }
      } catch {
        if (!ctl.signal.aborted) setFailed(true)
      } finally {
        if (!ctl.signal.aborted) setLoading(false)
      }
    }, QUOTE_DEBOUNCE_MS)
    return () => {
      clearTimeout(t)
      ctl.abort()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, enabled])

  return { quote, loading, failed }
}
