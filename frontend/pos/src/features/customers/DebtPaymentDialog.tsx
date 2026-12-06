import { useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatVND } from '../../lib/format'
import { Button } from '../../components/Button'
import { SelectField, TextField } from '../../components/Field'
import { createKeyHolder } from '../receipts/idempotency'
import { custKeys } from './api'

/** Thu nợ: Idempotency-Key giữ nguyên khi bấm lại cùng nội dung; AMOUNT_EXCEEDS_DEBT hiện tại ô số tiền. */
export function DebtPaymentDialog({ customerId, balance, onDone, onCancel }: { customerId: number; balance: number; onDone: () => void; onCancel: () => void }) {
  const qc = useQueryClient()
  const [method, setMethod] = useState<'CASH' | 'BANK_TRANSFER'>('CASH')
  const [amount, setAmount] = useState(String(balance))
  const [note, setNote] = useState('')
  const [error, setError] = useState<{ field?: string; text: string } | null>(null)
  const keys = useRef(createKeyHolder())

  const pay = useMutation({
    mutationFn: () => {
      const body = { method, amount: Number(amount), ...(note.trim() ? { note: note.trim() } : {}) }
      return unwrap(api.POST('/customers/{id}/debt-payments', { params: { path: { id: customerId }, header: { 'Idempotency-Key': keys.current.keyFor(body) } }, body }))
    },
    onSuccess: () => {
      keys.current.reset()
      void qc.invalidateQueries({ queryKey: custKeys.all })
      void qc.invalidateQueries({ queryKey: ['debt', customerId] })
      onDone()
    },
    onError: (e) => {
      if (e instanceof ApiError && e.code === 'AMOUNT_EXCEEDS_DEBT') setError({ field: 'amount', text: `Số tiền vượt số nợ hiện tại (${formatVND(balance, true)})` })
      else setError({ text: e instanceof Error ? e.message : 'Không ghi nhận được' })
    },
  })
  const n = Number(amount)

  return (
    <form onSubmit={(e) => { e.preventDefault(); setError(null); if (n > 0) pay.mutate() }} className="flex flex-col gap-4" noValidate>
      <h2 className="m-0 text-xl font-bold">Thu nợ</h2>
      <p className="m-0 text-ink-2">Nợ hiện tại: <b>{formatVND(balance, true)}</b></p>
      <SelectField label="Hình thức" value={method} onChange={(e) => setMethod(e.target.value as 'CASH' | 'BANK_TRANSFER')}>
        <option value="CASH">Tiền mặt</option>
        <option value="BANK_TRANSFER">Chuyển khoản</option>
      </SelectField>
      <TextField
        label="Số tiền thu (đ)" inputMode="numeric" required value={amount}
        onChange={(e) => setAmount(e.target.value.replace(/\D/g, ''))} error={error?.field === 'amount' ? error.text : undefined}
      />
      <TextField label="Ghi chú" value={note} onChange={(e) => setNote(e.target.value)} />
      {error && !error.field && <p role="alert" className="m-0 text-red-700">{error.text}</p>}
      <div className="flex gap-3">
        <Button variant="secondary" size="lg" className="flex-1" onClick={onCancel}>Hủy</Button>
        <Button type="submit" size="lg" className="flex-[2]" loading={pay.isPending} disabled={!(n > 0)}>Ghi nhận thu {n > 0 ? formatVND(n, true) : ''}</Button>
      </div>
    </form>
  )
}
