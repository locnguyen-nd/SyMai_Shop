import { useEffect, useState } from 'react'

const pad = (n: number) => String(n).padStart(2, '0')

/** Đếm ngược flash sale (island nhỏ). Hiển thị theo giờ máy khách, kết thúc → "Đã kết thúc". */
export default function Countdown({ endsAt }: { endsAt: string }) {
  const [left, setLeft] = useState<number | null>(null)
  useEffect(() => {
    const end = Date.parse(endsAt)
    const tick = () => setLeft(Math.max(0, Math.floor((end - Date.now()) / 1000)))
    tick()
    const id = setInterval(tick, 1000)
    return () => clearInterval(id)
  }, [endsAt])
  if (left === null) return <b className="tabular-nums">--:--:--</b>
  if (left === 0) return <b>Đã kết thúc</b>
  const h = Math.floor(left / 3600)
  return (
    <b data-testid="countdown" className="tabular-nums text-brand-800" aria-label={`Còn ${h} giờ ${Math.floor((left % 3600) / 60)} phút`}>
      {pad(h)}:{pad(Math.floor((left % 3600) / 60))}:{pad(left % 60)}
    </b>
  )
}
