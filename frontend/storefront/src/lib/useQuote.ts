import { useEffect, useState } from 'react'
import type { CartQuote } from '@symai/api'
import { quoteCart } from './api'
import { QUOTE_DEBOUNCE_MS, emptyQuote, quoteItems, quoteKey } from './gifts'

/**
 * Gọi POST /store/cart/quote (debounce) mỗi khi giỏ đổi. Lỗi/mạng chậm → giữ kết quả cũ, không chặn đặt hàng
 * (server tự tính lại quà khi tạo đơn). Kết quả của yêu cầu cũ bị bỏ (AbortController).
 */
export function useQuote(lines: { unit_id: number; qty: number }[], enabled = true) {
  const key = quoteKey(lines)
  const [res, setRes] = useState<{ key: string; quote: CartQuote } | null>(null)
  const [failedKey, setFailedKey] = useState<string | null>(null)

  useEffect(() => {
    if (!enabled || !key) return
    const ctl = new AbortController()
    const t = setTimeout(async () => {
      try {
        const quote = await quoteCart(quoteItems(lines), ctl.signal)
        if (!ctl.signal.aborted) setRes({ key, quote })
      } catch {
        if (!ctl.signal.aborted) setFailedKey(key)
      }
    }, QUOTE_DEBOUNCE_MS)
    return () => {
      clearTimeout(t)
      ctl.abort()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, enabled])

  return {
    quote: key && enabled ? (res?.quote ?? emptyQuote) : emptyQuote,
    loading: enabled && key !== '' && res?.key !== key && failedKey !== key,
    failed: key !== '' && failedKey === key,
  }
}
