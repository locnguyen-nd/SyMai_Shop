import { useQuery } from '@tanstack/react-query'
import { env } from '../lib/env'

/** Đường dẫn không bao giờ ẩn được (tránh tự khóa mình khỏi Cài đặt). */
export const ALWAYS_VISIBLE = ['/', '/settings'] as const

export const parseHidden = (raw: string | undefined | null): Set<string> =>
  new Set((raw ?? '').split(',').map((s) => s.trim()).filter(Boolean).map((s) => '/' + s.replace(/^\//, '')))

export const serializeHidden = (paths: Iterable<string>): string => [...paths].filter((p) => !(ALWAYS_VISIBLE as readonly string[]).includes(p)).map((p) => p.replace(/^\//, '')).sort().join(',')

/** Menu OWNER đã tắt (settings.menu_hidden, đọc qua /settings/public để STAFF cũng thấy). Lỗi mạng = không ẩn gì. */
export function useHiddenMenu(): Set<string> {
  const q = useQuery({
    queryKey: ['settings-public-menu'],
    staleTime: 60_000,
    queryFn: async () => {
      try {
        const r = await fetch(`${env.apiBase}/settings/public`, { cache: 'no-cache' }) // bỏ cache HTTP 60s của server để lưu xong thấy ngay
        return r.ok ? ((await r.json()) as { menu_hidden?: string }).menu_hidden ?? '' : ''
      } catch {
        return ''
      }
    },
  })
  return parseHidden(q.data)
}
