import { useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { formatDate, formatVND } from '../../lib/format'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { Badge, Card, CardHeader } from '../../components/Card'
import { DataTable, type Column } from '../../components/DataTable'
import { formatBreakdown } from './units'
import { Button } from '../../components/Button'
import { AdjustBatchDialog } from './AdjustBatchDialog'

type Batch = Schemas['Batch']

function Thumb({ url, label }: { url: string; label: string }) {
  const [broken, setBroken] = useState(false)
  return (
    <div className="grid size-24 place-items-center overflow-hidden rounded-lg border border-line bg-line-soft text-center text-sm text-muted">
      {broken ? <span className="px-1">{label}</span> : <img src={url} alt={label} className="size-full object-cover" onError={() => setBroken(true)} />}
    </div>
  )
}

/** Ảnh: chọn nhiều file; việc resize + upload chạy khi bấm Lưu (ProductFormPage). */
export function ImagesSection({
  existing,
  files,
  onFiles,
  error,
}: {
  existing: { url?: string; w?: number }[]
  files: File[]
  onFiles: (f: File[]) => void
  error?: string
}) {
  const input = useRef<HTMLInputElement>(null)
  const thumbs = existing.filter((i) => i.w === 400 || !existing.some((x) => x.w === 400))

  return (
    <Card>
      <CardHeader title="Ảnh sản phẩm">
        <button
          type="button"
          onClick={() => input.current?.click()}
          className="min-h-11 rounded-[10px] border border-line bg-white px-4 font-semibold text-ink-2 hover:bg-brand-50"
        >
          + Chọn ảnh
        </button>
        <input
          ref={input}
          type="file"
          accept="image/*"
          multiple
          aria-label="Chọn ảnh sản phẩm"
          className="sr-only"
          tabIndex={-1}
          onChange={(e) => {
            const picked = Array.from(e.target.files ?? [])
            if (picked.length) onFiles([...files, ...picked])
            e.target.value = ''
          }}
        />
      </CardHeader>
      <p className="mt-0 mb-3 text-sm text-muted">Ảnh được thu nhỏ sang WebP 400 và 1200 px trên máy bạn rồi mới tải lên khi bấm Lưu.</p>
      <ul className="m-0 flex list-none flex-wrap gap-3 p-0" aria-label="Ảnh sản phẩm">
        {thumbs.map((im, i) => <li key={im.url ?? i}><Thumb url={im.url ?? ''} label="Ảnh đã tải" /></li>)}
        {files.map((f, i) => (
          <li key={`${f.name}-${i}`} className="inline-flex min-h-11 items-center gap-1 rounded-lg bg-line-soft pl-3 text-sm">
            <span className="max-w-48 truncate">{f.name}</span>
            <span className="text-muted">chờ tải lên</span>
            <button
              type="button"
              aria-label={`Bỏ ảnh ${f.name}`}
              onClick={() => onFiles(files.filter((_, j) => j !== i))}
              className="grid min-h-11 min-w-11 place-items-center text-base text-red-700"
            >
              ×
            </button>
          </li>
        ))}
        {thumbs.length === 0 && files.length === 0 && <li className="text-muted">Chưa có ảnh</li>}
      </ul>
      {error && <p role="alert" className="mt-2 mb-0 text-sm text-red-700">{error}</p>}
    </Card>
  )
}

/** Tồn theo lô, FEFO (HSD gần nhất trước), chỉ đọc. Giá nhập chỉ hiện với OWNER. */
export function BatchesSection({ productId, units }: { productId: number; units: { name: string; factor: number }[] }) {
  const user = useAuth((s) => s.user)
  const showCost = can(user, 'viewCost')
  const [adjusting, setAdjusting] = useState<Batch | null>(null)
  const q = useQuery({
    queryKey: ['inventory', 'batches', productId],
    queryFn: async () => unwrap(api.GET('/inventory/batches', { params: { query: { product_id: productId } } })),
  })
  const rows = [...(q.data?.items ?? [])].sort((a, b) => (a.expiry_date ?? '9999').localeCompare(b.expiry_date ?? '9999'))
  const cols: Column<Batch>[] = [
    { key: 'code', header: 'Số lô', cell: (b) => b.batch_code, card: 'title' },
    { key: 'exp', header: 'HSD', cell: (b) => formatDate(b.expiry_date), card: 'subtitle' },
    {
      key: 'qty',
      header: 'Tồn',
      align: 'right',
      card: 'aside',
      cell: (b) => (
        <span>
          <b>{b.qty_on_hand}</b>
          <span className="text-muted"> · {formatBreakdown(b.qty_on_hand ?? 0, units)}</span>
        </span>
      ),
    },
    ...(showCost
      ? [{ key: 'cost', header: 'Giá nhập', align: 'right' as const, cell: (b: Batch) => (b.unit_cost == null ? '—' : `${formatVND(b.unit_cost)}đ`) }]
      : []),
    { key: 'st', header: 'Trạng thái', cell: (b) => (b.is_blocked ? <Badge tone="danger">Đã chặn</Badge> : <Badge tone="success">Bán được</Badge>) },
  ]
  return (
    <Card>
      <CardHeader title="Tồn theo lô (FEFO: xuất từ trên xuống)" />
      <DataTable
        label="Tồn theo lô"
        rows={q.data ? rows : undefined}
        columns={cols}
        rowKey={(b) => b.id ?? b.batch_code ?? ''}
        loading={q.isLoading}
        error={q.error}
        onRetry={() => void q.refetch()}
        empty="Chưa có lô nào"
        actions={can(user, 'productsEdit') ? (b) => <Button variant="ghost" onClick={() => setAdjusting(b)}>Điều chỉnh</Button> : undefined}
      />
      {adjusting && <AdjustBatchDialog batch={adjusting} onClose={() => setAdjusting(null)} />}
    </Card>
  )
}
