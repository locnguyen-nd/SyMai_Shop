import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { NAV } from '../../layout/nav'
import { ALWAYS_VISIBLE, parseHidden, serializeHidden } from '../../layout/useHiddenMenu'
import { call, errMsg } from '../admin/http'
import { Card, CardHeader } from '../../components/Card'
import { Button } from '../../components/Button'

/** Bật/tắt từng mục menu quản trị cho cả shop. Chỉ OWNER vào được Cài đặt; Tổng quan và Cài đặt luôn hiện. */
export function MenuTab({ hidden }: { hidden: string | undefined }) {
  const qc = useQueryClient()
  const [off, setOff] = useState(() => parseHidden(hidden))
  const [saved, setSaved] = useState(false)
  const save = useMutation({
    mutationFn: () => call('PUT', '/settings/menu_hidden', { body: { value: serializeHidden(off) } }),
    onSuccess: () => { setSaved(true); qc.setQueryData(['settings-public-menu'], serializeHidden(off)); void qc.invalidateQueries({ queryKey: ['settings'] }); void qc.invalidateQueries({ queryKey: ['settings-public-menu'] }) },
  })
  const toggle = (to: string) => { setSaved(false); setOff((cur) => { const n = new Set(cur); if (n.has(to)) n.delete(to); else n.add(to); return n }) }
  return (
    <Card>
      <CardHeader title="Menu hiển thị" />
      <p className="mt-0 text-muted">Bỏ chọn để ẩn mục khỏi menu của mọi người dùng. Chỉ chủ shop thay đổi được ở đây.</p>
      <ul className="m-0 grid list-none gap-2 p-0 sm:grid-cols-2">
        {NAV.map((n) => {
          const locked = (ALWAYS_VISIBLE as readonly string[]).includes(n.to)
          return (
            <li key={n.to}>
              <label className="flex min-h-11 items-center gap-3 rounded-[10px] border border-line px-3">
                <input type="checkbox" className="size-5 accent-brand-700" checked={locked || !off.has(n.to)} disabled={locked} onChange={() => toggle(n.to)} />
                <span className="flex-1">{n.label}</span>
                {locked && <span className="text-sm text-muted">luôn hiện</span>}
              </label>
            </li>
          )
        })}
      </ul>
      {save.isError && <p role="alert" className="text-red-700">{errMsg(save.error)}</p>}
      {saved && <p role="status" className="text-emerald-800">Đã lưu. Menu cập nhật ngay.</p>}
      <div className="mt-3"><Button loading={save.isPending} onClick={() => save.mutate()}>Lưu menu</Button></div>
    </Card>
  )
}
