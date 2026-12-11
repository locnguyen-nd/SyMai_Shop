import { PAGE_SIZES, type Pager } from '../lib/usePager'
import { Button } from './Button'

export interface PaginationProps {
  pager: Pager
  /** Số dòng của trang đang hiển thị. */
  count: number
  /** next_cursor của trang đang hiển thị (null/undefined = hết). */
  nextCursor?: string | null
  /** Tổng số dòng nếu API trả. */
  total?: number
  loading?: boolean
  sizes?: readonly number[]
}

/** Thanh phân trang dùng chung: Trước / Sau, chọn số dòng, tổng nếu có. Ẩn khi chỉ có 1 trang ngắn. */
export function Pagination({ pager, count, nextCursor, total, loading, sizes = PAGE_SIZES }: PaginationProps) {
  const hasNext = !!nextCursor
  if (!pager.hasPrev && !hasNext && count <= Math.min(...sizes)) return null
  const start = (pager.page - 1) * pager.limit + 1
  const range = count > 0 ? `${start}–${start + count - 1}` : '0'
  return (
    <nav aria-label="Phân trang" className="mt-3 flex flex-wrap items-center justify-between gap-3 text-sm">
      <span className="text-muted" aria-live="polite">
        {total != null ? `Hiển thị ${range} / ${total}` : `Dòng ${range} · Trang ${pager.page}`}
      </span>
      <div className="flex items-center gap-2">
        <label className="flex items-center gap-2 text-muted">
          Số dòng
          <select
            aria-label="Số dòng mỗi trang"
            value={pager.limit}
            onChange={(e) => pager.setLimit(Number(e.target.value))}
            className="min-h-11 rounded-[10px] border border-line bg-white px-2 text-ink"
          >
            {sizes.map((n) => <option key={n} value={n}>{n}</option>)}
          </select>
        </label>
        <Button variant="secondary" disabled={!pager.hasPrev || loading} onClick={pager.prev}>← Trước</Button>
        <Button variant="secondary" disabled={!hasNext || loading} onClick={() => nextCursor && pager.next(nextCursor)}>Sau →</Button>
      </div>
    </nav>
  )
}
