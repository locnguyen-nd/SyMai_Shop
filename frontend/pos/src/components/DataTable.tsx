import type { Key, ReactNode } from 'react'
import { useMinWidth } from '../lib/useMediaQuery'
import { cx } from './cx'
import { EmptyState, ErrorState, Spinner } from './Card'

export interface Column<T> {
  key: string
  header: ReactNode
  cell: (row: T) => ReactNode
  align?: 'left' | 'right' | 'center'
  /**
   * Vai trò của cột trên dạng thẻ (< md):
   * - `title`: dòng tiêu đề đậm của thẻ (thường là tên)
   * - `subtitle`: dòng phụ dưới tiêu đề
   * - `aside`: góc phải tiêu đề (badge, số tiền)
   * - `field` (mặc định): dòng "Nhãn: giá trị"
   * - `hidden`: ẩn trên thẻ
   */
  card?: 'title' | 'subtitle' | 'aside' | 'field' | 'hidden'
  /** Ẩn cột ở dạng bảng (vd. cột chỉ dành cho thẻ). */
  tableHidden?: boolean
  className?: string
}

export interface DataTableProps<T> {
  rows: T[] | undefined
  columns: Column<T>[]
  rowKey: (row: T) => Key
  /** Tên bảng cho trình đọc màn hình. */
  label: string
  actions?: (row: T) => ReactNode
  onRowClick?: (row: T) => void
  loading?: boolean
  error?: unknown
  onRetry?: () => void
  empty?: ReactNode
  /** Chọn nhiều dòng (hộp kiểm ở cột đầu / góc thẻ). */
  selection?: {
    selected: ReadonlySet<Key>
    onToggle: (row: T) => void
    onToggleAll: () => void
    /** Tên đọc màn hình cho hộp kiểm của dòng. */
    rowLabel: (row: T) => string
  }
  /** Ép dạng hiển thị (test/story); mặc định tự theo viewport. */
  mode?: 'auto' | 'table' | 'cards'
}

const ALIGN = { left: 'text-left', right: 'text-right', center: 'text-center' } as const

/**
 * Bảng dữ liệu responsive (M-03):
 * ≥ md: bảng đầy đủ, cuộn ngang trong khung khi rộng; < md: danh sách thẻ (cột chính + hành động).
 */
export function DataTable<T>(props: DataTableProps<T>) {
  const { rows, loading, error, onRetry, empty = 'Không có dữ liệu', mode = 'auto' } = props
  const isMd = useMinWidth('md')
  const asTable = mode === 'table' || (mode === 'auto' && isMd)

  if (loading && !rows) return <Spinner />
  if (error && !rows) return <ErrorState error={error} onRetry={onRetry} />
  if (!rows || rows.length === 0) return <EmptyState>{empty}</EmptyState>

  return asTable ? <TableView {...props} rows={rows} /> : <CardList {...props} rows={rows} />
}

function TableView<T>({ rows, columns, rowKey, label, actions, onRowClick, selection }: DataTableProps<T> & { rows: T[] }) {
  const cols = columns.filter((c) => !c.tableHidden)
  return (
    <div className="-mx-4 overflow-x-auto md:mx-0" data-testid="datatable-table">
      <table className="w-full min-w-[640px] border-collapse text-[15px]" aria-label={label}>
        <thead>
          <tr className="border-b border-line bg-surface/60 text-sm text-muted">
            {selection && (
              <th scope="col" className="w-16 px-1 py-1">
                <input type="checkbox" aria-label="Chọn tất cả" className="m-3 size-5 accent-brand-700" checked={rows.every((r) => selection.selected.has(rowKey(r)))} onChange={selection.onToggleAll} />
              </th>
            )}
            {cols.map((c) => (
              <th key={c.key} scope="col" className={cx('px-3 py-2.5 font-medium', ALIGN[c.align ?? 'left'], c.className)}>
                {c.header}
              </th>
            ))}
            {actions && <th scope="col" className="px-3 py-2.5 text-right font-medium"><span className="sr-only">Thao tác</span></th>}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr
              key={rowKey(row)}
              onClick={onRowClick ? () => onRowClick(row) : undefined}
              className={cx('border-b border-line-soft last:border-0', onRowClick && 'cursor-pointer hover:bg-brand-50/60')}
            >
              {selection && (
                <td className="w-16 px-1 py-1" onClick={(e) => e.stopPropagation()}>
                  <input type="checkbox" aria-label={selection.rowLabel(row)} className="m-3 size-5 accent-brand-700" checked={selection.selected.has(rowKey(row))} onChange={() => selection.onToggle(row)} />
                </td>
              )}
              {cols.map((c) => (
                <td key={c.key} className={cx('px-3 py-2.5 align-middle', ALIGN[c.align ?? 'left'], c.className)}>
                  {c.cell(row)}
                </td>
              ))}
              {actions && (
                <td className="px-3 py-1.5 text-right" onClick={(e) => e.stopPropagation()}>
                  <div className="inline-flex gap-2">{actions(row)}</div>
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function CardList<T>({ rows, columns, rowKey, label, actions, onRowClick, selection }: DataTableProps<T> & { rows: T[] }) {
  const title = columns.filter((c) => c.card === 'title')
  const subtitle = columns.filter((c) => c.card === 'subtitle')
  const aside = columns.filter((c) => c.card === 'aside')
  const fields = columns.filter((c) => !c.card || c.card === 'field')
  return (
    <ul aria-label={label} className="m-0 flex list-none flex-col gap-2 p-0" data-testid="datatable-cards">
      {rows.map((row) => {
        const body = (
          <>
            <div className="flex items-start gap-2">
              <div className="flex min-w-0 flex-1 flex-col">
                {title.map((c) => (
                  <span key={c.key} className="font-semibold">{c.cell(row)}</span>
                ))}
                {subtitle.map((c) => (
                  <span key={c.key} className="text-sm text-muted">{c.cell(row)}</span>
                ))}
              </div>
              {aside.map((c) => (
                <span key={c.key} className="shrink-0 text-right">{c.cell(row)}</span>
              ))}
            </div>
            {fields.length > 0 && (
              <dl className="m-0 mt-2 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-sm">
                {fields.map((c) => (
                  <div key={c.key} className="contents">
                    <dt className="text-muted">{c.header}</dt>
                    <dd className="m-0 text-right">{c.cell(row)}</dd>
                  </div>
                ))}
              </dl>
            )}
          </>
        )
        return (
          <li key={rowKey(row)} className={cx('relative rounded-card border border-line bg-white', selection && "pr-11")}>
            {selection && (
              <label className="absolute right-0 top-0 z-10 grid size-11 place-items-center">
                <input type="checkbox" aria-label={selection.rowLabel(row)} className="m-3 size-5 accent-brand-700" checked={selection.selected.has(rowKey(row))} onChange={() => selection.onToggle(row)} />
              </label>
            )}
            {onRowClick ? (
              <button type="button" onClick={() => onRowClick(row)} className="block min-h-11 w-full p-3 text-left">
                {body}
              </button>
            ) : (
              <div className="p-3">{body}</div>
            )}
            {actions && <div className="flex flex-wrap justify-end gap-2 border-t border-line-soft px-3 py-2">{actions(row)}</div>}
          </li>
        )
      })}
    </ul>
  )
}
