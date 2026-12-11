import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { call, errMsg } from '../admin/http'
import { pageOf } from '../../lib/listOf'
import { Pagination } from '../../components/Pagination'
import { usePager } from '../../lib/usePager'
import { formatDateTime } from '../../lib/format'
import { Badge, Card, CardHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { SelectField } from '../../components/Field'

interface OutboxItem { id: number; event_type: string; channel: string; status: string; attempts: number; last_error: string | null; created_at: string; sent_at: string | null }
type Status = 'DEAD' | 'PENDING' | 'PROCESSING' | 'SENT'

/** Ghép Zalo Bot (mã 6 số, nhắn `/dangky <mã>` cho bot) + hàng đợi thông báo gửi lỗi để gửi lại. OWNER. */
export function OutboxTab() {
  const qc = useQueryClient()
  const [status, setStatus] = useState<Status>('DEAD')
  const pager = usePager(status)
  const list = useQuery({
    queryKey: ['outbox', status, pager.cursor ?? '', pager.limit],
    queryFn: async () => pageOf(await call<OutboxItem[] | { items: OutboxItem[]; next_cursor?: string | null }>('GET', `/admin/outbox?status=${status}&limit=${pager.limit}${pager.cursor ? `&cursor=${pager.cursor}` : ''}`)),
    refetchInterval: 30_000,
  })
  const retry = useMutation({
    mutationFn: (id: number) => call('POST', `/admin/outbox/${id}/retry`),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['outbox'] }),
  })
  const pair = useMutation({ mutationFn: () => call<{ code: string; expires_at: string }>('POST', '/notifications/zalo-bot/pairing-code') })

  const cols: Column<OutboxItem>[] = [
    { key: 't', header: 'Sự kiện', card: 'title', cell: (r) => r.event_type },
    { key: 'c', header: 'Kênh', cell: (r) => r.channel },
    { key: 's', header: 'Trạng thái', card: 'aside', cell: (r) => <Badge tone={r.status === 'DEAD' ? 'danger' : r.status === 'SENT' ? 'success' : 'warning'}>{r.status}</Badge> },
    { key: 'a', header: 'Lần thử', align: 'right', cell: (r) => r.attempts },
    { key: 'e', header: 'Lỗi gần nhất', cell: (r) => r.last_error ?? '—' },
    { key: 'd', header: 'Tạo lúc', cell: (r) => formatDateTime(r.created_at) },
  ]
  return (
    <div className="grid gap-4">
      <Card>
        <CardHeader title="Ghép Zalo Bot nhận báo đơn" />
        <p className="mt-0 text-muted">Bấm tạo mã, rồi người cần nhận thông báo nhắn <b>/dangky &lt;mã&gt;</b> cho Zalo Bot của shop trong 10 phút (mã dùng một lần).</p>
        <Button onClick={() => pair.mutate()} loading={pair.isPending}>Tạo mã ghép</Button>
        {pair.data && <p role="status" className="mb-0 mt-3 text-lg">Mã: <b className="tracking-widest">{pair.data.code}</b> · hết hạn {formatDateTime(pair.data.expires_at)}</p>}
        {pair.isError && <p role="alert" className="mb-0 mt-3 text-red-700">{errMsg(pair.error)}</p>}
      </Card>
      <Card>
        <CardHeader title="Thông báo đã gửi lỗi" actions={
          <SelectField label="Trạng thái" value={status} onChange={(e) => setStatus(e.target.value as Status)}>
            <option value="DEAD">Lỗi hẳn (DEAD)</option><option value="PENDING">Đang chờ</option><option value="PROCESSING">Đang gửi</option><option value="SENT">Đã gửi</option>
          </SelectField>} />
        {retry.isError && <p role="alert" className="text-red-700">{errMsg(retry.error)}</p>}
        <DataTable
          label="Hàng đợi thông báo" rows={list.data?.items} columns={cols} rowKey={(r) => r.id} loading={list.isLoading} error={list.error} onRetry={() => void list.refetch()}
          empty="Không có thông báo nào ở trạng thái này"
          actions={(r) => (r.status === 'DEAD' ? <Button variant="secondary" loading={retry.isPending && retry.variables === r.id} onClick={() => retry.mutate(r.id)}>Gửi lại</Button> : null)}
        />
        <Pagination pager={pager} count={list.data?.items.length ?? 0} nextCursor={list.data?.next_cursor} loading={list.isFetching} />
      </Card>
    </div>
  )
}
