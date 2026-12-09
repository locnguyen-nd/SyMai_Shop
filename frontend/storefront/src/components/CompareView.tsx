import { useStore } from '@nanostores/react'
import { useEffect, useState } from 'react'
import { MAX_COMPARE, compareList, removeCompare } from '../lib/compare'
import { AGE_LABELS, formatVND } from '../lib/format'

/** Trang so sánh: bảng thuộc tính của tối đa 3 SP, tô đậm giá thấp nhất. */
export default function CompareView() {
  const list = useStore(compareList)
  const [ready, setReady] = useState(false)
  useEffect(() => setReady(true), [])
  if (!ready) return <div className="min-h-[40vh]" aria-busy="true" />
  if (list.length === 0)
    return (
      <div className="flex flex-col items-center gap-3 rounded-xl bg-white p-8 text-center">
        <p className="m-0 text-lg font-semibold">Chưa có sản phẩm để so sánh</p>
        <p className="m-0 text-sm text-muted">Bấm nút ⇄ trên sản phẩm để thêm (tối đa {MAX_COMPARE} sản phẩm).</p>
        <a href="/danh-muc" className="btn btn-primary">
          Xem sản phẩm
        </a>
      </div>
    )
  const minPrice = Math.min(...list.map((x) => x.price))
  const rows: { label: string; cell: (x: (typeof list)[number]) => React.ReactNode }[] = [
    { label: 'Giá', cell: (x) => (
      <span className="flex flex-col">
        <b className={x.price === minPrice && list.length > 1 ? 'text-mint-700' : 'text-brand-800'}>{formatVND(x.price)}</b>
        <span className="text-xs text-muted">/ {x.unit_name}</span>
        {x.compare_at && x.compare_at > x.price && <s className="text-xs text-muted">{formatVND(x.compare_at)}</s>}
      </span>
    ) },
    { label: 'Hãng', cell: (x) => x.brand || '—' },
    { label: 'Quy cách', cell: (x) => x.size_label || '—' },
    { label: 'Độ tuổi', cell: (x) => (x.age_ranges.length ? x.age_ranges.map((a) => AGE_LABELS[a] ?? a).join(', ') : '—') },
    { label: 'Hạn dùng', cell: (x) => x.far_expiry_label || '—' },
    { label: 'Ưu đãi', cell: (x) => (x.labels.length || x.gifts.length ? [...x.labels, ...x.gifts].join(' · ') : '—') },
    { label: 'Tình trạng', cell: (x) => (x.in_stock ? <span className="text-mint-700">Còn hàng</span> : <span className="text-red-700">Hết hàng</span>) },
  ]
  return (
    <div className="overflow-x-auto rounded-2xl border border-line-soft bg-white" data-testid="compare-table">
      <table className="w-full min-w-[520px] border-collapse text-left text-sm">
        <thead>
          <tr>
            <th scope="col" className="w-24 p-2" />
            {list.map((x) => (
              <th key={x.slug} scope="col" className="p-2 align-top">
                <a href={`/san-pham/${x.slug}`} className="flex flex-col gap-1.5 text-ink no-underline">
                  <img src={x.image} alt="" width={96} height={96} className="h-24 w-24 rounded-xl bg-brand-50 object-cover" />
                  <span className="line-clamp-3 font-semibold leading-5">{x.name}</span>
                </a>
                <button type="button" className="min-h-11 text-sm text-red-700" onClick={() => removeCompare(x.slug)}>
                  Bỏ<span className="sr-only"> {x.name}</span>
                </button>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.label} className="border-t border-line-soft">
              <th scope="row" className="p-2 font-medium text-muted">{r.label}</th>
              {list.map((x) => (
                <td key={x.slug} className="p-2 align-top">{r.cell(x)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
