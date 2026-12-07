import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { LabelIcon } from '@symai/ui'
import { api } from '../../lib/api'
import { isMissingEndpoint } from '../../lib/apiState'
import { Card, CardHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { errMsg } from '../admin/http'
import { Notice } from '../admin/ui'
import { useLabels } from './api'
import { MAX_LABELS_PER_PRODUCT, toggleLabelId } from './logic'

/**
 * Chọn nhãn cho sản phẩm bằng chip có icon (AC5). Nhãn tự động hiển thị khóa "Tự động theo hạn dùng".
 * Lưu riêng (PUT /admin/products/{id}/labels) nên STAFF cũng gán được dù không sửa được thông tin SP.
 */
export function LabelPicker({ product }: { product?: Schemas['Product'] }) {
  const qc = useQueryClient()
  const labels = useLabels()
  const [picked, setPicked] = useState<number[] | null>(null)
  const [msg, setMsg] = useState<{ tone: 'ok' | 'error'; text: string }>()
  const all = useMemo(() => (labels.data ?? []).filter((l) => l.is_active !== false).sort((a, b) => (a.sort_order ?? 0) - (b.sort_order ?? 0)), [labels.data])
  const have = new Set((product?.labels ?? []).map((l) => l.code))
  const auto = all.filter((l) => l.kind === 'AUTO_FAR_EXPIRY')
  const manual = all.filter((l) => l.kind !== 'AUTO_FAR_EXPIRY')
  const initial = manual.filter((l) => have.has(l.code)).map((l) => l.id!)
  const selected = picked ?? initial
  const autoOn = auto.filter((l) => have.has(l.code)).length

  const save = useMutation({
    mutationFn: () => unwrap(api.PUT('/admin/products/{id}/labels', { params: { path: { id: product!.id! } }, body: { label_ids: selected } })),
    onSuccess: () => {
      setMsg({ tone: 'ok', text: 'Đã lưu nhãn sản phẩm' })
      setPicked(null)
      void qc.invalidateQueries({ queryKey: ['products'] })
      void qc.invalidateQueries({ queryKey: ['product', product!.id] })
      void qc.invalidateQueries({ queryKey: ['labels'] })
    },
    onError: (e) => setMsg({ tone: 'error', text: errMsg(e) }),
  })

  if (isMissingEndpoint(labels.error)) return null
  const dirty = picked !== null && JSON.stringify([...picked].sort()) !== JSON.stringify([...initial].sort())
  return (
    <Card>
      <CardHeader title="Nhãn hiển thị trên web" />
      {!product?.id ? (
        <p className="m-0 text-sm text-muted">Lưu sản phẩm trước, sau đó gán nhãn ở đây.</p>
      ) : labels.isLoading ? (
        <p className="m-0 text-sm text-muted">Đang tải nhãn…</p>
      ) : (
        <div className="flex flex-col gap-3">
          <div role="group" aria-label="Chọn nhãn" className="flex flex-wrap gap-2">
            {manual.map((l) => {
              const on = selected.includes(l.id!)
              return (
                <button
                  key={l.id}
                  type="button"
                  aria-pressed={on}
                  onClick={() => {
                    const next = toggleLabelId(selected, l.id!, autoOn)
                    if (next === null) return setMsg({ tone: 'error', text: `Mỗi sản phẩm tối đa ${MAX_LABELS_PER_PRODUCT} nhãn` })
                    setMsg(undefined)
                    setPicked(next)
                  }}
                  className={`inline-flex min-h-11 items-center gap-2 rounded-full border-2 px-3 text-[15px] ${on ? 'border-brand-700 bg-brand-50 font-semibold' : 'border-line bg-white hover:bg-brand-50'}`}
                >
                  <LabelIcon label={l} size={24} variant="soft" />
                  {l.name}
                  {on && <span aria-hidden>✓</span>}
                </button>
              )
            })}
            {auto.map((l) => (
              <span
                key={l.id}
                role="img"
                aria-label={`${l.name}: Tự động theo hạn dùng${have.has(l.code) ? ' (đang áp dụng)' : ''}`}
                className={`inline-flex min-h-11 items-center gap-2 rounded-full border-2 border-dashed border-line px-3 text-[15px] text-muted ${have.has(l.code) ? 'bg-emerald-50' : 'bg-line-soft'}`}
              >
                <LabelIcon label={l} size={24} variant="soft" />
                {l.name}
                <span aria-hidden>🔒</span>
                <span className="text-sm">Tự động theo hạn dùng</span>
              </span>
            ))}
          </div>
          {msg && <Notice tone={msg.tone}>{msg.text}</Notice>}
          <div><Button onClick={() => save.mutate()} disabled={!dirty} loading={save.isPending}>Lưu nhãn</Button></div>
        </div>
      )}
    </Card>
  )
}
