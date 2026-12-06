import { useState } from 'react'
import { Button } from '../../components/Button'
import { TextField } from '../../components/Field'
import { formatVND } from '../../lib/format'
import { Modal } from './Modal'
import { exceedsDiscountLimit, parseMoney, pctToAmount } from './money'

export type DiscountTarget = { kind: 'order' } | { kind: 'line'; lid: string; name: string }

/** Giảm giá dòng / cả đơn theo số tiền hoặc %. Vượt hạn mức role → cảnh báo, PIN quản lý hỏi lúc thanh toán. */
export function DiscountDialog({
  target,
  base,
  current,
  maxPct,
  onApply,
  onClose,
}: {
  target: DiscountTarget | null
  /** Số tiền làm cơ sở tính %: thành tiền dòng, hoặc (tạm tính − giảm dòng) khi giảm đơn. */
  base: number
  current: number
  maxPct: number
  onApply: (amount: number) => void
  onClose: () => void
}) {
  return (
    <Modal open={target !== null} title="Giảm giá" onClose={onClose}>
      {target && (
        <DiscountForm
          key={target.kind === 'line' ? target.lid : 'order'}
          target={target}
          base={base}
          current={current}
          maxPct={maxPct}
          onApply={onApply}
          onClose={onClose}
        />
      )}
    </Modal>
  )
}

function DiscountForm({
  target,
  base,
  current,
  maxPct,
  onApply,
  onClose,
}: {
  target: DiscountTarget
  base: number
  current: number
  maxPct: number
  onApply: (amount: number) => void
  onClose: () => void
}) {
  const [mode, setMode] = useState<'AMOUNT' | 'PCT'>('AMOUNT')
  const [text, setText] = useState(current > 0 ? String(current) : '')
  const raw = mode === 'AMOUNT' ? parseMoney(text) : Number(text.replace(',', '.')) || 0
  const amount = Math.min(mode === 'AMOUNT' ? raw : pctToAmount(base, raw), base)
  const over = exceedsDiscountLimit(amount, base, maxPct)

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        onApply(amount)
      }}
      className="flex flex-col gap-4"
    >
      <h2 className="m-0 text-xl font-bold">{target.kind === 'order' ? 'Giảm giá cả đơn' : `Giảm giá: ${target.name}`}</h2>
      <div role="group" aria-label="Kiểu giảm" className="grid grid-cols-2 gap-2">
        {(['AMOUNT', 'PCT'] as const).map((m) => (
          <button
            key={m}
            type="button"
            aria-pressed={mode === m}
            onClick={() => {
              setMode(m)
              setText('')
            }}
            className={`min-h-11 rounded-[10px] border text-base font-semibold ${mode === m ? 'border-brand-700 bg-brand-50 text-brand-800' : 'border-line bg-white text-ink-2'}`}
          >
            {m === 'AMOUNT' ? 'Số tiền (đ)' : 'Phần trăm (%)'}
          </button>
        ))}
      </div>
      <TextField
        label={mode === 'AMOUNT' ? 'Số tiền giảm' : 'Giảm theo %'}
        inputMode={mode === 'AMOUNT' ? 'numeric' : 'decimal'}
        autoFocus
        value={mode === 'AMOUNT' && text ? formatVND(parseMoney(text)) : text}
        onChange={(e) => setText(e.target.value)}
        hint={`Tối đa ${formatVND(base)}đ. Giảm theo % làm tròn xuống 100đ.`}
      />
      <div className="flex justify-between rounded-[10px] bg-brand-50 px-3 py-2 text-base">
        <span>Số tiền giảm</span>
        <b>{formatVND(amount)}đ</b>
      </div>
      {over && (
        <p role="status" className="m-0 rounded-[10px] bg-amber-100 px-3 py-2 text-base text-amber-800">
          Vượt hạn mức giảm {maxPct}% của bạn — cần quản lý nhập PIN khi thanh toán.
        </p>
      )}
      <div className="flex gap-3">
        <Button variant="secondary" size="lg" className="flex-1" onClick={onClose}>
          Hủy
        </Button>
        {current > 0 && (
          <Button variant="secondary" size="lg" onClick={() => onApply(0)}>
            Bỏ giảm
          </Button>
        )}
        <Button type="submit" size="lg" className="flex-[2]">
          Áp dụng
        </Button>
      </div>
    </form>
  )
}
