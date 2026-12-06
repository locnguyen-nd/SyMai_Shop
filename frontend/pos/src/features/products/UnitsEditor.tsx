import { useState } from 'react'
import { Button } from '../../components/Button'
import { Card, CardHeader } from '../../components/Card'
import { TextField } from '../../components/Field'
import { formatVND } from '../../lib/format'
import { emptyUnit, isValidBarcode, parseIntStrict, type FieldErrors, type UnitDraft } from './units'

const digits = (v: string) => v.replace(/\D/g, '')

function BarcodeEditor({ codes, onChange, error }: { codes: string[]; onChange: (c: string[]) => void; error?: string }) {
  const [text, setText] = useState('')
  const [localError, setLocalError] = useState<string>()
  const add = () => {
    const code = text.trim()
    if (!code) return
    if (!isValidBarcode(code)) return setLocalError('Mã vạch 3-32 ký tự chữ/số')
    if (codes.includes(code)) return setLocalError('Mã vạch đã có')
    onChange([...codes, code])
    setText('')
    setLocalError(undefined)
  }
  return (
    <div className="flex flex-col gap-2 sm:col-span-full">
      <span className="text-sm font-medium text-ink-2">Mã vạch</span>
      {codes.length > 0 && (
        <ul className="m-0 flex list-none flex-wrap gap-2 p-0" aria-label="Danh sách mã vạch">
          {codes.map((c) => (
            <li key={c} className="inline-flex min-h-11 items-center gap-1 rounded-lg bg-line-soft pl-3 font-mono text-sm">
              {c}
              <button
                type="button"
                aria-label={`Xóa mã ${c}`}
                onClick={() => onChange(codes.filter((x) => x !== c))}
                className="grid min-h-11 min-w-11 place-items-center text-base text-red-700"
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="flex gap-2">
        <input
          aria-label="Thêm mã vạch"
          inputMode="numeric"
          value={text}
          placeholder="Quét hoặc gõ mã rồi Enter"
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              add()
            }
          }}
          className="min-h-11 min-w-0 flex-1 rounded-[10px] border border-line bg-white px-3 text-base focus:border-brand-600 focus:outline-none"
        />
        <Button variant="secondary" onClick={add}>+ Mã</Button>
      </div>
      {(localError || error) && <p role="alert" className="m-0 text-sm text-red-700">{localError ?? error}</p>}
    </div>
  )
}

export function UnitsEditor({
  units,
  baseUnitName,
  errors,
  onChange,
}: {
  units: UnitDraft[]
  baseUnitName: string
  errors: FieldErrors
  onChange: (u: UnitDraft[]) => void
}) {
  const patch = (i: number, p: Partial<UnitDraft>) => onChange(units.map((u, j) => (j === i ? { ...u, ...p } : u)))
  const base = baseUnitName.trim() || 'đơn vị gốc'
  return (
    <Card>
      <CardHeader title="Đơn vị bán & mã vạch">
        <Button variant="secondary" onClick={() => onChange([...units, emptyUnit()])}>+ Thêm đơn vị</Button>
      </CardHeader>
      <p className="mt-0 mb-3 text-sm text-muted">
        Tồn luôn tính theo đơn vị gốc ({base}). Quét mã của đơn vị lớn sẽ tự quy đổi.
      </p>
      {errors.units && <p role="alert" className="mb-3 text-sm text-red-700">{errors.units}</p>}
      <ul className="m-0 flex list-none flex-col gap-3 p-0">
        {units.map((u, i) => {
          const f = parseIntStrict(u.factor)
          return (
            <li
              key={u.key}
              role="group"
              aria-label={`Đơn vị ${i + 1}`}
              className="grid grid-cols-2 gap-3 rounded-card border border-line-soft p-3 md:grid-cols-4 xl:grid-cols-6"
            >
              <TextField
                label={u.isBase ? 'Đơn vị gốc' : 'Tên đơn vị'}
                value={u.isBase ? baseUnitName : u.name}
                disabled={u.isBase}
                onChange={(e) => patch(i, { name: e.target.value })}
                error={errors[`units.${i}.name`]}
                placeholder="Thùng, Lốc…"
                className="min-w-0"
              />
              <TextField
                label="Quy đổi"
                inputMode="numeric"
                value={u.isBase ? '1' : u.factor}
                disabled={u.isBase}
                onChange={(e) => patch(i, { factor: digits(e.target.value) })}
                error={errors[`units.${i}.factor`]}
                hint={!u.isBase && f && f >= 2 ? `1 ${u.name || 'đv'} = ${f} ${base}` : undefined}
              />
              <TextField
                label="Giá POS"
                inputMode="numeric"
                value={u.price}
                onChange={(e) => patch(i, { price: digits(e.target.value) })}
                error={errors[`units.${i}.price`]}
                hint={u.price ? `${formatVND(Number(u.price))}đ` : undefined}
              />
              <TextField
                label="Giá web"
                inputMode="numeric"
                value={u.webPrice}
                placeholder="= giá POS"
                onChange={(e) => patch(i, { webPrice: digits(e.target.value) })}
                error={errors[`units.${i}.web_price`]}
              />
              <BarcodeEditor codes={u.barcodes} onChange={(c) => patch(i, { barcodes: c })} error={errors[`units.${i}.barcodes`]} />
              {!u.isBase && (
                <div className="col-span-full flex justify-end">
                  <Button variant="ghost" className="text-red-700" onClick={() => onChange(units.filter((_, j) => j !== i))}>
                    Xóa đơn vị {u.name}
                  </Button>
                </div>
              )}
            </li>
          )
        })}
      </ul>
    </Card>
  )
}
