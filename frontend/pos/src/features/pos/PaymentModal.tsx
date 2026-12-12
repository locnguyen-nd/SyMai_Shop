import { useEffect, useMemo, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ApiError, newIdempotencyKey, unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { call } from '../admin/http'
import { formatVND } from '../../lib/format'
import { useAuth } from '../../auth/store'
import { Button } from '../../components/Button'
import { TextField } from '../../components/Field'
import { Spinner } from '../../components/Card'
import { PrintReceipt } from '../../components/receipt/Receipt'
import { ReceiptActions } from './ReceiptActions'
import { usePrintReceipt } from '../../lib/usePrint'
import { QrImage } from '../../components/receipt/QrImage'
import { useWheelInvite } from '../campaigns/useWheelInvite'
import { Toggle } from '../admin/ui'
import { BuyerFields, EMPTY_BUYER, buyerErrors, type BuyerDraft } from '../einvoice/BuyerFields'
import { EinvoiceChip } from '../einvoice/EinvoiceChip'
import { InvoiceActions } from '../einvoice/InvoiceViewer'
import { useEinvoiceMode, useOrderEinvoice } from '../einvoice/api'
import { waitForInvoice } from '../einvoice/useInvoiceForReceipt'
import { buildReceiptData, type ReceiptData } from '../../components/receipt/receiptData'
import type { PaperSize } from '../../components/receipt/config'
import type { CartCustomer, CartLine } from './cartStore'
import { Modal } from './Modal'
import { stockMessages } from './stockMessages'
import { APPROVAL_REASON, PinDialog, type ApprovalAction } from './PinDialog'
import {
  buildPayments, canUseDebt, cashChange, debtNeedsApproval, discountNeedsApproval, parseMoney, suggestCash,
  type PaymentPlan, type Totals,
} from './money'

import { GIFT_TOKEN_TTL_MS, giftQtyGiven, needsGiftApproval, toOverrides, type DisplayGift, type GiftChoices } from './giftLogic'

type Order = Schemas['Order']
export type PayMode = 'CASH' | 'BANK' | 'DEBT' | 'MIXED'

/** Ảnh chụp giỏ lúc mở modal — không đổi trong suốt phiên thanh toán (để Idempotency-Key khớp nội dung). */
export interface PaySession {
  id: number
  mode: PayMode
  lines: CartLine[]
  customer: CartCustomer | null
  orderDiscount: number
  note: string
  totals: Totals
  /** Lựa chọn bỏ/đổi quà tặng (đã duyệt PIN OWNER lúc chọn) → gửi gift_overrides. */
  giftChoices?: GiftChoices
  /** Quà hiển thị trong cửa sổ thanh toán (đã gồm trạng thái bỏ/đổi). */
  gifts?: DisplayGift[]
}

const PRINT_KEY = 'symai.pos.print'
type PrintPref = PaperSize | 'NONE'
const readPref = (): PrintPref => {
  const v = localStorage.getItem(PRINT_KEY)
  return v === 'K58' || v === 'NONE' ? v : 'K80'
}

const MODES: { id: PayMode; label: string; key?: string }[] = [
  { id: 'CASH', label: 'Tiền mặt', key: 'F8' },
  { id: 'BANK', label: 'Chuyển khoản', key: 'F9' },
  { id: 'DEBT', label: 'Ghi nợ', key: 'F10' },
  { id: 'MIXED', label: 'Kết hợp' },
]

type PayError =
  | { kind: 'network' }
  | { kind: 'stock'; items: string[] }
  | { kind: 'other'; message: string }

interface Props {
  session: PaySession | null
  /** Đơn đã tạo xong → xóa giỏ. */
  onPaid: (order: Order) => void
  onClose: () => void
  /** Server báo PRICE_CHANGED → cha cập nhật giá giỏ rồi đóng modal. */
  onPriceChanged: () => void
}

export function PaymentModal({ session, onPaid, onClose, onPriceChanged }: Props) {
  const [locked, setLocked] = useState(false)
  return (
    <Modal open={session !== null} title="Thanh toán" onClose={onClose} dismissible={!locked} wide>
      {session && <PayForm key={session.id} session={session} onPaid={onPaid} onClose={onClose} onPriceChanged={onPriceChanged} onBusy={setLocked} />}
    </Modal>
  )
}

function PayForm({
  session,
  onPaid,
  onClose,
  onPriceChanged,
  onBusy,
}: { session: PaySession; onBusy: (b: boolean) => void } & Omit<Props, 'session'>) {
  const user = useAuth((s) => s.user)
  const { totals, customer, lines } = session
  const total = totals.total

  const [mode, setMode] = useState<PayMode>(session.mode)
  const [received, setReceived] = useState('')
  const [mix, setMix] = useState({ cash: '', transfer: '', debt: '', received: '' })
  const [transferReceived, setTransferReceived] = useState(false)
  const [phase, setPhase] = useState<'edit' | 'submitting' | 'done'>('edit')
  const [error, setError] = useState<PayError | null>(null)
  const [order, setOrder] = useState<Order | null>(null)
  const [pin, setPin] = useState<ApprovalAction | null>(null)
  const [paper, setPaper] = useState<PrintPref>(readPref)
  const [printing, setPrinting] = useState<PaperSize | null>(null)
  const [printMsg, setPrintMsg] = useState<{ ok: boolean; text: string } | null>(null)
  const printOrder = usePrintReceipt()
  // Hóa đơn điện tử: ALL = luôn xuất (thông tin người mua tùy chọn); ON_REQUEST = bật khi khách yêu cầu.
  const einvMode = useEinvoiceMode().data ?? 'OFF'
  const [invWanted, setInvWanted] = useState(false)
  const [buyer, setBuyer] = useState<BuyerDraft>(EMPTY_BUYER)
  const [billInv, setBillInv] = useState<ReceiptData['einvoice']>(null)
  const willInvoice = einvMode === 'ALL' || (einvMode === 'ON_REQUEST' && invWanted)
  const buyerBad = willInvoice && Object.keys(buyerErrors(buyer)).length > 0
  const [receiptPaper, setReceiptPaper] = useState<PaperSize>(() => (readPref() === 'K58' ? 'K58' : 'K80'))

  // Idempotency-Key: mới mỗi lần mở modal; giữ nguyên khi lỗi mạng/timeout; đổi sau lỗi nghiệp vụ (đơn chắc chắn chưa tạo).
  const keyRef = useRef(newIdempotencyKey())
  // BR-08: mã đơn/nội dung CK do server cấp ở /pos/vietqr (bỏ trống ref lần đầu); đổi số tiền = gọi lại cùng ref; checkout gửi order_ref.
  const qrRef = useRef<string | null>(null)
  const [qrEpoch, setQrEpoch] = useState(0)
  // Mỗi action duyệt (DISCOUNT_OVER_LIMIT / DEBT_OVER_LIMIT / BELOW_COST) cần 1 token riêng, dùng 1 lần, TTL 2 phút.
  const approvalRef = useRef<Map<string, { token: string; at: number }>>(new Map())
  const pendingActions = useRef<ApprovalAction[]>([])
  const freshTokens = () => [...approvalRef.current.values()].filter((a) => Date.now() - a.at < 100_000).map((a) => a.token)
  const [sentCash, setSentCash] = useState<number | null>(null)
  // Token GIFT_REMOVE gửi riêng trong gift_overrides (không đưa vào approval_token(s) để tránh dùng 2 lần).
  const giftChoices = session.giftChoices ?? {}
  const hasGiftChoices = Object.keys(giftChoices).length > 0
  const giftTokenRef = useRef<{ token: string; at: number } | null>(null)
  const giftTokenFresh = () => (giftTokenRef.current ? Date.now() - giftTokenRef.current.at < GIFT_TOKEN_TTL_MS : Object.values(giftChoices).every((c) => Date.now() - c.at < GIFT_TOKEN_TTL_MS))

  const plan: PaymentPlan = useMemo(() => {
    if (mode === 'CASH') return { cash: total, transfer: 0, debt: 0, cashReceived: received ? parseMoney(received) : total }
    if (mode === 'BANK') return { cash: 0, transfer: total, debt: 0 }
    if (mode === 'DEBT') return { cash: 0, transfer: 0, debt: total }
    const cash = parseMoney(mix.cash)
    return { cash, transfer: parseMoney(mix.transfer), debt: parseMoney(mix.debt), cashReceived: mix.received ? parseMoney(mix.received) : cash }
  }, [mode, received, mix, total])

  const check = buildPayments(plan, total)
  const debtBlocked = plan.debt > 0 && !canUseDebt(customer)
  const needsTransferConfirm = mode === 'MIXED' && plan.transfer > 0 && !transferReceived
  const change = plan.cash > 0 ? cashChange(plan.cash, plan.cashReceived ?? plan.cash) : 0
  const discountOver = !!user && discountNeedsApproval(lines, session.orderDiscount, user.max_discount_pct ?? 0)
  const debtOver = !!user && user.role !== 'OWNER' && debtNeedsApproval(customer, plan.debt)
  const showQr = (mode === 'BANK' || mode === 'MIXED') && (mode === 'BANK' ? total : plan.transfer) > 0
  const qrAmount = mode === 'BANK' ? total : plan.transfer

  const qr = useQuery({
    queryKey: ['pos-vietqr', qrAmount, qrEpoch],
    queryFn: async () => {
      const r = await unwrap(api.POST('/pos/vietqr', { body: { amount: qrAmount, ...(qrRef.current ? { ref: qrRef.current } : {}) } }))
      qrRef.current = r.ref ?? qrRef.current
      return r
    },
    enabled: showQr,
    staleTime: Infinity,
    retry: 1,
  })

  // Chờ tiền về: hỏi server mỗi 3s xem CK có nội dung = mã đơn đã vào ngân hàng chưa (đơn chỉ được tạo sau khi hoàn tất,
  // nên giao dịch về sớm nằm ở "CK chưa gán" và được ghép khi tạo đơn). Đủ tiền -> tự xác nhận (BANK: tự hoàn tất đơn).
  const waitingTransfer = phase === 'edit' && showQr && !!qr.data && !transferReceived
  const transferStatus = useQuery({
    queryKey: ['pos-vietqr-status', qr.data?.ref, qr.data?.amount],
    enabled: waitingTransfer && !!qr.data?.ref,
    refetchInterval: 3000,
    refetchIntervalInBackground: true,
    retry: false,
    queryFn: () => call<{ received: number; amount: number; paid: boolean }>('GET', `/pos/vietqr/${qr.data!.ref}/status`),
  })
  const autoConfirmed = useRef<string | null>(null)
  useEffect(() => {
    const ref = qr.data?.ref
    if (!waitingTransfer || !ref || !transferStatus.data?.paid || autoConfirmed.current === ref) return
    autoConfirmed.current = ref
    setTransferReceived(true)
    if (mode === 'BANK') submitAfterConfirm()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [waitingTransfer, transferStatus.data?.paid, qr.data?.ref])

  // <dialog>.showModal() tự focus nút đầu tiên → đưa focus về ô tiền khách đưa (gõ số + Enter ngay).
  const cashRef = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (mode !== 'CASH' || phase !== 'edit') return
    const t = window.setTimeout(() => cashRef.current?.focus(), 30)
    return () => window.clearTimeout(t)
  }, [mode, phase])

  // F8/F9/F10 đổi hình thức ngay trong modal (desktop).
  useEffect(() => {
    if (phase !== 'edit') return
    const onKey = (e: KeyboardEvent) => {
      const m = { F8: 'CASH', F9: 'BANK', F10: 'DEBT' }[e.key] as PayMode | undefined
      if (!m) return
      e.preventDefault()
      setMode(m)
      setTransferReceived(false)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [phase])

  // Tự in khi xong (nếu chọn khổ giấy). window.print() chặn đến khi đóng hộp thoại in.
  useEffect(() => {
    if (!printing) return
    const id = requestAnimationFrame(() => {
      try {
        window.print()
      } finally {
        setPrinting(null)
      }
    })
    return () => cancelAnimationFrame(id)
  }, [printing])

  const wheelInvite = useWheelInvite()
  const receipt = useMemo(
    () =>
      order
        ? buildReceiptData(order, {
            cashier: user?.full_name ?? '',
            cashReceived: sentCash,
            debtBefore: customer ? customer.debt_balance : null,
            wheelInvite,
            einvoice: billInv,
          })
        : null,
    [order, user, customer, sentCash, wheelInvite, billInv],
  )

  /** In qua máy in đã cấu hình (Agent/BLE/RawBT); loại Trình duyệt hoặc chưa cấu hình → hộp thoại in. */
  async function doPrint(size: PaperSize, orderId = order?.id) {
    setReceiptPaper(size)
    if (!orderId) return setPrinting(size)
    const r = await printOrder(orderId)
    if (!r.ok) setPrintMsg({ ok: false, text: `${r.message}. Bấm "In hóa đơn" để thử lại.` })
    else if (r.needsBrowserPrint) { setPrintMsg(null); setPrinting(size) }
    else setPrintMsg({ ok: true, text: r.message })
  }

  async function send(tokens: string[] = freshTokens()) {
    if (!check.ok) return
    setPhase('submitting')
    onBusy(true)
    setError(null)
    const sendsOrderRef = plan.transfer > 0 && !!qrRef.current
    setSentCash(plan.cash > 0 ? (plan.cashReceived ?? plan.cash) : null)
    const body: Schemas['PosOrderInput'] & { gift_overrides?: ReturnType<typeof toOverrides> } = {
      customer_id: customer?.id ?? null,
      items: lines.map((l) => ({ unit_id: l.unit_id, qty: l.qty, unit_price: l.price, discount_amount: Math.min(l.discount, l.price * l.qty) })),
      order_discount: totals.orderDiscount,
      payments: check.payments,
      ...(hasGiftChoices ? { gift_overrides: toOverrides(giftChoices, giftTokenRef.current?.token || undefined) } : {}),
      ...(tokens.length === 1 ? { approval_token: tokens[0] } : {}),
      ...(tokens.length > 1 ? { approval_tokens: tokens } : {}),
      ...(session.note.trim() ? { note: session.note.trim() } : {}),
      ...(sendsOrderRef ? { order_ref: qrRef.current! } : {}),
      ...(einvMode !== 'OFF'
        ? { einvoice: { wanted: willInvoice, ...(buyer.name.trim() ? { buyer_name: buyer.name.trim() } : {}), ...(buyer.tax_code.trim() ? { tax_code: buyer.tax_code.trim() } : {}), ...(buyer.address.trim() ? { address: buyer.address.trim() } : {}), ...(buyer.email.trim() ? { email: buyer.email.trim() } : {}) } }
        : {}),
    }
    try {
      // Timeout 15s: coi như lỗi mạng (giữ key để thử lại không tạo trùng).
      const created = await Promise.race([
        unwrap(
          api.POST('/pos/orders', {
            params: { header: { 'Idempotency-Key': keyRef.current } },
            body,
          }),
        ),
        new Promise<never>((_, reject) => window.setTimeout(() => reject(new ApiError(0, { title: 'Hết thời gian chờ' })), 15_000)),
      ])
      setOrder(created)
      setPhase('done')
      onBusy(false)
      onPaid(created)
      localStorage.setItem(PRINT_KEY, paper)
      if (paper !== 'NONE') {
        // Chờ tối đa 3s để in số hóa đơn lên bill; quá hạn vẫn in, in lại sẽ có số.
        void (async () => {
          if (willInvoice && created.id) setBillInv(await waitForInvoice(created.id))
          await doPrint(paper, created.id)
        })()
      }
    } catch (e) {
      onBusy(false)
      setPhase('edit')
      const err = e instanceof ApiError ? e : new ApiError(0)
      // Lỗi mạng / timeout / 5xx: không biết đơn đã tạo chưa → GIỮ key để bấm lại không tạo trùng.
      if (err.status === 0 || err.status >= 500) {
        setError({ kind: 'network' })
        return
      }
      keyRef.current = newIdempotencyKey()
      if (err.code === 'APPROVAL_REQUIRED' || err.code === 'DEBT_LIMIT_EXCEEDED') {
        // Backend: meta.actions = các action còn thiếu token (một đơn có thể cần nhiều action).
        // Spec 0.6.1: meta.action (1 action); backend cũ trả meta.actions[] (giữ tương thích 1 phiên bản).
        const meta = err.problem?.meta
        if (needsGiftApproval(meta)) giftTokenRef.current = { token: '', at: 0 }
        const legacy = Array.isArray(meta?.actions) ? (meta.actions as string[]) : undefined
        const wanted = (legacy ?? [meta?.action ?? (err.code === 'DEBT_LIMIT_EXCEEDED' ? 'DEBT_OVER_LIMIT' : 'DISCOUNT_OVER_LIMIT')]).filter(
          (a): a is ApprovalAction => a in APPROVAL_REASON,
        )
        for (const a of wanted) approvalRef.current.delete(a)
        pendingActions.current = wanted.slice(1)
        if (wanted.length) setPin(wanted[0])
        else setError({ kind: 'other', message: err.message || 'Cần quản lý duyệt' })
      } else if (err.code === 'INSUFFICIENT_STOCK' || err.code === 'OUT_OF_STOCK') {
        // Spec 0.6.1: meta.lines[] = MỌI dòng lỗi (theo đơn vị bán của dòng). Backend cũ: meta.{product_id,requested,available}.
        setError({ kind: 'stock', items: stockMessages(err.problem?.meta, lines, err.message) })
      } else if (err.code === 'PRICE_CHANGED') {
        onPriceChanged()
      } else if (err.code === 'CONFLICT' && body.order_ref) {
        // Mã QR hết hạn (30') / đã dùng: bỏ ref cũ, cấp QR mới.
        qrRef.current = null
        setQrEpoch((n) => n + 1)
        setError({ kind: 'other', message: 'Mã QR đã hết hạn nên đã tạo mã mới. Cho khách quét lại mã mới rồi bấm Hoàn tất.' })
      } else {
        setError({ kind: 'other', message: err.message || 'Không tạo được đơn' })
      }
    }
  }

  function submit() {
    if (phase !== 'edit' || !check.ok || debtBlocked || needsTransferConfirm) return
    const need: ApprovalAction[] = []
    if (discountOver && !hasApproval('DISCOUNT_OVER_LIMIT')) need.push('DISCOUNT_OVER_LIMIT')
    if (debtOver && !hasApproval('DEBT_OVER_LIMIT')) need.push('DEBT_OVER_LIMIT')
    if (hasGiftChoices && !giftTokenFresh()) need.push('GIFT_REMOVE')
    if (need.length) {
      pendingActions.current = need.slice(1)
      setPin(need[0])
      return
    }
    void send(freshTokens())
  }

  function hasApproval(a: string) {
    const x = approvalRef.current.get(a)
    return !!x && Date.now() - x.at < 100_000
  }

  function fill(field: 'cash' | 'transfer' | 'debt') {
    const others = (['cash', 'transfer', 'debt'] as const).filter((f) => f !== field).reduce((s, f) => s + parseMoney(mix[f]), 0)
    setMix((m) => ({ ...m, [field]: String(Math.max(0, total - others)) }))
  }

  const busy = phase === 'submitting'
  const submitLabel = paper !== 'NONE' ? 'Hoàn tất & In' : 'Hoàn tất'

  // Gọi submit sau khi state transferReceived đã cập nhật: BANK không cần chờ vì check.ok không phụ thuộc nó.
  function submitAfterConfirm() {
    const need: ApprovalAction[] = []
    if (discountOver && !hasApproval('DISCOUNT_OVER_LIMIT')) need.push('DISCOUNT_OVER_LIMIT')
    if (hasGiftChoices && !giftTokenFresh()) need.push('GIFT_REMOVE')
    if (need.length) {
      pendingActions.current = need.slice(1)
      setPin(need[0])
      return
    }
    void send(freshTokens())
  }

  // ---------- Đã xong ----------
  if (phase === 'done' && order && receipt) {
    return (
      <div className="flex flex-col gap-4">
        <div role="status" className="flex flex-col gap-1 rounded-xl bg-emerald-50 p-4 text-emerald-800">
          <b className="text-xl">Đã thanh toán · {order.code}</b>
          {willInvoice && <DoneInvoice orderId={order.id!} onIssued={setBillInv} />}
          <span className="text-base">Tổng {formatVND(order.total, true)}</span>
          {(order.change_amount ?? 0) > 0 && (
            <span data-testid="change-due" className="text-2xl font-bold text-emerald-700">Tiền thừa trả khách: {formatVND(order.change_amount, true)}</span>
          )}
        </div>
        <ReceiptActions
          orderId={order.id!}
          data={receipt}
          customerPhone={customer?.phone}
          paper={receiptPaper}
          onPaper={setReceiptPaper}
          onPrint={() => void doPrint(receiptPaper)}
          printMsg={printMsg}
        />
        <Button size="lg" autoFocus onClick={onClose}>Đơn mới ⏎</Button>
        {printing && <PrintReceipt data={receipt} paper={printing} />}
      </div>
    )
  }

  // ---------- Đang nhập ----------
  return (
    <>
    <form
      onSubmit={(e) => {
        e.preventDefault()
        submit()
      }}
      className="flex flex-col gap-4"
    >
      <div className="flex items-baseline justify-between gap-3">
        <h2 className="m-0 text-xl font-bold">Thanh toán</h2>
        <div className="text-right">
          <div className="text-base text-muted">Khách cần trả</div>
          <b data-testid="pay-total" className="text-3xl text-brand-800">{formatVND(total)}</b>
        </div>
      </div>

      {(session.gifts?.length ?? 0) > 0 && (
        <div data-testid="pay-gifts" className="rounded-[10px] border border-dashed border-emerald-400 bg-emerald-50 px-3 py-2 text-base text-emerald-900">
          <b>Quà tặng kèm ({giftQtyGiven(session.gifts!)})</b>
          <ul className="m-0 list-none p-0">
            {session.gifts!.map((g) => (
              <li key={g.key} className={g.state === 'REMOVED' ? 'text-muted line-through' : ''}>
                {g.product_name} · {g.unit_name} × {g.qty}{g.state === 'REMOVED' ? ' (đã bỏ)' : g.state === 'SWAPPED' ? ' (đã đổi)' : ''}
              </li>
            ))}
          </ul>
        </div>
      )}

      <div role="tablist" aria-label="Hình thức thanh toán" className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        {MODES.map((m) => (
          <button
            key={m.id}
            type="button"
            role="tab"
            aria-selected={mode === m.id}
            disabled={busy}
            onClick={() => {
              setMode(m.id)
              setTransferReceived(false)
            }}
            className={`min-h-12 rounded-[10px] border px-2 text-base font-semibold ${mode === m.id ? 'border-brand-700 bg-brand-50 text-brand-800' : 'border-line bg-white text-ink-2'}`}
          >
            {m.label}
            {m.key && <span className="ml-1 hidden text-sm font-normal text-muted xl:inline">{m.key}</span>}
          </button>
        ))}
      </div>

      {mode === 'CASH' && (
        <div className="flex flex-col gap-3">
          <TextField
            label="Tiền khách đưa"
            inputMode="numeric"
            ref={cashRef}
            onFocus={(e) => e.currentTarget.select()}
            className="text-right text-2xl font-semibold"
            placeholder={formatVND(total)}
            value={received ? formatVND(parseMoney(received)) : ''}
            onChange={(e) => setReceived(String(parseMoney(e.target.value) || ''))}
          />
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4" aria-label="Gợi ý mệnh giá" role="group">
            {suggestCash(total).map((v) => (
              <button
                key={v}
                type="button"
                onClick={() => setReceived(String(v))}
                aria-pressed={(plan.cashReceived ?? total) === v}
                className="min-h-11 rounded-[10px] border border-line bg-white text-base aria-pressed:border-brand-700 aria-pressed:bg-brand-50 aria-pressed:font-semibold"
              >
                {formatVND(v)}
              </button>
            ))}
          </div>
          <div className="flex items-center justify-between rounded-[10px] bg-emerald-50 px-4 py-3">
            <span className="text-base">Tiền thừa trả khách</span>
            <b data-testid="change" className="text-2xl text-emerald-700">{formatVND(change)}</b>
          </div>
        </div>
      )}

      {(mode === 'BANK' || (mode === 'MIXED' && plan.transfer > 0)) && showQr && (
        <div className="flex flex-col items-center gap-3 rounded-xl border border-line p-4">
          {qr.isLoading && <Spinner label="Đang tạo mã VietQR…" />}
          {qr.isError && <p role="alert" className="m-0 text-red-800">Không tạo được mã QR. Dùng tạm tài khoản ngân hàng của shop và nhập nội dung chuyển khoản theo hướng dẫn của shop.</p>}
          {qr.data && (
            <>
              <QrImage value={qr.data.payload} fallbackSrc={qr.data.image_url} size={224} label="Mã VietQR" className="rounded-lg border border-line" />
              <div className="text-center text-base leading-7">
                {qr.data.account_name} · {qr.data.account_no}
                <br />
                <b className="text-xl text-emerald-700">{formatVND(qr.data.amount, true)}</b>
                <br />
                Nội dung: <b>{qr.data.content}</b>
              </div>
              {transferReceived ? (
                <div role="status" className="w-full rounded-[10px] bg-emerald-50 px-3 py-2 text-center text-base text-emerald-800">
                  ✅ Đã nhận {formatVND(qr.data.amount, true)}
                </div>
              ) : (
                <div role="status" className="w-full rounded-[10px] bg-amber-50 px-3 py-2 text-center text-base text-amber-800">
                  Đang chờ tiền về… ⏳ <span className="text-sm">(tự xác nhận khi ngân hàng báo có)</span>
                </div>
              )}
              {!transferReceived && (
                <Button
                  variant="secondary"
                  size="lg"
                  block
                  disabled={busy}
                  onClick={() => {
                    setTransferReceived(true)
                    // Chuyển khoản thuần: nhận tiền là tự hoàn tất đơn.
                    if (mode === 'BANK') submitAfterConfirm()
                  }}
                >
                  Xác nhận tay (đã thấy tiền)
                </Button>
              )}
            </>
          )}
        </div>
      )}

      {mode === 'DEBT' && <DebtInfo customer={customer} amount={total} blocked={debtBlocked} over={!!debtOver} />}

      {mode === 'MIXED' && (
        <div className="flex flex-col gap-3">
          <FormRow>
            <TextField label="Tiền mặt" inputMode="numeric" value={mix.cash ? formatVND(parseMoney(mix.cash)) : ''} onChange={(e) => setMix({ ...mix, cash: String(parseMoney(e.target.value) || '') })} />
            <TextField label="Chuyển khoản" inputMode="numeric" value={mix.transfer ? formatVND(parseMoney(mix.transfer)) : ''} onChange={(e) => { setTransferReceived(false); setMix({ ...mix, transfer: String(parseMoney(e.target.value) || '') }) }} />
            <TextField label="Ghi nợ" inputMode="numeric" value={mix.debt ? formatVND(parseMoney(mix.debt)) : ''} onChange={(e) => setMix({ ...mix, debt: String(parseMoney(e.target.value) || '') })} />
          </FormRow>
          <div role="group" aria-label="Dồn phần còn lại" className="flex flex-wrap items-center gap-2 text-base">
            <span className="text-muted">Dồn phần còn lại vào:</span>
            <Button variant="secondary" onClick={() => fill('cash')}>Tiền mặt</Button>
            <Button variant="secondary" onClick={() => fill('transfer')}>Chuyển khoản</Button>
            <Button variant="secondary" onClick={() => fill('debt')}>Ghi nợ</Button>
          </div>
          {plan.cash > 0 && (
            <TextField
              label="Khách đưa (tiền mặt)"
              inputMode="numeric"
              placeholder={formatVND(plan.cash)}
              value={mix.received ? formatVND(parseMoney(mix.received)) : ''}
              onChange={(e) => setMix({ ...mix, received: String(parseMoney(e.target.value) || '') })}
              hint={`Tiền thừa: ${formatVND(change)}`}
            />
          )}
          {plan.debt > 0 && <DebtInfo customer={customer} amount={plan.debt} blocked={debtBlocked} over={!!debtOver} />}
          <p role="status" className={`m-0 text-base font-semibold ${check.ok ? 'text-emerald-700' : 'text-amber-800'}`}>
            {check.ok ? 'Đủ tiền ✓' : check.reason}
          </p>
        </div>
      )}

      {mode === 'CASH' && !check.ok && <p role="alert" className="m-0 text-base text-red-800">{check.reason}</p>}
      {(discountOver) && <p className="m-0 rounded-[10px] bg-amber-100 px-3 py-2 text-base text-amber-800">Giảm giá vượt hạn mức — cần quản lý nhập PIN khi hoàn tất.</p>}

      {error && <ErrorBox error={error} onBack={onClose} />}

      {einvMode !== 'OFF' && (
        <div data-testid="einvoice-box" className="flex flex-col gap-2 rounded-[10px] border border-line p-3">
          {einvMode === 'ON_REQUEST' ? (
            <Toggle label="Xuất hóa đơn điện tử" hint="Bật khi khách yêu cầu lấy hóa đơn" checked={invWanted} disabled={busy} onChange={setInvWanted} />
          ) : (
            <p className="m-0 text-base font-semibold">Đơn này sẽ tự xuất hóa đơn điện tử</p>
          )}
          {willInvoice && (
            <details open={invWanted && einvMode === 'ON_REQUEST'}>
              <summary className="min-h-11 cursor-pointer py-2 text-base">Thông tin người mua (bỏ trống = Bán cho người tiêu dùng)</summary>
              <BuyerFields value={buyer} onChange={setBuyer} disabled={busy} />
            </details>
          )}
        </div>
      )}

      <fieldset className="m-0 flex flex-wrap items-center gap-x-5 gap-y-1 border-0 p-0 text-base">
        <legend className="mb-1 text-sm text-muted">Khổ in</legend>
        {(['K80', 'K58', 'NONE'] as const).map((p) => (
          <label key={p} className="inline-flex min-h-11 items-center gap-2">
            <input type="radio" name="paper" className="size-5" checked={paper === p} onChange={() => setPaper(p)} />
            {p === 'NONE' ? 'Không in' : p}
          </label>
        ))}
      </fieldset>

      <div className="flex gap-3">
        <Button variant="secondary" size="lg" className="flex-1" onClick={onClose} disabled={busy}>
          Hủy (Esc)
        </Button>
        <Button type="submit" size="lg" className="flex-[2]" loading={busy} disabled={!check.ok || debtBlocked || needsTransferConfirm || buyerBad}>
          {error?.kind === 'network' ? 'Thử lại' : submitLabel} ⏎
        </Button>
      </div>

    </form>
    <PinDialog
        action={pin}
        onCancel={() => setPin(null)}
        onApproved={(token) => {
          if (pin === 'GIFT_REMOVE') giftTokenRef.current = { token, at: Date.now() }
          else if (pin) approvalRef.current.set(pin, { token, at: Date.now() })
          const next = pendingActions.current.shift()
          if (next) {
            setPin(next)
            return
          }
          setPin(null)
          void send(freshTokens())
        }}
      />
    </>
  )
}

/** Nhãn hóa đơn sau khi thanh toán: poll 3s tối đa 30s, không chặn thao tác. */
function DoneInvoice({ orderId, onIssued }: { orderId: number; onIssued: (e: ReceiptData['einvoice']) => void }) {
  const q = useOrderEinvoice(orderId, { poll: true, maxMs: 30_000 })
  const cur = q.data?.current
  useEffect(() => {
    if (cur?.status === 'ISSUED' && cur.invoice_no) onIssued({ series: cur.series ?? '', no: cur.invoice_no, lookupUrl: cur.lookup_url ?? null })
  }, [cur?.status, cur?.invoice_no, cur?.series, cur?.lookup_url, onIssued])
  return (
    <span className="flex flex-col gap-2 text-base">
      {cur ? <EinvoiceChip inv={cur} /> : <span className="text-muted">Hóa đơn điện tử: đang chờ xuất…</span>}
      {cur?.status === 'ISSUED' && <InvoiceActions inv={cur} />}
    </span>
  )
}

function FormRow({ children }: { children: React.ReactNode }) {
  return <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">{children}</div>
}

function DebtInfo({ customer, amount, blocked, over }: { customer: CartCustomer | null; amount: number; blocked: boolean; over: boolean }) {
  if (!customer || blocked)
    return <p role="alert" className="m-0 rounded-[10px] bg-red-50 px-3 py-2 text-base text-red-800">Ghi nợ chỉ dành cho khách có số điện thoại. Đóng cửa sổ này và chọn khách (F4).</p>
  return (
    <div className="flex flex-col gap-1 rounded-[10px] border border-line p-3 text-base">
      <div>
        <b>{customer.name}</b> · {customer.phone}
      </div>
      <div>
        Nợ hiện tại {formatVND(customer.debt_balance, true)} · hạn mức {formatVND(customer.debt_limit, true)}
      </div>
      <div>
        Sau đơn này: <b>{formatVND(customer.debt_balance + amount, true)}</b>
      </div>
      {over && <p role="status" className="m-0 mt-1 rounded-lg bg-amber-100 px-3 py-2 text-amber-800">Vượt hạn mức nợ — cần quản lý nhập PIN khi hoàn tất.</p>}
    </div>
  )
}

function ErrorBox({ error, onBack }: { error: PayError; onBack: () => void }) {
  if (error.kind === 'network')
    return (
      <div role="alert" className="rounded-[10px] bg-red-50 px-3 py-3 text-base text-red-800">
        Chưa nhận được phản hồi từ máy chủ (mạng chậm hoặc mất kết nối). Bấm <b>Thử lại</b>: hệ thống dùng lại cùng mã giao dịch nên đơn không bị tạo trùng.
      </div>
    )
  if (error.kind === 'stock')
    return (
      <div role="alert" className="flex flex-col gap-2 rounded-[10px] bg-red-50 px-3 py-3 text-base text-red-800">
        <b>Không đủ tồn kho — chưa tạo đơn</b>
        <ul className="m-0 pl-5">
          {error.items.map((t) => (
            <li key={t}>{t}</li>
          ))}
        </ul>
        <Button variant="secondary" onClick={onBack}>Về giỏ hàng để sửa số lượng</Button>
      </div>
    )
  return <div role="alert" className="rounded-[10px] bg-red-50 px-3 py-3 text-base text-red-800">{error.message}</div>
}
