import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { useAuth } from '../../auth/store'
import { formatDate, formatDateTime, formatVND } from '../../lib/format'
import { Badge, Card, CardHeader, ErrorState, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { FormGrid, TextField } from '../../components/Field'

/** Tab Điểm & hạng (F-09): số dư, hạng, lịch sử; điều chỉnh tay chỉ OWNER (bắt buộc lý do). */
export function LoyaltyTab({ customerId }: { customerId: number }) {
  const qc = useQueryClient()
  const owner = useAuth((s) => s.user?.role === 'OWNER')
  const q = useQuery({ queryKey: ['loyalty', customerId], queryFn: () => unwrap(api.GET('/customers/{id}/loyalty', { params: { path: { id: customerId } } })) })
  const [pts, setPts] = useState('')
  const [note, setNote] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const adjust = useMutation({
    mutationFn: () => unwrap(api.POST('/customers/{id}/loyalty/adjust', { params: { path: { id: customerId } }, body: { points: Number(pts), note: note.trim() } })),
    onSuccess: () => { setPts(''); setNote(''); setErrors({}); void qc.invalidateQueries({ queryKey: ['loyalty', customerId] }) },
    onError: (e) => setErrors(e instanceof ApiError && Object.keys(e.fieldErrors).length ? e.fieldErrors : { _form: e instanceof Error ? e.message : 'Không điều chỉnh được' }),
  })
  if (q.isLoading) return <Spinner />
  if (q.error || !q.data) return <ErrorState error={q.error} onRetry={() => void q.refetch()} />
  const l = q.data
  return (
    <div className="flex flex-col gap-4">
      <Card>
        <div className="flex flex-wrap items-center gap-3">
          <Badge tone="brand">Hạng {l.tier?.name}</Badge>
          <b className="text-2xl" data-testid="points-balance">{l.points_balance} điểm</b>
          <span className="text-muted">≈ {formatVND(l.points_value, true)}</span>
        </div>
        <p className="mb-0 mt-2 text-ink-2">Chi tiêu 12 tháng: {formatVND(l.spend_12m, true)} · hệ số tích điểm ×{l.tier?.earn_multiplier}</p>
        {l.next_tier && <p className="m-0 mt-1 text-ink-2">Còn {formatVND(l.next_tier.remaining_spend, true)} để lên hạng {l.next_tier.name}</p>}
        {l.expiring_soon && <p className="m-0 mt-1 text-amber-800">{l.expiring_soon.points} điểm sắp hết hạn {formatDate(l.expiring_soon.date)}</p>}
      </Card>
      {owner && (
        <Card>
          <CardHeader title="Điều chỉnh điểm (chỉ chủ shop)" />
          <form onSubmit={(e) => { e.preventDefault(); const er: Record<string, string> = {}; if (!Number(pts)) er.points = 'Nhập số điểm khác 0 (âm để trừ)'; if (!note.trim()) er.note = 'Bắt buộc nhập lý do'; setErrors(er); if (!Object.keys(er).length) adjust.mutate() }} noValidate>
            <FormGrid>
              <TextField label="Điểm +/-" inputMode="numeric" value={pts} onChange={(e) => setPts(e.target.value.replace(/[^\d-]/g, ''))} error={errors.points} />
              <TextField label="Lý do" value={note} onChange={(e) => setNote(e.target.value)} error={errors.note} />
            </FormGrid>
            {errors._form && <p role="alert" className="text-red-700">{errors._form}</p>}
            <Button type="submit" className="mt-3" loading={adjust.isPending}>Điều chỉnh</Button>
          </form>
        </Card>
      )}
      <Card>
        <CardHeader title="Lịch sử điểm" />
        <ul className="m-0 list-none p-0">
          {(l.recent ?? []).map((r, i) => (
            <li key={i} className="flex flex-wrap items-center gap-2 border-b border-line-soft py-2 last:border-0">
              <Badge>{r.type}</Badge>
              <span className="flex-1 text-sm text-muted">{formatDateTime(r.created_at)} {r.order_code ? `· ${r.order_code}` : ''}</span>
              <b className={(r.points ?? 0) < 0 ? 'text-red-700' : 'text-emerald-700'}>{(r.points ?? 0) > 0 ? '+' : ''}{r.points}</b>
            </li>
          ))}
        </ul>
      </Card>
    </div>
  )
}
