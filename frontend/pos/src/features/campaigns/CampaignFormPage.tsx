import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate, useParams } from 'react-router'
import type { CampaignChannel, CampaignKind } from '@symai/api'
import { Card, ErrorState, PageHeader, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { FormGrid, TextField } from '../../components/Field'
import { formatVND } from '../../lib/format'
import { Notice, Toggle } from '../admin/ui'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { ForbiddenPage } from '../../pages/StatusPages'
import { campaignApi, campaignKeys } from './api'
import { PrizeEditor } from './PrizeEditor'
import { Section, TextAreaField } from './ui'
import {
  budgetInfo, canEditAnything, canEditConditions, emptyDraft, newKey, problemMessages, toDraft, toInput, toPrizeInputs, validateDraft, weightTotal, type Draft, type FormErrors,
} from './logic'

const digits = (v: string) => v.replace(/\D/g, '')

function CampaignForm({ initial }: { initial: Draft }) {
  const nav = useNavigate()
  const qc = useQueryClient()
  const [d, setD] = useState<Draft>(initial)
  const [errors, setErrors] = useState<FormErrors>({})
  const [serverErrors, setServerErrors] = useState<string[]>([])
  const [expected, setExpected] = useState('500')
  const set = (p: Partial<Draft>) => setD((x) => ({ ...x, ...p }))
  const editing = d.id != null
  const status = d.status ?? 'DRAFT'
  const locked = editing && !canEditConditions(status) // đang chạy: chỉ sửa lời nhắn, tên, banner...
  const bi = budgetInfo(d, Number(digits(expected)) || 0)

  const save = useMutation({
    mutationFn: async () => {
      if (!editing) {
        const c = await campaignApi.create(toInput(d, 'create'))
        if (d.prizes.length) await campaignApi.putPrizes(c.id, toPrizeInputs(d))
        return c
      }
      const c = await campaignApi.update(d.id!, toInput(d, 'edit', locked))
      if (!locked) await campaignApi.putPrizes(d.id!, toPrizeInputs(d))
      return c
    },
    onSuccess: (c) => {
      void qc.invalidateQueries({ queryKey: campaignKeys.all })
      nav(`/campaigns/${c.id}`)
    },
    onError: (e) => setServerErrors(problemMessages(e)),
  })

  function submit(ev: React.FormEvent) {
    ev.preventDefault()
    setServerErrors([])
    const e = validateDraft(d)
    // Đang chạy: chỉ kiểm tên.
    const relevant = locked ? (e.name ? { name: e.name } : {}) : e
    setErrors(relevant)
    if (Object.keys(relevant).length) return
    save.mutate()
  }

  const toggleChannel = (c: CampaignChannel, on: boolean) => set({ channels: on ? [...new Set([...d.channels, c])] : d.channels.filter((x) => x !== c) })
  const pickKind = (k: CampaignKind) => setD((x) => (x.kind === k ? x : { ...emptyDraft(k), name: x.name, intro: x.intro, rules_text: x.rules_text, legal_ref: x.legal_ref, starts_at: x.starts_at, ends_at: x.ends_at }))

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-4" aria-label="Biểu mẫu chương trình">
      {locked && <Notice tone="ok">Chương trình đang chạy: chỉ sửa được tên, mô tả, số văn bản, lời nhắn và ngày công bố. Tạm dừng để sửa điều kiện và giải thưởng.</Notice>}
      {!editing && (
        <Section title="Loại chương trình">
          <div role="radiogroup" aria-label="Loại chương trình" className="grid gap-2 sm:grid-cols-2">
            {(['NUMBER', 'WHEEL'] as const).map((k) => (
              <label key={k} className={`flex min-h-11 cursor-pointer items-start gap-3 rounded-card border p-3 ${d.kind === k ? 'border-brand-700 bg-brand-50' : 'border-line bg-white'}`}>
                <input type="radio" name="kind" className="mt-1 size-5 accent-[var(--color-brand-700)]" checked={d.kind === k} onChange={() => pickKind(k)} />
                <span>
                  <b>{k === 'NUMBER' ? 'Quay lấy số (B)' : 'Vòng quay may mắn (A)'}</b>
                  <span className="block text-sm text-muted">{k === 'NUMBER' ? 'Khách lấy số miễn phí, shop công bố người trúng tại cửa hàng.' : 'Khách có đơn mới trong 24 giờ được quay nhận voucher, điểm, quà.'}</span>
                </span>
              </label>
            ))}
          </div>
        </Section>
      )}

      <Section title="Thông tin">
        <FormGrid>
          <TextField label="Tên chương trình" value={d.name} onChange={(e) => set({ name: e.target.value })} error={errors.name} maxLength={200} required />
          <TextField label="Số văn bản thông báo Sở Công Thương" value={d.legal_ref} onChange={(e) => set({ legal_ref: e.target.value })} hint="Hiện ở trang thể lệ" />
          <TextField label="Bắt đầu" type="datetime-local" value={d.starts_at} onChange={(e) => set({ starts_at: e.target.value })} error={errors.starts_at} disabled={locked} required />
          <TextField label="Kết thúc" type="datetime-local" value={d.ends_at} onChange={(e) => set({ ends_at: e.target.value })} error={errors.ends_at} disabled={locked} required />
          <TextAreaField full label="Mô tả ngắn" value={d.intro} onChange={(e) => set({ intro: e.target.value })} className="min-h-20" />
          <TextAreaField full label="Thể lệ (hiển thị công khai)" value={d.rules_text} onChange={(e) => set({ rules_text: e.target.value })} error={errors.rules_text} disabled={locked} hint="Bắt buộc khi kích hoạt" />
        </FormGrid>
      </Section>

      {d.kind === 'NUMBER' ? (
        <Section title="Điều kiện quay số">
          <FormGrid cols={3}>
            <TextField label="Số nhỏ nhất" inputMode="numeric" value={d.number_min} onChange={(e) => set({ number_min: digits(e.target.value) })} error={errors.number_min} disabled={locked} />
            <TextField label="Số lớn nhất" inputMode="numeric" value={d.number_max} onChange={(e) => set({ number_max: digits(e.target.value) })} error={errors.number_max} disabled={locked} hint="Tối đa 1.000.000 số" />
            <TextField label="Hạn nhận quà (ngày)" inputMode="numeric" value={d.pickup_days} onChange={(e) => set({ pickup_days: digits(e.target.value) })} disabled={locked} />
            <TextField label="Ngày giờ công bố tại shop" type="datetime-local" value={d.announce_at} onChange={(e) => set({ announce_at: e.target.value })} />
          </FormGrid>
        </Section>
      ) : (
        <Section title="Điều kiện nhận lượt quay" hint="Lượt quay tính từ đơn đã thanh toán (POS) hoặc đã giao (web) của số điện thoại khách.">
          <FormGrid cols={3}>
            <TextField label="Cửa sổ thời gian (giờ)" inputMode="numeric" value={d.order_window_hours} onChange={(e) => set({ order_window_hours: digits(e.target.value) })} disabled={locked} hint="Tính từ lúc thanh toán/giao xong" />
            <TextField label="Tối đa lượt/SĐT" inputMode="numeric" value={d.max_spins_per_phone} onChange={(e) => set({ max_spins_per_phone: digits(e.target.value) })} disabled={locked} />
            <TextField label="Tối đa lượt/SĐT/ngày" inputMode="numeric" value={d.max_spins_per_phone_day} onChange={(e) => set({ max_spins_per_phone_day: digits(e.target.value) })} disabled={locked} hint="Để trống = không giới hạn" />
            <TextField label="Hạn nhận quà hiện vật (ngày)" inputMode="numeric" value={d.pickup_days} onChange={(e) => set({ pickup_days: digits(e.target.value) })} disabled={locked} />
          </FormGrid>
          <div role="group" aria-label="Kênh bán" className="flex flex-wrap gap-x-6">
            <Toggle label="Đơn web" checked={d.channels.includes('WEB')} onChange={(v) => toggleChannel('WEB', v)} disabled={locked} />
            <Toggle label="Đơn tại quầy (POS)" checked={d.channels.includes('POS')} onChange={(v) => toggleChannel('POS', v)} disabled={locked} />
          </div>
          {errors.channels && <p role="alert" className="m-0 text-sm text-red-700">{errors.channels}</p>}
          <div className="flex flex-col gap-2">
            <b className="text-sm">Bậc theo giá trị đơn</b>
            {d.tiers.map((t, i) => (
              <div key={t.key} className="grid grid-cols-[1fr_6rem_auto] items-end gap-3" data-testid="tier-row">
                <TextField label={`Đơn từ (đ) - bậc ${i + 1}`} inputMode="numeric" value={t.min_order} onChange={(e) => set({ tiers: d.tiers.map((x) => (x.key === t.key ? { ...x, min_order: digits(e.target.value) } : x)) })} disabled={locked} />
                <TextField label="Số lượt" inputMode="numeric" value={t.spins} onChange={(e) => set({ tiers: d.tiers.map((x) => (x.key === t.key ? { ...x, spins: digits(e.target.value) } : x)) })} disabled={locked} />
                <Button variant="ghost" aria-label={`Bỏ bậc ${i + 1}`} disabled={locked || d.tiers.length <= 1} onClick={() => set({ tiers: d.tiers.filter((x) => x.key !== t.key) })}>Bỏ</Button>
              </div>
            ))}
            {!locked && <div><Button variant="secondary" onClick={() => set({ tiers: [...d.tiers, { key: newKey(), min_order: '', spins: '1' }] })}>+ Thêm bậc</Button></div>}
          </div>
        </Section>
      )}

      {d.kind === 'WHEEL' && (
        <Section title="Ngân sách">
          <FormGrid cols={3}>
            <TextField label="Tổng ngân sách (đ)" inputMode="numeric" value={d.total_budget} onChange={(e) => set({ total_budget: digits(e.target.value) })} disabled={locked} hint={d.total_budget ? formatVND(Number(d.total_budget), true) : undefined} />
            <TextField label="Trần chi mỗi ngày (đ)" inputMode="numeric" value={d.daily_budget} onChange={(e) => set({ daily_budget: digits(e.target.value) })} disabled={locked} hint="Để trống = không giới hạn" />
            <TextField label="Dự kiến số lượt quay" inputMode="numeric" value={expected} onChange={(e) => setExpected(digits(e.target.value))} hint="Chỉ để ước tính chi phí" />
          </FormGrid>
          <div className="rounded-card bg-surface p-3 text-sm" data-testid="budget-info">
            <div>Chi phí kỳ vọng mỗi lượt: <b data-testid="cost-per-spin">{formatVND(bi.perSpin, true)}</b></div>
            <div>Chi phí kỳ vọng cho {Number(digits(expected)) || 0} lượt: <b>{formatVND(bi.expectedSpend, true)}</b>{bi.coversSpins != null && <> · ngân sách đủ khoảng <b>{bi.coversSpins}</b> lượt</>}</div>
            {bi.overBudget && bi.total > 0 && <p role="alert" className="m-0 mt-1 font-semibold text-amber-800" data-testid="budget-warning">Cảnh báo: chi phí kỳ vọng vượt ngân sách tổng. Hết ngân sách chỉ còn ô "Không trúng".</p>}
            {bi.total === 0 && <p className="m-0 mt-1 text-muted">Nhập tổng ngân sách để so sánh.</p>}
          </div>
        </Section>
      )}

      <Section
        title="Giải thưởng"
        hint={d.kind === 'WHEEL' ? `Tổng tỉ lệ hiện tại: ${weightTotal(d)}% (phải bằng 100%, có ít nhất một ô "Không trúng"). Vòng quay ở web chia ô đều, không lộ tỉ lệ.` : 'Mỗi giải có hạng riêng và số người trúng. Tổng người trúng không vượt dải số.'}
      >
        <PrizeEditor kind={d.kind} prizes={d.prizes} onChange={(prizes) => set({ prizes })} errors={errors} locked={locked} />
      </Section>

      <Section title="Lời nhắn hiện cho khách">
        <FormGrid>
          <TextAreaField label="Khi trúng" value={d.win_message} onChange={(e) => set({ win_message: e.target.value })} className="min-h-20" />
          <TextAreaField label="Khi không trúng" value={d.lose_message} onChange={(e) => set({ lose_message: e.target.value })} className="min-h-20" />
        </FormGrid>
      </Section>

      {serverErrors.length > 0 && (
        <div role="alert" className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800" data-testid="form-errors">
          <ul className="m-0 list-disc pl-5">{serverErrors.map((m, i) => <li key={i}>{m}</li>)}</ul>
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" size="lg" loading={save.isPending}>{editing ? 'Lưu thay đổi' : 'Tạo chương trình'}</Button>
        <Button variant="secondary" size="lg" onClick={() => nav(editing ? `/campaigns/${d.id}` : '/campaigns')}>Hủy</Button>
      </div>
    </form>
  )
}

/** /campaigns/new và /campaigns/:id/edit (chỉ OWNER; route đã chặn quyền ở phía giao diện, server là nơi kiểm cuối). */
export function CampaignFormPage() {
  const { id } = useParams()
  const user = useAuth((s) => s.user)
  const cid = id ? Number(id) : null
  const q = useQuery({ queryKey: campaignKeys.one(cid ?? 0), queryFn: () => campaignApi.get(cid!), enabled: cid != null })
  if (!can(user, 'campaignsEdit')) return <ForbiddenPage />
  return (
    <>
      <PageHeader title={cid ? 'Sửa chương trình' : 'Tạo chương trình'} />
      {cid == null ? (
        <CampaignForm initial={emptyDraft('NUMBER')} />
      ) : q.isLoading ? (
        <Spinner />
      ) : q.error || !q.data ? (
        <ErrorState error={q.error} onRetry={() => void q.refetch()} />
      ) : !canEditAnything(q.data.status) ? (
        <Card><p className="m-0">Chương trình đã kết thúc, không sửa được.</p></Card>
      ) : (
        <CampaignForm key={q.data.id} initial={toDraft(q.data)} />
      )}
    </>
  )
}
