import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useParams } from 'react-router'
import type { Campaign, CampaignPrize, NumberRow, SpinRow } from '@symai/api'
import { Badge, Card, CardHeader, ErrorState, PageHeader, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { TextField } from '../../components/Field'
import { Pagination } from '../../components/Pagination'
import { usePager } from '../../lib/usePager'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { formatDateTime, formatVND } from '../../lib/format'
import { Notice, Tabs } from '../admin/ui'
import { Modal } from '../pos/Modal'
import { campaignApi, campaignKeys, downloadNumbersCsv } from './api'
import { KIND_LABEL, PRIZE_KIND_LABEL, STATE_LABEL, STATE_TONE, STATUS_LABEL, STATUS_TONE, csvFileName, nextActions, parseNumbers, pct, problemMessages } from './logic'

const SHOP_URL = 'https://symaishop.com'

function Stat({ label, value, testid }: { label: string; value: string | number; testid?: string }) {
  return (
    <div className="rounded-card bg-surface p-3 text-center">
      <b className="block text-xl" data-testid={testid}>{value}</b>
      <span className="text-sm text-muted">{label}</span>
    </div>
  )
}

function PrizeTable({ prizes, kind }: { prizes: CampaignPrize[]; kind: Campaign['kind'] }) {
  const cols: Column<CampaignPrize>[] = kind === 'NUMBER'
    ? [
        { key: 'r', header: 'Hạng', card: 'aside', cell: (p) => p.rank ?? '—' },
        { key: 'n', header: 'Giải', card: 'title', cell: (p) => p.name },
        { key: 'w', header: 'Số người trúng', align: 'right', cell: (p) => p.winners },
        { key: 'u', header: 'Đã công bố', align: 'right', cell: (p) => `${p.used} / ${p.winners}` },
      ]
    : [
        { key: 'n', header: 'Giải', card: 'title', cell: (p) => p.name },
        { key: 'k', header: 'Loại', card: 'subtitle', cell: (p) => PRIZE_KIND_LABEL[p.kind] },
        { key: 'w', header: 'Tỉ lệ', align: 'right', card: 'aside', cell: (p) => `${p.weight}%` },
        { key: 's', header: 'Đã phát / tồn', align: 'right', cell: (p) => (p.stock == null ? `${p.used} / ∞` : `${p.used} / ${p.stock}`) },
        { key: 'v', header: 'Giá trị', align: 'right', cell: (p) => formatVND(p.value_vnd, true) },
      ]
  return <DataTable label="Giải thưởng" rows={prizes} columns={cols} rowKey={(p) => p.id} empty="Chưa có giải thưởng" />
}

function Overview({ c }: { c: Campaign }) {
  const st = useQuery({ queryKey: campaignKeys.stats(c.id), queryFn: () => campaignApi.stats(c.id), refetchInterval: 30_000 })
  const s = st.data
  return (
    <div className="flex flex-col gap-4">
      <Card>
        <CardHeader title="Thống kê" />
        {st.isLoading ? <Spinner /> : st.error ? <ErrorState error={st.error} onRetry={() => void st.refetch()} /> : s && c.kind === 'NUMBER' ? (
          <div className="grid grid-cols-2 gap-3 md:grid-cols-4" data-testid="stats-number">
            <Stat label="Số đã cấp" value={`${s.numbers_issued ?? 0} / ${s.numbers_total ?? 0}`} testid="stat-issued" />
            <Stat label="Số còn lại" value={s.numbers_remaining ?? 0} />
            <Stat label="Đã công bố trúng" value={s.winners_announced ?? 0} />
            <Stat label="Chờ nhận" value={s.pending_pickup ?? 0} />
            <Stat label="Đã trao" value={s.fulfilled ?? 0} />
            <Stat label="Hết hạn" value={s.expired ?? 0} />
            <Stat label="Đã hủy" value={s.voided ?? 0} />
            <Stat label="IP nghi vấn (≥3 số)" value={s.suspicious_ips ?? 0} />
          </div>
        ) : s ? (
          <div className="grid grid-cols-2 gap-3 md:grid-cols-4" data-testid="stats-wheel">
            <Stat label="Lượt quay" value={s.spins ?? 0} testid="stat-spins" />
            <Stat label="Lượt trúng" value={s.wins ?? 0} />
            <Stat label="Tỉ lệ trúng" value={pct(s.win_rate ?? 0)} />
            <Stat label="Số SĐT tham gia" value={s.distinct_phones ?? 0} />
            <Stat label="Đã chi / ngân sách" value={`${formatVND(s.spent_budget ?? 0, true)} / ${formatVND(s.total_budget ?? 0, true)}`} />
            <Stat label="Chi phí kỳ vọng/lượt" value={formatVND(s.expected_cost_per_spin ?? 0, true)} />
          </div>
        ) : null}
      </Card>
      <Card>
        <CardHeader title="Giải thưởng" />
        <PrizeTable prizes={c.prizes ?? []} kind={c.kind} />
      </Card>
      <Card>
        <CardHeader title="Thông tin" />
        <dl className="m-0 grid grid-cols-1 gap-2 text-[15px] sm:grid-cols-2">
          <div><dt className="text-sm text-muted">Loại</dt><dd className="m-0">{KIND_LABEL[c.kind]}</dd></div>
          <div><dt className="text-sm text-muted">Thời gian</dt><dd className="m-0">{formatDateTime(c.starts_at)} → {formatDateTime(c.ends_at)}</dd></div>
          {c.kind === 'NUMBER' && <div><dt className="text-sm text-muted">Dải số / công bố</dt><dd className="m-0">{c.number_min}–{c.number_max} · {c.announce_at ? formatDateTime(c.announce_at) : 'chưa đặt ngày'}</dd></div>}
          {c.kind === 'WHEEL' && <div><dt className="text-sm text-muted">Điều kiện</dt><dd className="m-0">{c.order_window_hours} giờ · tối đa {c.max_spins_per_phone} lượt/SĐT · {c.channels.join(' + ')}</dd></div>}
          <div><dt className="text-sm text-muted">Số văn bản Sở Công Thương</dt><dd className="m-0">{c.legal_ref ?? '—'}</dd></div>
          <div><dt className="text-sm text-muted">Trang công khai</dt><dd className="m-0 break-all">{SHOP_URL}{c.kind === 'WHEEL' ? '/vong-quay' : '/lay-so'}</dd></div>
        </dl>
      </Card>
    </div>
  )
}

function NumbersTab({ c, canCsv }: { c: Campaign; canCsv: boolean }) {
  const [input, setInput] = useState('')
  const [search, setSearch] = useState('')
  const pager = usePager(search, 25)
  const [msg, setMsg] = useState<{ tone: 'ok' | 'error'; text: string }>()
  const q = useQuery({ queryKey: [...campaignKeys.numbers(c.id, search), pager.cursor ?? '', pager.limit], queryFn: () => campaignApi.numbers(c.id, { search: search || undefined, cursor: pager.cursor, limit: pager.limit }) })
  const cols: Column<NumberRow>[] = [
    { key: 'n', header: 'Số', card: 'title', cell: (r) => <b className="tabular-nums">{r.number_text}</b> },
    { key: 'name', header: 'Họ tên', card: 'subtitle', cell: (r) => r.full_name },
    { key: 'p', header: 'SĐT', cell: (r) => r.phone },
    { key: 't', header: 'Lúc lấy số', cell: (r) => formatDateTime(r.created_at) },
    { key: 'prize', header: 'Giải', cell: (r) => r.prize_name ?? '—' },
    { key: 's', header: 'Trạng thái', card: 'aside', cell: (r) => (r.state ? <Badge tone={STATE_TONE[r.state]}>{STATE_LABEL[r.state]}</Badge> : '—') },
  ]
  return (
    <Card>
      <form className="mb-3 flex flex-wrap items-end gap-2" onSubmit={(e) => { e.preventDefault(); setSearch(input.trim()) }} role="search" aria-label="Tìm số đã cấp">
        <div className="min-w-0 flex-1 sm:max-w-sm"><TextField label="Tìm theo số, SĐT hoặc tên" value={input} onChange={(e) => setInput(e.target.value)} /></div>
        <Button type="submit" variant="secondary">Tìm</Button>
        {canCsv && (
          <Button variant="secondary" onClick={() => downloadNumbersCsv(c.id, csvFileName(c)).then(() => setMsg({ tone: 'ok', text: 'Đã xuất CSV' })).catch((e: Error) => setMsg({ tone: 'error', text: e.message }))}>Xuất CSV</Button>
        )}
      </form>
      {msg && <div className="mb-3"><Notice tone={msg.tone}>{msg.text}</Notice></div>}
      <DataTable label="Số đã cấp" rows={q.data?.items} columns={cols} rowKey={(r) => r.id} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty="Chưa có số nào phù hợp" />
      <Pagination pager={pager} count={q.data?.items.length ?? 0} nextCursor={q.data?.next_cursor} loading={q.isFetching} />
    </Card>
  )
}

function AnnounceTab({ c }: { c: Campaign }) {
  const qc = useQueryClient()
  const prizes = [...(c.prizes ?? [])].sort((a, b) => (a.rank ?? 99) - (b.rank ?? 99))
  const [text, setText] = useState<Record<number, string>>({})
  const [confirm, setConfirm] = useState<{ prize: CampaignPrize; numbers?: number[] } | null>(null)
  const [msg, setMsg] = useState<{ tone: 'ok' | 'error'; text: string }>()
  const [done, setDone] = useState<Record<number, { number_text: string; phone_masked: string; full_name_masked: string }[]>>({})
  const run = useMutation({
    mutationFn: ({ prize, numbers }: { prize: CampaignPrize; numbers?: number[] }) => campaignApi.announce(c.id, numbers ? { prize_id: prize.id, numbers } : { prize_id: prize.id, random: prize.winners }),
    onSuccess: (r) => {
      setDone((x) => ({ ...x, [r.prize_id]: r.winners }))
      setMsg({ tone: 'ok', text: `Đã công bố giải ${r.prize_name}${r.campaign_announced ? '. Chương trình đã công bố đủ mọi giải.' : ''}` })
      setConfirm(null)
      void qc.invalidateQueries({ queryKey: campaignKeys.one(c.id) })
      void qc.invalidateQueries({ queryKey: campaignKeys.stats(c.id) })
    },
    onError: (e) => {
      setMsg({ tone: 'error', text: problemMessages(e).join('; ') })
      setConfirm(null)
    },
  })
  if (!prizes.length) return <Card><p className="m-0 text-muted">Chương trình chưa có giải thưởng.</p></Card>
  return (
    <div className="flex flex-col gap-3">
      {msg && <Notice tone={msg.tone}>{msg.text}</Notice>}
      {prizes.map((p) => {
        const finished = p.used >= p.winners
        const nums = parseNumbers(text[p.id] ?? '')
        const wrongCount = nums != null && nums.length !== p.winners
        return (
          <Card key={p.id} data-testid="announce-prize">
            <CardHeader title={`${p.rank != null ? `Giải ${p.rank}: ` : ''}${p.name}`}>
              <Badge tone={finished ? 'success' : 'warning'}>{finished ? 'Đã công bố' : `Cần ${p.winners} số`}</Badge>
            </CardHeader>
            {finished ? (
              <ul className="m-0 list-none p-0 text-sm" data-testid="announced-winners">
                {(done[p.id] ?? []).map((w) => <li key={w.number_text}><b>{w.number_text}</b> · {w.full_name_masked} · {w.phone_masked}</li>)}
                {!done[p.id] && <li className="text-muted">Xem người trúng ở thẻ "Số đã cấp".</li>}
              </ul>
            ) : (
              <div className="flex flex-col gap-3">
                <TextField
                  label={`Số trúng (${p.winners} số, cách nhau bằng dấu phẩy)`} inputMode="numeric" value={text[p.id] ?? ''} onChange={(e) => setText((x) => ({ ...x, [p.id]: e.target.value }))}
                  error={(text[p.id] ?? '') && nums == null ? 'Chỉ nhập số, cách nhau bằng dấu phẩy' : wrongCount ? `Cần đúng ${p.winners} số` : undefined}
                />
                <div className="flex flex-wrap gap-2">
                  <Button disabled={nums == null || wrongCount} onClick={() => nums && setConfirm({ prize: p, numbers: nums })}>Công bố số đã nhập</Button>
                  <Button variant="secondary" onClick={() => setConfirm({ prize: p })}>Quay ngẫu nhiên {p.winners} số</Button>
                </div>
              </div>
            )}
          </Card>
        )
      })}
      <Modal open={confirm !== null} title="Xác nhận công bố" onClose={() => setConfirm(null)} dismissible={!run.isPending}>
        {confirm && (
          <div className="flex flex-col gap-3">
            <p className="m-0">
              {confirm.numbers ? <>Công bố số <b>{confirm.numbers.join(', ')}</b> trúng giải <b>{confirm.prize.name}</b>?</> : <>Hệ thống chọn ngẫu nhiên <b>{confirm.prize.winners}</b> số trong các số đã cấp cho giải <b>{confirm.prize.name}</b>?</>}
              {' '}Không thể hoàn tác.
            </p>
            <div className="flex gap-2">
              <Button loading={run.isPending} onClick={() => run.mutate(confirm)}>Xác nhận công bố</Button>
              <Button variant="secondary" onClick={() => setConfirm(null)}>Hủy</Button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  )
}

function SpinsTab({ c }: { c: Campaign }) {
  const [input, setInput] = useState('')
  const [phone, setPhone] = useState('')
  const pager = usePager(phone)
  const q = useQuery({ queryKey: [...campaignKeys.spins(c.id, phone), pager.cursor ?? '', pager.limit], queryFn: () => campaignApi.spins(c.id, { phone: phone || undefined, cursor: pager.cursor ? Number(pager.cursor) : undefined, limit: pager.limit }) })
  const cols: Column<SpinRow>[] = [
    { key: 't', header: 'Lúc quay', card: 'subtitle', cell: (r) => formatDateTime(r.created_at) },
    { key: 'p', header: 'SĐT', card: 'title', cell: (r) => r.phone },
    { key: 'o', header: 'Đơn', cell: (r) => r.order_code },
    { key: 'prize', header: 'Giải', cell: (r) => r.prize_name },
    { key: 'code', header: 'Mã', cell: (r) => r.voucher_code ?? r.pickup_code ?? (r.points_granted ? `+${r.points_granted} điểm` : '—') },
    { key: 's', header: 'Trạng thái', card: 'aside', cell: (r) => <Badge tone={STATE_TONE[r.state as keyof typeof STATE_TONE] ?? 'neutral'}>{STATE_LABEL[r.state as keyof typeof STATE_LABEL] ?? r.state}</Badge> },
  ]
  return (
    <Card>
      <form className="mb-3 flex flex-wrap items-end gap-2" onSubmit={(e) => { e.preventDefault(); setPhone(input.trim()) }} role="search" aria-label="Tìm lượt quay">
        <div className="min-w-0 flex-1 sm:max-w-sm"><TextField label="Lọc theo SĐT" inputMode="tel" value={input} onChange={(e) => setInput(e.target.value)} /></div>
        <Button type="submit" variant="secondary">Lọc</Button>
      </form>
      <DataTable label="Lượt quay" rows={q.data?.items} columns={cols} rowKey={(r) => r.id} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty="Chưa có lượt quay nào" />
      <Pagination pager={pager} count={q.data?.items.length ?? 0} nextCursor={q.data?.next_cursor != null ? String(q.data.next_cursor) : null} loading={q.isFetching} />
    </Card>
  )
}

type Tab = 'overview' | 'numbers' | 'announce' | 'spins'

export function CampaignDetailPage() {
  const { id } = useParams()
  const cid = Number(id)
  const user = useAuth((s) => s.user)
  const canEdit = can(user, 'campaignsEdit')
  const qc = useQueryClient()
  const [tab, setTab] = useState<Tab>('overview')
  const [errors, setErrors] = useState<string[]>([])
  const [notice, setNotice] = useState<string>()
  const [confirmEnd, setConfirmEnd] = useState(false)
  const q = useQuery({ queryKey: campaignKeys.one(cid), queryFn: () => campaignApi.get(cid) })

  const act = useMutation({
    mutationFn: (a: 'activate' | 'pause' | 'end') => (a === 'activate' ? campaignApi.activate(cid) : a === 'pause' ? campaignApi.pause(cid) : campaignApi.end(cid)),
    onSuccess: (c, a) => {
      setErrors([])
      setNotice(`${a === 'activate' ? 'Đã kích hoạt' : a === 'pause' ? 'Đã tạm dừng' : 'Đã kết thúc'} "${c.name}"${c.warnings?.length ? `. Cảnh báo: ${c.warnings.join('; ')}` : ''}`)
      setConfirmEnd(false)
      void qc.invalidateQueries({ queryKey: campaignKeys.all })
    },
    onError: (e) => {
      setNotice(undefined)
      setConfirmEnd(false)
      setErrors(problemMessages(e))
    },
  })

  if (q.isLoading) return <Spinner />
  if (q.error || !q.data) return <ErrorState error={q.error} onRetry={() => void q.refetch()} />
  const c = q.data
  const tabs: { key: Tab; label: string }[] = [
    { key: 'overview', label: 'Tổng quan' },
    ...(c.kind === 'NUMBER' ? [{ key: 'numbers' as const, label: 'Số đã cấp' }, ...(canEdit ? [{ key: 'announce' as const, label: 'Công bố giải' }] : [])] : [{ key: 'spins' as const, label: 'Lượt quay' }]),
  ]

  return (
    <>
      <PageHeader
        title={<span className="inline-flex flex-wrap items-center gap-2">{c.name} <Badge tone={STATUS_TONE[c.status]}>{STATUS_LABEL[c.status]}</Badge></span>}
        subtitle={`${KIND_LABEL[c.kind]} · ${formatDateTime(c.starts_at)} → ${formatDateTime(c.ends_at)}`}
        actions={
          <>
            <Link to="/campaigns/award" className="inline-flex min-h-11 items-center rounded-[10px] border border-line bg-white px-4 font-semibold text-ink-2 hover:bg-brand-50">Trao giải</Link>
            {canEdit && c.status !== 'ENDED' && <Link to={`/campaigns/${c.id}/edit`} className="inline-flex min-h-11 items-center rounded-[10px] border border-line bg-white px-4 font-semibold text-ink-2 hover:bg-brand-50">Chỉnh sửa</Link>}
            {canEdit && nextActions(c.status).map((a) =>
              a === 'end' ? (
                <Button key={a} variant="danger" loading={act.isPending && act.variables === a} onClick={() => setConfirmEnd(true)}>Kết thúc</Button>
              ) : (
                <Button key={a} variant={a === 'activate' ? 'primary' : 'secondary'} loading={act.isPending && act.variables === a} onClick={() => act.mutate(a)}>
                  {a === 'activate' ? (c.status === 'PAUSED' ? 'Tiếp tục chạy' : 'Kích hoạt') : 'Tạm dừng'}
                </Button>
              ),
            )}
          </>
        }
      />
      {notice && <div className="mb-3"><Notice tone="ok">{notice}</Notice></div>}
      {errors.length > 0 && (
        <div role="alert" className="mb-3 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800" data-testid="activate-errors">
          <b>Chưa thực hiện được (CAMPAIGN_INVALID hoặc lỗi khác):</b>
          <ul className="m-0 mt-1 list-disc pl-5">{errors.map((m, i) => <li key={i}>{m}</li>)}</ul>
        </div>
      )}
      <Tabs tabs={tabs} value={tab} onChange={setTab} label="Mục của chương trình" />
      {tab === 'overview' && <Overview c={c} />}
      {tab === 'numbers' && <NumbersTab c={c} canCsv={canEdit} />}
      {tab === 'announce' && canEdit && <AnnounceTab c={c} />}
      {tab === 'spins' && <SpinsTab c={c} />}
      <Modal open={confirmEnd} title="Kết thúc chương trình" onClose={() => setConfirmEnd(false)}>
        <div className="flex flex-col gap-3">
          <p className="m-0">Kết thúc "{c.name}"? Khách không lấy số/quay được nữa. Quà đã trúng vẫn nhận được.</p>
          <div className="flex gap-2">
            <Button variant="danger" loading={act.isPending} onClick={() => act.mutate('end')}>Kết thúc chương trình</Button>
            <Button variant="secondary" onClick={() => setConfirmEnd(false)}>Hủy</Button>
          </div>
        </div>
      </Modal>
    </>
  )
}
