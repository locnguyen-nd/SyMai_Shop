import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Card, CardHeader } from '../../components/Card'
import { DataTable, type Column } from '../../components/DataTable'
import { SelectField, TextField } from '../../components/Field'
import { formatVND } from '../../lib/format'
import { listOf } from '../../lib/listOf'
import { call } from '../admin/http'
import { ApiGate } from './ApiGate'
import { monthStartVN, todayVN } from './cashLogic'
import { ACCOUNT_LABEL, SOURCE_LABEL, type Account, type AccountBalance, type CashbookReport, type NetProfitMonth, type SourceTotal } from './types'

const srcCols: Column<SourceTotal>[] = [
  { key: 'src', header: 'Nguồn', cell: (r) => SOURCE_LABEL[r.source] ?? r.source, card: 'title' },
  { key: 'in', header: 'Thu', align: 'right', cell: (r) => <span className="text-emerald-700">{formatVND(r.total_in)}</span> },
  { key: 'out', header: 'Chi', align: 'right', cell: (r) => <span className="text-red-700">{formatVND(r.total_out)}</span> },
]

/** Sổ quỹ CASH/BANK theo kỳ: số dư đầu kỳ, thu, chi, cuối kỳ + tổng theo nguồn (GET /reports/cashbook). */
export function LedgerTab() {
  const [account, setAccount] = useState<Account | ''>('')
  const [from, setFrom] = useState(monthStartVN())
  const [to, setTo] = useState(todayVN())
  const q = useQuery({
    queryKey: ['cashbook', account, from, to],
    enabled: !!from && !!to && from <= to,
    queryFn: () => call<CashbookReport>('GET', `/reports/cashbook?from=${from}&to=${to}${account ? `&account=${account}` : ''}`),
  })
  const accounts = (q.data?.accounts ?? []) as AccountBalance[]
  const sources = (q.data?.by_source ?? []) as SourceTotal[]
  return (
    <ApiGate error={q.error}>
      <div className="mb-3 grid grid-cols-1 gap-3 sm:grid-cols-3">
        <SelectField label="Quỹ" value={account} onChange={(e) => setAccount(e.target.value as Account | '')}>
          <option value="">Cả hai quỹ</option>
          {(['CASH', 'BANK'] as const).map((a) => <option key={a} value={a}>{ACCOUNT_LABEL[a]}</option>)}
        </SelectField>
        <TextField label="Từ ngày" type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
        <TextField label="Đến ngày" type="date" value={to} onChange={(e) => setTo(e.target.value)} error={from > to ? 'Đến ngày phải sau từ ngày' : undefined} />
      </div>
      <div className="mb-4 grid grid-cols-1 gap-3 md:grid-cols-2">
        {q.isLoading && <Card><p className="m-0 text-muted">Đang tải…</p></Card>}
        {accounts.map((a) => (
          <Card key={a.account}>
            <CardHeader title={ACCOUNT_LABEL[a.account]} />
            <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
              <div><p className="m-0 text-sm text-muted">Đầu kỳ</p><p className="m-0 text-lg font-bold" data-testid={`cb-opening-${a.account}`}>{formatVND(a.opening, true)}</p></div>
              <div><p className="m-0 text-sm text-muted">Thu</p><p className="m-0 text-lg font-semibold text-emerald-700">{formatVND(a.total_in, true)}</p></div>
              <div><p className="m-0 text-sm text-muted">Chi</p><p className="m-0 text-lg font-semibold text-red-700">{formatVND(a.total_out, true)}</p></div>
              <div><p className="m-0 text-sm text-muted">Cuối kỳ</p><p className="m-0 text-lg font-bold" data-testid={`cb-closing-${a.account}`}>{formatVND(a.closing, true)}</p></div>
            </div>
          </Card>
        ))}
      </div>
      <DataTable label="Thu chi theo nguồn" rows={q.data ? sources : undefined} columns={srcCols} rowKey={(r) => r.source} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty="Không có phát sinh trong kỳ" />
    </ApiGate>
  )
}

const monthLabel = (m: string) => `Tháng ${m.slice(5, 7)}/${m.slice(0, 4)}`
const profitCols: Column<NetProfitMonth>[] = [
  { key: 'm', header: 'Tháng', cell: (r) => monthLabel(r.month), card: 'title' },
  { key: 'g', header: 'Lãi gộp (theo lô)', align: 'right', cell: (r) => formatVND(r.gross_profit) },
  { key: 'o', header: 'Thu khác', align: 'right', cell: (r) => formatVND(r.other_income) },
  { key: 'x', header: 'Chi phí', align: 'right', cell: (r) => formatVND(r.opex) },
  { key: 'n', header: 'Lãi thực', align: 'right', card: 'aside', cell: (r) => <b className={r.net_profit < 0 ? 'text-red-700' : 'text-emerald-700'}>{formatVND(r.net_profit, true)}</b> },
]

/** Lãi thực = lãi gộp theo lô + thu khác − chi phí (trả NCC không tính). */
export function ProfitTab() {
  const q = useQuery({ queryKey: ['net-profit'], queryFn: async () => listOf(await call<NetProfitMonth[] | { items: NetProfitMonth[] }>('GET', '/reports/net-profit')) })
  return (
    <ApiGate error={q.error}>
      <Card>
        <CardHeader title="Lãi thực theo tháng" />
        <p className="mb-3 mt-0 text-sm text-muted">Lãi thực = lãi gộp theo lô + thu khác − chi phí. Tiền trả NCC không tính vì giá vốn đã nằm trong lãi gộp; rút vốn/chuyển quỹ không tính.</p>
        <DataTable label="Lãi thực theo tháng" rows={q.data} columns={profitCols} rowKey={(r) => r.month} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty="Chưa có dữ liệu" />
      </Card>
    </ApiGate>
  )
}
