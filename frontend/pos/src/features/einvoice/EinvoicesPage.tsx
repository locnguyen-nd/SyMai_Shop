import { useDeferredValue, useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatDateTime, formatVND } from '../../lib/format'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { SelectField, TextField } from '../../components/Field'
import { Notice } from '../admin/ui'
import { KIND_LABEL, STATUS_LABEL, STATUS_TONE, einvoiceKeys, type Einvoice } from './api'

const STATUSES = ['PENDING', 'SUBMITTED', 'ISSUED', 'FAILED', 'NEEDS_ACTION', 'CANCELLED', 'SKIPPED'] as const

/** /einvoices (OWNER): danh sách hóa đơn điện tử, lọc, thử lại; thay thế ở chi tiết đơn. */
export function EinvoicesPage() {
  const qc = useQueryClient()
  const [status, setStatus] = useState<string>('')
  const [text, setText] = useState('')
  const dq = useDeferredValue(text.trim())
  const list = useQuery({
    queryKey: [...einvoiceKeys.list, status, dq],
    refetchInterval: 15_000,
    queryFn: () => unwrap(api.GET('/einvoices', { params: { query: { ...(status ? { status: status as (typeof STATUSES)[number] } : {}), ...(dq ? { q: dq } : {}), limit: 100 } } })),
  })
  const report = useQuery({ queryKey: einvoiceKeys.report, queryFn: () => unwrap(api.GET('/reports/einvoice')), refetchInterval: 60_000 })
  const retry = useMutation({
    mutationFn: (id: number) => unwrap(api.POST('/einvoices/{id}/retry', { params: { path: { id } } })),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: einvoiceKeys.list }); void qc.invalidateQueries({ queryKey: einvoiceKeys.report }) },
  })
  const needs = (report.data?.by_status?.NEEDS_ACTION ?? 0) + (report.data?.by_status?.FAILED ?? 0)
  const quota = report.data?.quota_remaining
  const cols: Column<Einvoice>[] = [
    { key: 'no', header: 'Số HĐ', card: 'title', cell: (r) => (r.invoice_no ? `${r.series ?? ''} ${r.invoice_no}` : <span className="text-muted">—</span>) },
    { key: 'order', header: 'Đơn', card: 'subtitle', cell: (r) => <Link to={`/orders/${r.order_id}`} className="font-semibold text-brand-700">{r.order_code}</Link> },
    { key: 'kind', header: 'Loại', cell: (r) => KIND_LABEL[r.kind ?? ''] ?? r.kind },
    { key: 'buyer', header: 'Người mua', cell: (r) => (r.buyer?.name || 'Bán cho người tiêu dùng') + (r.buyer?.tax_code ? ` · ${r.buyer.tax_code}` : '') },
    { key: 'total', header: 'Tổng tiền', align: 'right', cell: (r) => formatVND(r.total_amount, true) },
    { key: 'status', header: 'Trạng thái', card: 'aside', cell: (r) => <Badge tone={STATUS_TONE[r.status ?? ''] ?? 'neutral'}>{STATUS_LABEL[r.status ?? ''] ?? r.status}</Badge> },
    { key: 'err', header: 'Lỗi', cell: (r) => (r.last_error ? <span className="text-sm text-red-800">{r.last_error}</span> : null) },
    { key: 'at', header: 'Thời gian', cell: (r) => formatDateTime(r.issued_at ?? r.created_at) },
  ]
  return (
    <div>
      <PageHeader title="Hóa đơn điện tử" subtitle={quota != null ? `Còn ${quota} hóa đơn trong gói${quota < 100 ? ' — sắp hết, cần mua thêm' : ''}` : undefined} />
      {needs > 0 && <div className="mb-3"><Notice tone="error">{needs} hóa đơn cần xử lý (lỗi hoặc chờ sửa thông tin). Lọc "Cần xử lý" rồi bấm Thử lại sau khi sửa.</Notice></div>}
      <Card>
        <div className="mb-3 grid gap-3 sm:grid-cols-2">
          <SelectField label="Trạng thái" value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="">Tất cả</option>
            {STATUSES.map((s) => <option key={s} value={s}>{STATUS_LABEL[s]}</option>)}
          </SelectField>
          <TextField label="Tìm" placeholder="Mã đơn / số hóa đơn" value={text} onChange={(e) => setText(e.target.value)} />
        </div>
        <DataTable
          label="Hóa đơn điện tử"
          rows={list.data?.items}
          columns={cols}
          rowKey={(r) => r.id ?? 0}
          loading={list.isLoading}
          error={list.error}
          onRetry={() => void list.refetch()}
          empty="Chưa có hóa đơn"
          actions={(r) => (
            <>
              {(r.status === 'FAILED' || r.status === 'NEEDS_ACTION') && <Button variant="secondary" loading={retry.isPending && retry.variables === r.id} onClick={() => retry.mutate(r.id!)}>Thử lại</Button>}
              {r.pdf_url && <a className="inline-flex min-h-11 items-center px-2 font-semibold text-brand-700" href={r.pdf_url} target="_blank" rel="noreferrer">PDF</a>}
              {r.status === 'ISSUED' && <Link to={`/orders/${r.order_id}`} className="inline-flex min-h-11 items-center px-2 font-semibold text-brand-700">Thay thế</Link>}
            </>
          )}
        />
        {retry.error && <div className="mt-3"><Notice tone="error">{retry.error instanceof Error ? retry.error.message : 'Không thử lại được'}</Notice></div>}
      </Card>
    </div>
  )
}
