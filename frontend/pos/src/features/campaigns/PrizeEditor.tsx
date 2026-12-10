import type { CampaignKind } from '@symai/api'
import { Button } from '../../components/Button'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatVND } from '../../lib/format'
import { PRIZE_KIND_LABEL, effectiveValue, newPrize, type FormErrors, type PrizeDraft } from './logic'

const digits = (v: string) => v.replace(/\D/g, '')

/** Bảng giải thưởng dạng thẻ (dùng được trên điện thoại). WHEEL: tỉ lệ %, tồn, loại; NUMBER: hạng, số người trúng. */
export function PrizeEditor({ kind, prizes, onChange, errors, locked }: { kind: CampaignKind; prizes: PrizeDraft[]; onChange: (p: PrizeDraft[]) => void; errors: FormErrors; locked: boolean }) {
  const set = (key: string, patch: Partial<PrizeDraft>) => onChange(prizes.map((p) => (p.key === key ? { ...p, ...patch } : p)))
  return (
    <div className="flex flex-col gap-3" data-testid="prize-editor">
      {prizes.map((p, i) => {
        const err = (f: string) => errors[`prize.${i}.${f}`]
        return (
          <div key={p.key} className="flex flex-col gap-3 rounded-card border border-line-soft bg-surface p-3" data-testid="prize-row">
            <FormGrid cols={3}>
              <TextField label={`Tên giải ${i + 1}`} value={p.name} onChange={(e) => set(p.key, { name: e.target.value })} error={err('name')} disabled={locked} />
              {kind === 'WHEEL' ? (
                <>
                  <SelectField label="Loại giải" value={p.kind} onChange={(e) => set(p.key, { kind: e.target.value as PrizeDraft['kind'] })} disabled={locked}>
                    {(Object.keys(PRIZE_KIND_LABEL) as (keyof typeof PRIZE_KIND_LABEL)[]).map((k) => (
                      <option key={k} value={k}>{PRIZE_KIND_LABEL[k]}</option>
                    ))}
                  </SelectField>
                  <TextField label="Tỉ lệ trúng (%)" inputMode="numeric" value={p.weight} onChange={(e) => set(p.key, { weight: digits(e.target.value) })} disabled={locked} />
                  <TextField label="Tồn (để trống = không giới hạn)" inputMode="numeric" value={p.stock} onChange={(e) => set(p.key, { stock: digits(e.target.value) })} hint={p.used > 0 ? `Đã dùng ${p.used}` : undefined} disabled={locked} />
                </>
              ) : (
                <>
                  <TextField label="Hạng giải" inputMode="numeric" value={p.rank} onChange={(e) => set(p.key, { rank: digits(e.target.value) })} error={err('rank')} disabled={locked} />
                  <TextField label="Số người trúng" inputMode="numeric" value={p.winners} onChange={(e) => set(p.key, { winners: digits(e.target.value) })} error={err('winners')} hint={p.used > 0 ? `Đã công bố ${p.used}` : undefined} disabled={locked} />
                </>
              )}
              <TextField
                label="Giá trị quy đổi (đ)" inputMode="numeric" value={p.value_vnd} onChange={(e) => set(p.key, { value_vnd: digits(e.target.value) })}
                hint={p.kind !== 'NONE' ? `Dùng để tính chi phí: ${formatVND(effectiveValue(p), true)}` : undefined} disabled={locked || p.kind === 'NONE'}
              />
            </FormGrid>
            {kind === 'WHEEL' && p.kind === 'VOUCHER' && (
              <FormGrid cols={3}>
                <SelectField label="Kiểu voucher" value={p.voucher_kind} onChange={(e) => set(p.key, { voucher_kind: e.target.value as 'AMOUNT' | 'PERCENT' })} disabled={locked}>
                  <option value="AMOUNT">Giảm số tiền (đ)</option>
                  <option value="PERCENT">Giảm theo %</option>
                </SelectField>
                <TextField label={p.voucher_kind === 'PERCENT' ? 'Giá trị (%)' : 'Giá trị (đ)'} inputMode="numeric" value={p.voucher_value} onChange={(e) => set(p.key, { voucher_value: digits(e.target.value) })} error={err('voucher_value')} disabled={locked} />
                <TextField label="Đơn tối thiểu (đ)" inputMode="numeric" value={p.voucher_min_order} onChange={(e) => set(p.key, { voucher_min_order: digits(e.target.value) })} disabled={locked} />
                <TextField label="Hạn dùng (ngày)" inputMode="numeric" value={p.voucher_valid_days} onChange={(e) => set(p.key, { voucher_valid_days: digits(e.target.value) })} disabled={locked} />
              </FormGrid>
            )}
            {kind === 'WHEEL' && p.kind === 'POINTS' && (
              <FormGrid>
                <TextField label="Số điểm tặng" inputMode="numeric" value={p.points} onChange={(e) => set(p.key, { points: digits(e.target.value) })} error={err('points')} hint="1 điểm = 100đ" disabled={locked} />
              </FormGrid>
            )}
            {!locked && (
              <div>
                <Button variant="ghost" aria-label={`Bỏ giải ${i + 1}`} disabled={prizes.length <= 1 || p.used > 0} onClick={() => onChange(prizes.filter((x) => x.key !== p.key))}>Bỏ giải này</Button>
              </div>
            )}
          </div>
        )
      })}
      {errors.prizes && <p role="alert" className="m-0 text-sm text-red-700" data-testid="prizes-error">{errors.prizes}</p>}
      {!locked && (
        <div>
          <Button
            variant="secondary"
            onClick={() => onChange([...prizes, kind === 'NUMBER' ? { ...newPrize('PHYSICAL'), rank: String(Math.max(0, ...prizes.map((x) => Number(x.rank) || 0)) + 1) } : newPrize('VOUCHER')])}
          >
            + Thêm giải
          </Button>
        </div>
      )}
    </div>
  )
}
