import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { Schemas } from '@symai/api'
import { Button } from '../../components/Button'
import { Card, CardHeader } from '../../components/Card'
import { Notice, Toggle } from '../admin/ui'
import { giftApi } from './api'

/** Cờ quà tặng của sản phẩm: promo_excluded (ND100) và is_gift_only. Lưu riêng bằng PATCH /products/{id}. */
export function ProductGiftFlags({ product, editable }: { product: Schemas['Product']; editable: boolean }) {
  const qc = useQueryClient()
  const cur = product as { promo_excluded?: boolean; is_gift_only?: boolean }
  const [flags, setFlags] = useState({ promo_excluded: cur.promo_excluded === true, is_gift_only: cur.is_gift_only === true })
  const [msg, setMsg] = useState<{ tone: 'ok' | 'error'; text: string }>()
  const save = useMutation({
    mutationFn: () => giftApi.patchProduct(product.id!, flags),
    onSuccess: () => {
      setMsg({ tone: 'ok', text: 'Đã lưu cờ khuyến mại của sản phẩm' })
      void qc.invalidateQueries({ queryKey: ['product', product.id] })
      void qc.invalidateQueries({ queryKey: ['admin', 'gift-unit-choices'] })
    },
    onError: (e) => setMsg({ tone: 'error', text: e instanceof Error ? e.message : 'Không lưu được' }),
  })
  const dirty = flags.promo_excluded !== (cur.promo_excluded === true) || flags.is_gift_only !== (cur.is_gift_only === true)
  return (
    <Card data-testid="product-gift-flags">
      <CardHeader title="Khuyến mại & quà tặng" />
      <Toggle
        label="Loại khỏi mọi khuyến mại (promo_excluded)"
        hint="Dùng cho sữa thay thế sữa mẹ dưới 24 tháng (ND100/2014): không tính vào điều kiện, không làm quà, không giảm giá/flash/voucher."
        checked={flags.promo_excluded}
        disabled={!editable}
        onChange={(v) => setFlags((f) => ({ ...f, promo_excluded: v }))}
      />
      <Toggle
        label="Chỉ là hàng quà tặng, không bán lẻ (is_gift_only)"
        hint="Ẩn khỏi tìm kiếm POS và website; vẫn nhập kho, có lô/HSD, xuất FEFO khi tặng."
        checked={flags.is_gift_only}
        disabled={!editable}
        onChange={(v) => setFlags((f) => ({ ...f, is_gift_only: v }))}
      />
      {msg && <div className="mt-2"><Notice tone={msg.tone}>{msg.text}</Notice></div>}
      {editable && (
        <div className="mt-3">
          <Button variant="secondary" loading={save.isPending} disabled={!dirty} onClick={() => save.mutate()}>Lưu cờ khuyến mại</Button>
        </div>
      )}
    </Card>
  )
}
