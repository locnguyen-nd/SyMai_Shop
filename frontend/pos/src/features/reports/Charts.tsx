import { formatVND } from '../../lib/format'

export interface Bar {
  label: string
  value: number
  /** Giá trị thứ hai (vd. lãi gộp) vẽ chồng, màu khác. */
  value2?: number
}

/** Biểu đồ cột SVG đơn giản (không thư viện). Co giãn theo bề rộng khung; có bảng tóm tắt cho trình đọc màn hình. */
export function BarChart({ data, label }: { data: Bar[]; label: string }) {
  const max = Math.max(1, ...data.map((d) => d.value))
  const W = 600
  const H = 180
  const bw = W / Math.max(data.length, 1)
  return (
    <figure className="m-0">
      <svg viewBox={`0 0 ${W} ${H + 22}`} role="img" aria-label={label} className="h-auto w-full">
        <line x1="0" y1={H} x2={W} y2={H} stroke="#eadfe5" />
        {data.map((d, i) => {
          const h = (d.value / max) * (H - 8)
          const h2 = ((d.value2 ?? 0) / max) * (H - 8)
          const x = i * bw + bw * 0.15
          const w = bw * 0.7
          return (
            <g key={d.label}>
              <title>{`${d.label}: ${formatVND(d.value, true)}`}</title>
              <rect x={x} y={H - h} width={w} height={h} rx="2" fill="#f9a8d4" />
              {d.value2 != null && <rect x={x} y={H - Math.max(h2, 0)} width={w} height={Math.max(h2, 0)} rx="2" fill="#be185d" />}
              {(data.length <= 10 || i % Math.ceil(data.length / 8) === 0) && (
                <text x={x + w / 2} y={H + 16} textAnchor="middle" fontSize="11" fill="#5f5866">{d.label.slice(-5)}</text>
              )}
            </g>
          )
        })}
      </svg>
    </figure>
  )
}

/** Thanh ngang CSS cho top SP / giá trị tồn. */
export function HBars({ rows }: { rows: { label: string; value: number; text: string }[] }) {
  const max = Math.max(1, ...rows.map((r) => r.value))
  return (
    <ul className="m-0 flex list-none flex-col gap-2 p-0">
      {rows.map((r) => (
        <li key={r.label} className="grid grid-cols-[1fr_auto] items-center gap-x-3 gap-y-1">
          <span className="min-w-0 truncate text-[15px]">{r.label}</span>
          <b className="text-[15px]">{r.text}</b>
          <div className="col-span-2 h-2 rounded-full bg-line-soft"><div className="h-2 rounded-full bg-brand-600" style={{ width: `${(r.value / max) * 100}%` }} /></div>
        </li>
      ))}
    </ul>
  )
}
