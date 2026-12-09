import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Link } from 'react-router'
import type { PrizeLookupItem } from '@symai/api'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { FormGrid, TextField } from '../../components/Field'
import { Notice } from '../admin/ui'
import { Modal } from '../pos/Modal'
import { campaignApi } from './api'
import { STATE_LABEL, STATE_TONE, lookupBody, problemMessages } from './logic'

function ItemCard({ it, onChanged }: { it: PrizeLookupItem; onChanged: (state: string) => void }) {
  const [voiding, setVoiding] = useState(false)
  const [reason, setReason] = useState('')
  const [msg, setMsg] = useState<{ tone: 'ok' | 'error'; text: string }>()
  const state = it.state as keyof typeof STATE_LABEL | null
  const fulfill = useMutation({
    mutationFn: () => campaignApi.fulfill(it.kind, it.id),
    onSuccess: (r) => { setMsg({ tone: 'ok', text: 'Đã xác nhận trao giải' }); onChanged(r.state) },
    onError: (e) => setMsg({ tone: 'error', text: problemMessages(e).join('; ') }),
  })
  const doVoid = useMutation({
    mutationFn: () => campaignApi.voidPrize(it.kind, it.id, reason.trim() || undefined),
    onSuccess: (r) => { setMsg({ tone: 'ok', text: 'Đã hủy giải' }); setVoiding(false); onChanged(r.state) },
    onError: (e) => { setMsg({ tone: 'error', text: problemMessages(e).join('; ') }); setVoiding(false) },
  })
  const open = state === 'PENDING_PICKUP' || state === 'WON'
  return (
    <Card data-testid="award-item" className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <b className="text-lg">{it.prize_name ?? 'Không có giải'}</b>
        {state && <Badge tone={STATE_TONE[state]}>{STATE_LABEL[state]}</Badge>}
      </div>
      <dl className="m-0 grid grid-cols-1 gap-1 text-[15px] sm:grid-cols-2">
        <div><dt className="inline text-muted">Chương trình: </dt><dd className="m-0 inline">{it.campaign_name}</dd></div>
        <div><dt className="inline text-muted">SĐT: </dt><dd className="m-0 inline">{it.phone}</dd></div>
        {it.full_name && <div><dt className="inline text-muted">Họ tên: </dt><dd className="m-0 inline">{it.full_name}</dd></div>}
        {it.number_text && <div><dt className="inline text-muted">Số: </dt><dd className="m-0 inline font-bold">{it.number_text}</dd></div>}
        {it.pickup_code && <div><dt className="inline text-muted">Mã nhận quà: </dt><dd className="m-0 inline font-bold tracking-wider">{it.pickup_code}</dd></div>}
      </dl>
      <p className="m-0 text-sm text-muted">Giải giá trị lớn: gọi hoặc nhắn Zalo xác minh người nhận trước khi trao.</p>
      {msg && <Notice tone={msg.tone}>{msg.text}</Notice>}
      {open && (
        <div className="flex flex-wrap gap-2">
          <Button size="lg" loading={fulfill.isPending} onClick={() => fulfill.mutate()}>Xác nhận đã trao</Button>
          <Button variant="secondary" size="lg" onClick={() => setVoiding(true)}>Hủy giải</Button>
        </div>
      )}
      <Modal open={voiding} title="Hủy giải" onClose={() => setVoiding(false)}>
        <div className="flex flex-col gap-3">
          <TextField label="Lý do (ghi vào nhật ký)" value={reason} onChange={(e) => setReason(e.target.value)} />
          <div className="flex gap-2">
            <Button variant="danger" loading={doVoid.isPending} onClick={() => doVoid.mutate()}>Hủy giải</Button>
            <Button variant="secondary" onClick={() => setVoiding(false)}>Không hủy</Button>
          </div>
        </div>
      </Modal>
    </Card>
  )
}

/** Trao giải ở quầy (OWNER, STAFF): tra bằng mã nhận quà, SĐT hoặc số + SĐT rồi xác nhận trao/hủy. */
export function AwardPage() {
  const [query, setQuery] = useState('')
  const [number, setNumber] = useState('')
  const [items, setItems] = useState<PrizeLookupItem[] | null>(null)
  const [err, setErr] = useState('')
  const look = useMutation({
    mutationFn: (b: NonNullable<ReturnType<typeof lookupBody>>) => campaignApi.lookup(b),
    onSuccess: (r) => { setItems(r.items); setErr('') },
    onError: (e) => {
      setItems(null)
      setErr((e as { status?: number }).status === 404 ? 'Không tìm thấy quà phù hợp.' : problemMessages(e).join('; '))
    },
  })
  function submit(ev: React.FormEvent) {
    ev.preventDefault()
    const body = lookupBody(query, number)
    if (!body) return setErr(number.trim() ? 'Nhập số điện thoại hợp lệ kèm số dự thưởng' : 'Nhập mã nhận quà hoặc số điện thoại')
    setErr('')
    look.mutate(body)
  }
  return (
    <>
      <PageHeader title="Trao giải" subtitle="Tra quà của khách bằng mã nhận quà, số điện thoại hoặc số dự thưởng" actions={<Link to="/campaigns" className="inline-flex min-h-11 items-center font-semibold text-brand-700">Về danh sách</Link>} />
      <Card className="mb-4">
        <form onSubmit={submit} noValidate className="flex flex-col gap-3" aria-label="Tra giải">
          <FormGrid>
            <TextField label="Mã nhận quà hoặc số điện thoại" value={query} onChange={(e) => setQuery(e.target.value)} autoCapitalize="characters" />
            <TextField label="Số dự thưởng (tùy chọn, dùng cùng SĐT)" inputMode="numeric" value={number} onChange={(e) => setNumber(e.target.value.replace(/\D/g, ''))} />
          </FormGrid>
          <div><Button type="submit" size="lg" loading={look.isPending}>Tra giải</Button></div>
          {err && <Notice tone="error">{err}</Notice>}
        </form>
      </Card>
      <div className="flex flex-col gap-3" data-testid="award-results">
        {items?.map((it) => (
          <ItemCard key={`${it.kind}-${it.id}`} it={it} onChanged={(state) => setItems((l) => l?.map((x) => (x.kind === it.kind && x.id === it.id ? { ...x, state } : x)) ?? null)} />
        ))}
      </div>
    </>
  )
}
