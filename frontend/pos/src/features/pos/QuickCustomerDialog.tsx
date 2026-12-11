import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { Button } from '../../components/Button'
import { FormGrid, TextField } from '../../components/Field'
import { custKeys, customerFieldErrors, type Customer } from '../customers/api'
import { Modal } from './Modal'

const digits = (v: string) => v.replace(/\D/g, '')

/** Tạo nhanh khách ngay tại POS (SĐT + tên). Lưu xong gọi onCreated để chọn khách vừa tạo. */
export function QuickCustomerDialog({
  open,
  initialText,
  onClose,
  onCreated,
}: {
  open: boolean
  /** Chuỗi đang gõ ở ô tìm khách: toàn số → điền SĐT, ngược lại → điền tên. */
  initialText: string
  onClose: () => void
  onCreated: (c: Customer) => void
}) {
  return (
    <Modal open={open} title="Thêm khách mới" onClose={onClose}>
      {open && <QuickForm initialText={initialText} onClose={onClose} onCreated={onCreated} />}
    </Modal>
  )
}

function QuickForm({ initialText, onClose, onCreated }: { initialText: string; onClose: () => void; onCreated: (c: Customer) => void }) {
  const qc = useQueryClient()
  const typed = initialText.trim()
  const numeric = digits(typed).length >= 6 && /^[\d\s.+-]+$/.test(typed)
  const [phone, setPhone] = useState(numeric ? digits(typed).slice(0, 10) : '')
  const [name, setName] = useState(numeric ? '' : typed)
  const [errors, setErrors] = useState<Record<string, string>>({})

  const save = useMutation({
    mutationFn: () => unwrap(api.POST('/customers', { body: { name: name.trim(), phone } })).then((r) => r as unknown as Customer),
    onSuccess: (c) => {
      void qc.invalidateQueries({ queryKey: custKeys.all })
      onCreated(c)
    },
    onError: (e) => {
      const fe = customerFieldErrors(e)
      setErrors(Object.keys(fe).length ? fe : { _form: e instanceof Error ? e.message : 'Không lưu được khách' })
    },
  })

  function submit(e: React.FormEvent) {
    e.preventDefault()
    const errs: Record<string, string> = {}
    if (!/^0\d{9}$/.test(phone)) errs.phone = 'SĐT gồm 10 số, bắt đầu bằng 0'
    if (!name.trim()) errs.name = 'Nhập tên khách'
    setErrors(errs)
    if (Object.keys(errs).length === 0) save.mutate()
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      <h2 className="m-0 text-xl font-bold">Thêm khách mới</h2>
      <FormGrid>
        <TextField label="Số điện thoại" required autoFocus inputMode="tel" maxLength={10} value={phone} onChange={(e) => setPhone(digits(e.target.value))} error={errors.phone} />
        <TextField label="Tên khách" required autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} error={errors.name} />
      </FormGrid>
      {errors._form && <p role="alert" className="m-0 text-red-800">{errors._form}</p>}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={onClose}>Hủy</Button>
        <Button type="submit" loading={save.isPending}>Lưu và chọn khách</Button>
      </div>
    </form>
  )
}
