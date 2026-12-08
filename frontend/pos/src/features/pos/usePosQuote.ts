import { useEffect, useState } from 'react'
import { createGiftApi, type CartQuote } from '@symai/api'
import { api } from '../../lib/api'
import { quoteKeyOf, quoteLinesOf } from './giftLogic'

const giftApi = createGiftApi(api)
const EMPTY: CartQuote = { lines: [], gifts: [], hints: [], warnings: [], subtotal: 0, discount_amount: 0, total: 0 }
const DEBOUNCE_MS = 200

/**
 * POST /pos/quote mỗi khi giỏ đổi (debounce 200ms): quà, gợi ý, cảnh báo hết quà.
 * Giữ kết quả cũ trong lúc chờ kết quả mới (đỡ nháy); lỗi → giữ kết quả cũ (checkout vẫn đúng vì server tự tính lại quà).
 */
export function usePosQuote(lines: { unit_id: number; qty: number }[]) {
  const key = quoteKeyOf(lines)
  const [res, setRes] = useState<{ key: string; quote: CartQuote } | null>(null)
  const [failedKey, setFailedKey] = useState<string | null>(null)

  useEffect(() => {
    if (!key) return
    const ctl = new AbortController()
    const t = setTimeout(async () => {
      try {
        const quote = await giftApi.posQuote(quoteLinesOf(lines), ctl.signal)
        if (!ctl.signal.aborted) setRes({ key, quote })
      } catch {
        if (!ctl.signal.aborted) setFailedKey(key)
      }
    }, DEBOUNCE_MS)
    return () => {
      clearTimeout(t)
      ctl.abort()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])

  return {
    quote: key ? (res?.quote ?? EMPTY) : EMPTY,
    loading: key !== '' && res?.key !== key && failedKey !== key,
    failed: key !== '' && failedKey === key,
  }
}
