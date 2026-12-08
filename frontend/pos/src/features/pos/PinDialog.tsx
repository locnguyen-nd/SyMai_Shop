import { useState } from 'react'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { Button } from '../../components/Button'
import { TextField } from '../../components/Field'
import { Modal } from './Modal'

/** GIFT_REMOVE (bỏ/đổi quà tặng, PIN OWNER) chưa có trong schema.d.ts: hợp đồng mục 12 promo-gifts-lucky-draw.md. */
export type ApprovalAction = Extract<Schemas['ApprovalAction'], 'DISCOUNT_OVER_LIMIT' | 'DEBT_OVER_LIMIT' | 'BELOW_COST'> | 'GIFT_REMOVE'

export const APPROVAL_REASON: Record<ApprovalAction, string> = {
  DISCOUNT_OVER_LIMIT: 'Giảm giá vượt hạn mức của bạn.',
  DEBT_OVER_LIMIT: 'Ghi nợ vượt hạn mức của khách.',
  BELOW_COST: 'Có dòng bán dưới giá vốn.',
  GIFT_REMOVE: 'Bỏ hoặc đổi quà tặng của chương trình khuyến mãi.',
}

/** Quản lý nhập PIN → approval_token (dùng 1 lần, TTL 2 phút) cho thao tác vượt quyền. */
export function PinDialog({
  action,
  onApproved,
  onCancel,
}: {
  action: ApprovalAction | null
  onApproved: (token: string) => void
  onCancel: () => void
}) {
  return (
    <Modal open={action !== null} title="Cần quản lý duyệt" onClose={onCancel}>
      {action && <PinForm key={action} action={action} onApproved={onApproved} onCancel={onCancel} />}
    </Modal>
  )
}

function PinForm({ action, onApproved, onCancel }: { action: ApprovalAction; onApproved: (t: string) => void; onCancel: () => void }) {
  const [pin, setPin] = useState('')
  const [error, setError] = useState('')
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  // Spec 0.6.1: BELOW_COST bắt buộc `reason` (ghi audit).
  const needReason = action === 'BELOW_COST'

  async function submit(e: React.FormEvent) {
    e.preventDefault()
    if (!pin || (needReason && !reason.trim())) return
    setBusy(true)
    setError('')
    try {
      const res = await unwrap(api.POST('/auth/verify-pin', { body: { pin, action: action as Schemas['ApprovalAction'], ...(needReason ? { reason: reason.trim() } : {}) } }))
      if (!res.approval_token) throw new Error('Không nhận được mã duyệt')
      onApproved(res.approval_token)
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'PIN không đúng')
      setPin('')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <h2 className="m-0 text-xl font-bold">Cần quản lý duyệt</h2>
      <p className="m-0 text-base text-ink-2">{APPROVAL_REASON[action]} Nhờ quản lý nhập PIN để tiếp tục.</p>
      <TextField
        label="PIN quản lý"
        type="password"
        inputMode="numeric"
        autoComplete="off"
        autoFocus
        maxLength={8}
        value={pin}
        onChange={(e) => setPin(e.target.value.replace(/\D/g, ''))}
        error={error}
      />
      {needReason && (
        <TextField label="Lý do bán dưới giá vốn" required value={reason} onChange={(e) => setReason(e.target.value)} hint="Ghi vào nhật ký duyệt" />
      )}
      <div className="flex gap-3">
        <Button variant="secondary" size="lg" className="flex-1" onClick={onCancel}>
          Hủy
        </Button>
        <Button type="submit" size="lg" className="flex-[2]" loading={busy} disabled={!pin || (needReason && !reason.trim())}>
          Duyệt
        </Button>
      </div>
    </form>
  )
}
