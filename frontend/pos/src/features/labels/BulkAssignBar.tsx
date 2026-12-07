import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { Button } from '../../components/Button'
import { SelectField } from '../../components/Field'
import { errMsg } from '../admin/http'
import { Notice } from '../admin/ui'
import { useLabels } from './api'
import { assignedMessage } from './logic'

/** Thanh gán/gỡ nhãn hàng loạt cho các sản phẩm đang chọn (AC6). Nhãn tự động bị loại khỏi danh sách. */
export function BulkAssignBar({ productIds, onDone }: { productIds: number[]; onDone: () => void }) {
  const qc = useQueryClient()
  const labels = useLabels()
  const [labelId, setLabelId] = useState('')
  const [msg, setMsg] = useState<{ tone: 'ok' | 'error'; text: string }>()
  const options = (labels.data ?? []).filter((l) => l.kind !== 'AUTO_FAR_EXPIRY' && l.is_active !== false)
  const run = useMutation({
    mutationFn: (mode: 'ADD' | 'REMOVE') =>
      unwrap(api.POST('/admin/labels/{id}/assign', { params: { path: { id: Number(labelId) } }, body: { mode, product_ids: productIds } })).then((r) => ({ mode, n: r.affected ?? 0 })),
    onSuccess: ({ mode, n }) => {
      setMsg({ tone: 'ok', text: assignedMessage(n, mode) })
      void qc.invalidateQueries({ queryKey: ['products'] })
      void qc.invalidateQueries({ queryKey: ['labels'] })
      onDone()
    },
    onError: (e) => setMsg({ tone: 'error', text: errMsg(e) }),
  })
  if (productIds.length === 0 && !msg) return null
  return (
    <div role="region" aria-label="Gán nhãn hàng loạt" className="mb-3 flex flex-col gap-2 rounded-card border border-brand-200 bg-brand-50 p-3 sm:flex-row sm:items-end">
      {productIds.length > 0 && (
        <>
          <p className="m-0 min-h-11 content-center font-semibold" aria-live="polite">Đã chọn {productIds.length} sản phẩm</p>
          <div className="min-w-48 sm:flex-1 sm:max-w-xs">
            <SelectField label="Nhãn" value={labelId} onChange={(e) => setLabelId(e.target.value)}>
              <option value="">— Chọn nhãn —</option>
              {options.map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}
            </SelectField>
          </div>
          <Button disabled={!labelId} loading={run.isPending && run.variables === 'ADD'} onClick={() => run.mutate('ADD')}>Gán nhãn</Button>
          <Button variant="secondary" disabled={!labelId} loading={run.isPending && run.variables === 'REMOVE'} onClick={() => run.mutate('REMOVE')}>Gỡ nhãn</Button>
        </>
      )}
      {msg && <div className="sm:ml-auto"><Notice tone={msg.tone}>{msg.text}</Notice></div>}
    </div>
  )
}
