import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError } from '@symai/api'
import { call, errMsg } from '../admin/http'
import { formatDateTime, formatVND } from '../../lib/format'
import { Badge, Card, CardHeader, PageHeader, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { TextField } from '../../components/Field'
import { DataTable, type Column } from '../../components/DataTable'
import { listOf } from '../../lib/listOf'

/** Ca làm việc (B-19): mở ca với tiền đầu ca, đếm két theo mệnh giá khi chốt, lịch sử ca. Response chưa có schema trong openapi nên khai kiểu cục bộ. */
export interface Shift {
  id: number
  user_id: number
  opening_cash: number
  closing_cash: number | null
  expected_cash: number
  variance: number | null
  variance_reason: string | null
  opened_at: string
  closed_at: string | null
  note: string | null
}
interface CloseResult extends Shift { diff: number }

export const DENOMINATIONS = [500000, 200000, 100000, 50000, 20000, 10000, 5000, 2000, 1000] as const
export const countTotal = (cc: Record<string, number>) => Object.entries(cc).reduce((s, [d, n]) => s + Number(d) * (n || 0), 0)

const shiftKey = { current: ['shift', 'current'] as const, list: ['shift', 'list'] as const }

function useCurrentShift() {
  return useQuery({
    queryKey: shiftKey.current,
    queryFn: async () => {
      try {
        return await call<Shift>('GET', '/pos/shifts/current')
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) return null // chưa mở ca
        throw e
      }
    },
  })
}

function OpenCard() {
  const qc = useQueryClient()
  const [cash, setCash] = useState('')
  const [note, setNote] = useState('')
  const open = useMutation({
    mutationFn: () => call<Shift>('POST', '/pos/shifts/open', { body: { opening_cash: Number(cash || 0), note: note.trim() || undefined } }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['shift'] }),
  })
  return (
    <Card>
      <CardHeader title="Mở ca" />
      <p className="mt-0 text-muted">Chưa có ca đang mở. Mở ca để hoàn tiền mặt cho khách và ghi thu/chi tiền mặt trong ca.</p>
      <div className="grid gap-3 sm:grid-cols-2">
        <TextField label="Tiền đầu ca (đ)" inputMode="numeric" value={cash} onChange={(e) => setCash(e.target.value.replace(/\D/g, ''))} hint="Tiền lẻ để sẵn trong két" />
        <TextField label="Ghi chú" value={note} onChange={(e) => setNote(e.target.value)} />
      </div>
      {open.isError && <p role="alert" className="text-red-700">{errMsg(open.error)}</p>}
      <div className="mt-3"><Button onClick={() => open.mutate()} loading={open.isPending}>Mở ca</Button></div>
    </Card>
  )
}

function CloseCard({ shift }: { shift: Shift }) {
  const qc = useQueryClient()
  const [counts, setCounts] = useState<Record<string, string>>({})
  const [reason, setReason] = useState('')
  const [done, setDone] = useState<CloseResult | null>(null)
  const cc = useMemo(() => Object.fromEntries(Object.entries(counts).filter(([, v]) => Number(v) > 0).map(([k, v]) => [k, Number(v)])), [counts])
  const total = countTotal(cc)
  const diff = total - shift.expected_cash
  const close = useMutation({
    mutationFn: () => call<CloseResult>('POST', `/pos/shifts/${shift.id}/close`, { body: { closing_cash: total, cash_count: cc, variance_reason: reason.trim() || undefined } }),
    onSuccess: (r) => { setDone(r); void qc.invalidateQueries({ queryKey: ['shift'] }) },
  })

  if (done)
    return (
      <Card>
        <CardHeader title="Đã chốt ca" />
        <p>Két đếm được <b>{formatVND(done.closing_cash, true)}</b>, hệ thống tính <b>{formatVND(done.expected_cash, true)}</b>.</p>
        <Badge tone={done.diff === 0 ? 'success' : 'danger'}>{done.diff === 0 ? 'Khớp' : `Lệch ${formatVND(done.diff, true)}`}</Badge>
      </Card>
    )

  return (
    <Card>
      <CardHeader title="Chốt ca" actions={<Badge tone="brand">Dự kiến trong két {formatVND(shift.expected_cash, true)}</Badge>} />
      <p className="mt-0 text-muted">Nhập số tờ mỗi mệnh giá. Tổng tự cộng và so với số dự kiến.</p>
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
        {DENOMINATIONS.map((d) => (
          <TextField
            key={d} label={`${formatVND(d)} đ`} inputMode="numeric" value={counts[d] ?? ''}
            onChange={(e) => setCounts({ ...counts, [d]: e.target.value.replace(/\D/g, '') })}
          />
        ))}
      </div>
      <p className="mb-1 mt-3 text-lg font-bold">Tổng đếm: {formatVND(total, true)}</p>
      <p className={diff === 0 ? 'm-0 text-emerald-700' : 'm-0 text-red-700'}>{diff === 0 ? 'Khớp số dự kiến' : `Lệch ${diff > 0 ? '+' : ''}${formatVND(diff, true)}`}</p>
      {diff !== 0 && <div className="mt-3"><TextField label="Lý do chênh lệch" required value={reason} onChange={(e) => setReason(e.target.value)} /></div>}
      {close.isError && <p role="alert" className="text-red-700">{errMsg(close.error)}</p>}
      <div className="mt-3">
        <Button variant="danger" onClick={() => close.mutate()} loading={close.isPending} disabled={diff !== 0 && !reason.trim()}>Chốt ca</Button>
      </div>
    </Card>
  )
}

function HistoryCard() {
  const q = useQuery({ queryKey: shiftKey.list, queryFn: async () => listOf(await call<Shift[] | { items: Shift[] }>('GET', '/pos/shifts?limit=30')) })
  const cols: Column<Shift>[] = [
    { key: 'opened', header: 'Mở lúc', card: 'title', cell: (s) => formatDateTime(s.opened_at) },
    { key: 'closed', header: 'Đóng lúc', cell: (s) => (s.closed_at ? formatDateTime(s.closed_at) : <Badge tone="brand">Đang mở</Badge>) },
    { key: 'open', header: 'Đầu ca', align: 'right', cell: (s) => formatVND(s.opening_cash) },
    { key: 'exp', header: 'Dự kiến', align: 'right', cell: (s) => formatVND(s.expected_cash) },
    { key: 'close', header: 'Đếm được', align: 'right', cell: (s) => (s.closing_cash == null ? '—' : formatVND(s.closing_cash)) },
    { key: 'var', header: 'Chênh lệch', align: 'right', cell: (s) => (s.variance == null ? '—' : s.variance === 0 ? 'Khớp' : <span className="font-semibold text-red-700">{formatVND(s.variance)}</span>) },
  ]
  return (
    <Card>
      <CardHeader title="Lịch sử ca" />
      <DataTable label="Lịch sử ca" columns={cols} rows={q.data} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} rowKey={(s) => s.id} empty="Chưa có ca nào" />
    </Card>
  )
}

export function ShiftPage() {
  const cur = useCurrentShift()
  return (
    <div>
      <PageHeader title="Ca làm việc" subtitle="Mở ca đầu buổi, chốt ca khi đếm két" />
      <div className="grid gap-4">
        {cur.isLoading ? <Spinner /> : cur.data ? <CloseCard shift={cur.data} /> : <OpenCard />}
        <HistoryCard />
      </div>
    </div>
  )
}
