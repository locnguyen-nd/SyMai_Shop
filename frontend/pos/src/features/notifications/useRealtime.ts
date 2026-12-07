import { useEffect } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { env } from '../../lib/env'
import { orderKeys } from '../orders/api'
import { ORDER_EVENTS, reconnectDelay, toBellItem } from './logic'
import { useBell } from './store'

const EVENT_NAMES = [...ORDER_EVENTS, 'stock.alert', 'notification.test'] as const

/**
 * Kênh SSE của POS/Admin: POST /events/ticket (bearer) → EventSource /events/stream?ticket= (ticket sống 60s, dùng 1 lần mở).
 * Mất kết nối → xin ticket mới rồi mở lại (backoff 3s…60s), gửi last_event_id để BE phát lại tin bỏ lỡ (5 phút).
 * Mock không có SSE thật nên chỉ chạy khi có backend (hoặc khi mock phục vụ /events/stream).
 */
export function useRealtime(enabled: boolean) {
  const qc = useQueryClient()
  useEffect(() => {
    if (!enabled || typeof EventSource === 'undefined') return
    let es: EventSource | null = null
    let timer: ReturnType<typeof setTimeout> | undefined
    let stopped = false
    let attempt = 0
    let lastId = ''
    const { add, setConnected } = useBell.getState()

    const open = async () => {
      try {
        const { ticket } = await unwrap(api.POST('/events/ticket'))
        if (stopped) return
        const qs = new URLSearchParams({ ticket })
        if (lastId) qs.set('last_event_id', lastId)
        es = new EventSource(`${env.apiBase}/events/stream?${qs}`)
        es.onopen = () => {
          attempt = 0
          setConnected(true)
        }
        es.onerror = () => {
          es?.close()
          es = null
          setConnected(false)
          retry()
        }
        for (const name of EVENT_NAMES) {
          es.addEventListener(name, (ev) => {
            const m = ev as MessageEvent<string>
            if (m.lastEventId) lastId = m.lastEventId
            const item = toBellItem(name, m.data, m.lastEventId, Date.now())
            if (item) add(item)
            if ((ORDER_EVENTS as readonly string[]).includes(name)) {
              void qc.invalidateQueries({ queryKey: orderKeys.all })
              void qc.invalidateQueries({ queryKey: ['order'] })
            }
          })
        }
      } catch {
        retry()
      }
    }
    const retry = () => {
      if (stopped) return
      timer = setTimeout(() => void open(), reconnectDelay(attempt++))
    }
    void open()
    return () => {
      stopped = true
      clearTimeout(timer)
      es?.close()
      setConnected(false)
    }
  }, [enabled, qc])
}
