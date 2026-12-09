import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { Schemas } from '@symai/api'
import { call, errMsg } from '../admin/http'
import { Button } from '../../components/Button'
import { SelectField, TextField } from '../../components/Field'
import { Modal } from '../pos/Modal'

type Batch = Schemas['Batch']
export const KINDS = [
  ['DAMAGE', 'Hỏng / vỡ'],
  ['EXPIRED', 'Hết hạn, xuất hủy'],
  ['OTHER', 'Khác (kiểm đếm lệch, thất thoát)'],
] as const

/** Điều chỉnh tồn 1 lô: tạo phiếu `POST /inventory/adjustments` rồi hoàn tất ngay (OWNER). Nhập số tồn thực tế mới (đơn vị gốc). */
export function AdjustBatchDialog({ batch, onClose }: { batch: Batch; onClose: () => void }) {
  const qc = useQueryClient()
  const [kind, setKind] = useState<(typeof KINDS)[number][0]>('DAMAGE')
  const [actual, setActual] = useState('0')
  const [reason, setReason] = useState('')
  const delta = (Number(actual) || 0) - (batch.qty_on_hand ?? 0)
  const run = useMutation({
    mutationFn: async () => {
      const a = await call<{ id: number }>('POST', '/inventory/adjustments', {
        body: { kind, reason: reason.trim(), items: [{ batch_id: batch.id, product_id: batch.product_id, actual_qty: Number(actual) }] },
      })
      return call('POST', `/inventory/adjustments/${a.id}/complete`)
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['inventory'] })
      void qc.invalidateQueries({ queryKey: ['products'] })
      void qc.invalidateQueries({ queryKey: ['product'] })
      onClose()
    },
  })
  const bad = !/^\d+$/.test(actual) || delta === 0 || reason.trim().length < 3
  return (
    <Modal open title="Điều chỉnh tồn lô" onClose={onClose}>
      <div className="flex flex-col gap-3">
        <h2 className="m-0 text-xl font-bold">Điều chỉnh lô {batch.batch_code}</h2>
        <p className="m-0 text-ink-2">Tồn hệ thống: <b>{batch.qty_on_hand}</b> (đơn vị gốc). Nhập số còn thực tế; chênh lệch được ghi vào lịch sử kho.</p>
        <SelectField label="Lý do" value={kind} onChange={(e) => setKind(e.target.value as typeof kind)}>
          {KINDS.map(([k, l]) => <option key={k} value={k}>{l}</option>)}
        </SelectField>
        <TextField label="Tồn thực tế" inputMode="numeric" value={actual} onChange={(e) => setActual(e.target.value.replace(/\D/g, ''))} hint={delta === 0 ? 'Chưa có chênh lệch' : `Chênh ${delta > 0 ? '+' : ''}${delta}`} />
        <TextField label="Ghi chú" required value={reason} onChange={(e) => setReason(e.target.value)} hint="Ví dụ: móp hộp, date 12/2026" />
        {run.isError && <p role="alert" className="m-0 text-red-700">{errMsg(run.error)}</p>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Đóng</Button>
          <Button variant="danger" loading={run.isPending} disabled={bad} onClick={() => run.mutate()}>Ghi điều chỉnh</Button>
        </div>
      </div>
    </Modal>
  )
}
