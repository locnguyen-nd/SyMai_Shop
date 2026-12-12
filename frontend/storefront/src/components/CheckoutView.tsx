import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useStore } from '@nanostores/react'
import { cartTotal, clearCart, markOutOfStock, removeLine, setQty } from '../lib/cart'
import { useCart } from '../lib/useCart'
import { track } from '../lib/analytics'
import { compactVND, formatVND, isValidVnPhone, normalizePhone, voucherBadge } from '../lib/format'
import { bestVoucherCode, rankVouchers } from '../lib/vouchers'
import { turnstileErrorMessage } from '../lib/campaigns'
import { CUTOFF_TEXT, FREE_SHIP_TEXT } from '../lib/config'
import type { Voucher } from '../lib/data'
import { ApiError, createOrder, getEinvoiceMode, validateVoucher, getTurnstileToken, prefetchTurnstileToken, newIdempotencyKey, shortagesOf, type OrderPayload } from '../lib/api'
import { loadContact, loadRedeem, loadSavedVouchers, saveContact, saveLastOrder, type RedeemSession } from '../lib/storage'
import { FLAGS } from '../lib/flags'
import { useQuote } from '../lib/useQuote'
import { mergeGifts } from '../lib/gifts'
import { CartGiftLines, GiftNotices } from './GiftPromo'

type Errors = Partial<Record<'name' | 'phone' | 'address' | 'form' | 'tax_code' | 'invEmail', string>>

/** Giỏ hàng + checkout 1 trang, không tài khoản (C-03). */
interface Props {
  vouchers?: Voucher[]
  promos?: { slug: string; name: string; ends_at: string | null }[]
}

export default function CheckoutView({ vouchers = [], promos = [] }: Props) {
  const { lines, ready } = useCart()
  const total = useStore(cartTotal)
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [address, setAddress] = useState('')
  const [fulfillment, setFulfillment] = useState<'DELIVERY' | 'PICKUP'>('DELIVERY')
  const [payment, setPayment] = useState<'COD' | 'BANK_TRANSFER'>('COD')
  const [note, setNote] = useState('')
  // Hóa đơn điện tử: hiện form khi shop bật (ON_REQUEST = khách chọn; ALL = shop tự xuất, thông tin người mua tùy chọn).
  const [einvMode, setEinvMode] = useState<'OFF' | 'ON_REQUEST' | 'ALL'>('OFF')
  const [invWanted, setInvWanted] = useState(false)
  const [inv, setInv] = useState({ tax_code: '', name: '', address: '', email: '' })
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)
  const [step, setStep] = useState<'verify' | 'send'>('verify')
  const lockRef = useRef(false) // chặn bấm đúp trước khi React kịp render busy
  // Idempotency-Key giữ nguyên khi bấm lại với cùng nội dung (timeout/mạng chập chờn).
  const [voucher, setVoucher] = useState('')
  const [voucherRes, setVoucherRes] = useState<{ code: string; discount: number; free_shipping: boolean } | null>(null)
  const [voucherMsg, setVoucherMsg] = useState('')
  const [voucherBusy, setVoucherBusy] = useState(false)
  const [savedCodes, setSavedCodes] = useState<string[]>([])
  const [redeem, setRedeem] = useState<RedeemSession | null>(null)
  const [points, setPoints] = useState(0)
  const invOn = einvMode === 'ALL' || (einvMode === 'ON_REQUEST' && invWanted)
  const keyRef = useRef<{ sig: string; key: string } | null>(null)
  const applySeq = useRef(0)
  const dismissed = useRef(false) // khách đã tự bỏ mã -> không tự áp lại
  // Quà tặng kèm: server tính, client chỉ hiển thị (debounce theo giỏ).
  const { quote } = useQuote(lines, ready)
  const gifts = mergeGifts(quote.gifts)

  useEffect(() => {
    const c = loadContact()
    if (c.name) setName(c.name)
    if (c.phone) setPhone(c.phone)
    if (c.address) setAddress(c.address)
    if (c.fulfillment) setFulfillment(c.fulfillment)
    if (c.payment) setPayment(c.payment)
    setSavedCodes(loadSavedVouchers())
    setRedeem(loadRedeem())
    prefetchTurnstileToken() // lấy sẵn token chống bot: bấm Đặt hàng là gửi ngay
    void getEinvoiceMode().then(setEinvMode)
  }, [])
  const began = useRef(false)
  useEffect(() => {
    if (ready && lines.length && !began.current) {
      began.current = true
      track('begin_checkout', { items: lines.length, value: lines.reduce((n, l) => n + l.price * l.qty, 0) })
    }
  }, [ready, lines])

  // Giỏ đổi → mã/điểm đã áp dụng không còn đúng, tính lại.
  const cartSig = lines.map((l) => `${l.unit_id}:${l.qty}`).join(',')
  useEffect(() => {
    setVoucherRes(null)
    setVoucherMsg('')
    setPoints(0)
  }, [cartSig])

  const discount = voucherRes?.discount ?? 0
  const maxPoints = redeem ? Math.min(redeem.balance, Math.floor(((total - discount) * 0.5) / 100)) : 0
  const payable = Math.max(0, total - discount - points * 100)
  const listSaving = lines.reduce((n, l) => n + (l.compare_at && l.compare_at > l.price ? (l.compare_at - l.price) * l.qty : 0), 0)
  const totalSaving = listSaving + discount + points * 100

  // Mã dành cho giỏ hiện tại: dùng được xếp trước (giảm nhiều nhất lên đầu), chưa đủ điều kiện xếp sau.
  const ranked = rankVouchers(vouchers, total)
  const bestCode = bestVoucherCode(ranked)

  // Tự áp mã có lợi nhất cho giỏ (khách vẫn bỏ/đổi mã được). Chạy lại khi giỏ đổi.
  useEffect(() => {
    if (!FLAGS.voucher || !ready || !bestCode || dismissed.current || lines.length === 0) return
    void applyVoucher(bestCode, { auto: true })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ready, cartSig, bestCode])

  /** Áp mã: SĐT không bắt buộc (có thì kiểm thêm giới hạn lượt, server kiểm lại khi đặt). auto=true: tự áp mã tốt nhất, im lặng nếu không dùng được. */
  async function applyVoucher(code = voucher, opts: { auto?: boolean } = {}) {
    const c = code.trim().toUpperCase()
    const seq = ++applySeq.current
    setVoucherMsg('')
    if (!c) return
    if (!opts.auto) dismissed.current = false
    setVoucherBusy(true)
    try {
      const r = await validateVoucher(c, isValidVnPhone(phone) ? normalizePhone(phone) : undefined, lines.map((l) => ({ unit_id: l.unit_id, qty: l.qty })))
      if (seq !== applySeq.current) return
      setVoucher(c)
      setVoucherRes({ code: c, discount: r.discount ?? 0, free_shipping: !!(r as { free_shipping?: boolean }).free_shipping })
    } catch (e) {
      if (seq !== applySeq.current) return
      setVoucherRes(null)
      if (!opts.auto) setVoucherMsg(e instanceof ApiError ? e.message : 'Không kiểm tra được mã, thử lại sau.')
    } finally {
      if (seq === applySeq.current) setVoucherBusy(false)
    }
  }

  function removeVoucher() {
    applySeq.current++
    dismissed.current = true
    setVoucherRes(null)
    setVoucherMsg('')
    setVoucherBusy(false)
  }

  /** Nhập SĐT xong: kiểm lại mã đang áp với SĐT (giới hạn lượt theo SĐT/ngày) để báo lý do sớm, không đợi tới lúc đặt. */
  async function recheckVoucherWithPhone() {
    if (!voucherRes || !isValidVnPhone(phone)) return
    const code = voucherRes.code
    const seq = ++applySeq.current
    try {
      await validateVoucher(code, normalizePhone(phone), lines.map((l) => ({ unit_id: l.unit_id, qty: l.qty })))
    } catch (e) {
      if (seq !== applySeq.current) return
      setVoucherRes(null)
      dismissed.current = true
      setVoucherMsg(e instanceof ApiError ? `Mã ${code} không dùng được với số này: ${e.message}` : '')
    }
  }

  const noteHasCode = (c: string) => note.includes(c)
  /** Backend chưa áp mã online: đưa mã vào ghi chú để shop áp khi xác nhận đơn. */
  function useCodeInNote(c: string) {
    if (!noteHasCode(c)) setNote((n) => (n ? `${n} · ` : '') + `Mã giảm giá: ${c}`)
  }

  const hasOos = lines.some((l) => l.oos)

  function validate(): Errors {
    const e: Errors = {}
    if (!name.trim()) e.name = 'Vui lòng nhập họ tên'
    if (!isValidVnPhone(phone)) e.phone = 'Số điện thoại không hợp lệ (vd 0912 345 678)'
    if (fulfillment === 'DELIVERY' && !address.trim()) e.address = 'Vui lòng nhập địa chỉ giao hàng'
    if (invOn) {
      if (inv.tax_code.trim() && !/^(\d{10}|\d{13})$/.test(inv.tax_code.trim())) e.tax_code = 'Mã số thuế gồm 10 hoặc 13 chữ số'
      if (inv.email.trim() && !/^\S+@\S+\.\S+$/.test(inv.email.trim())) e.invEmail = 'Email chưa đúng'
    }
    return e
  }

  async function submit(ev: FormEvent) {
    ev.preventDefault()
    if (lockRef.current || busy || lines.length === 0 || hasOos) return
    const e = validate()
    setErrors(e)
    if (Object.keys(e).length) {
      // Đưa khách tới ô sai đầu tiên (nút Đặt hàng nằm cố định dưới màn hình, lỗi có thể ở ngoài tầm nhìn).
      requestAnimationFrame(() => {
        const el = document.querySelector<HTMLElement>('[aria-invalid="true"]')
        el?.scrollIntoView({ block: 'center', behavior: 'smooth' })
        el?.focus({ preventScroll: true })
      })
      return
    }
    let token: string
    lockRef.current = true
    setStep('verify')
    setBusy(true)
    try {
      token = await getTurnstileToken()
    } catch {
      lockRef.current = false
      setBusy(false)
      setErrors({ form: 'Không xác minh được bạn là người thật (kiểm tra mạng rồi bấm “Đặt hàng” lại), hoặc nhắn Zalo để shop chốt đơn giúp bạn.' })
      return
    }
    const body: OrderPayload = {
      turnstile_token: token,
      name: name.trim(),
      phone: normalizePhone(phone),
      fulfillment,
      address: fulfillment === 'DELIVERY' ? address.trim() : undefined,
      payment_method: payment,
      items: lines.map((l) => ({ unit_id: l.unit_id, qty: l.qty })),
      note: note.trim() || undefined,
      voucher_code: voucherRes?.code,
      points_redeem: points > 0 && redeem ? points : undefined,
      redeem_token: points > 0 && redeem ? redeem.token : undefined,
      einvoice: invOn
        ? { wanted: true, buyer_name: inv.name.trim() || undefined, tax_code: inv.tax_code.trim() || undefined, address: inv.address.trim() || undefined, email: inv.email.trim() || undefined }
        : undefined,
    }
    const sig = JSON.stringify({ ...body, turnstile_token: undefined })
    if (keyRef.current?.sig !== sig) keyRef.current = { sig, key: newIdempotencyKey() }
    let sent = false
    setStep('send')
    try {
      const res = await createOrder(body, keyRef.current.key)
      saveContact({ name: body.name, phone: body.phone, address, fulfillment, payment })
      saveLastOrder({ ...res, customer_name: body.name, phone_last4: body.phone.slice(-4), quoted_gifts: gifts })
      track('purchase', { value: res.total ?? 0 })
      clearCart()
      sent = true // giữ nút khóa tới khi chuyển trang, tránh bấm đúp gây đặt lại
      location.assign('/dat-hang-thanh-cong')
    } catch (err) {
      const short = shortagesOf(err)
      if (short.length) {
        markOutOfStock(short)
        setErrors({ form: 'Một số sản phẩm đã hết hoặc không đủ hàng. Vui lòng xóa hoặc giảm số lượng các dòng được đánh dấu.' })
      } else if (err instanceof ApiError && (String(err.code).startsWith('VOUCHER_') || err.code === 'POINTS_OVER_LIMIT' || err.code === 'POINTS_INSUFFICIENT')) {
        setVoucherRes(null)
        setPoints(0)
        setErrors({ form: err.message + '. Vui lòng kiểm tra lại mã giảm giá / điểm đổi.' })
      } else if (err instanceof ApiError && (err.code as string) === 'GIFT_OUT_OF_STOCK') {
        setErrors({ form: 'Quà tặng kèm của chương trình vừa hết nên chưa đặt được đơn này. Vui lòng bỏ sản phẩm áp dụng quà hoặc nhắn Zalo cho shop.' })
      } else if (turnstileErrorMessage(err)) {
        setErrors({ form: turnstileErrorMessage(err)! })
      } else if (err instanceof ApiError && err.status === 422) {
        const fe = err.fieldErrors
        setErrors({ name: fe.name, phone: fe.phone, address: fe.address, form: Object.keys(fe).length ? undefined : err.message })
      } else if (err instanceof ApiError && err.code === 'IDEMPOTENCY_CONFLICT') {
        keyRef.current = null // khóa cũ đã gắn với nội dung khác → lần bấm sau dùng khóa mới
        setErrors({ form: 'Đơn này vừa được gửi với nội dung khác. Vui lòng kiểm tra lại giỏ hàng rồi bấm “Đặt hàng” lần nữa.' })
      } else if (err instanceof ApiError && err.status === 409) {
        setErrors({ form: err.message || 'Đơn hàng bị xung đột, vui lòng tải lại trang và thử lại.' })
      } else if (err instanceof ApiError && err.status === 429) {
        setErrors({ form: 'Bạn đặt hàng quá nhiều lần, vui lòng thử lại sau hoặc nhắn Zalo cho shop.' })
      } else if (err instanceof ApiError && err.status >= 500) {
        setErrors({ form: 'Hệ thống tạm thời chưa nhận được đơn. Vui lòng thử lại sau ít phút hoặc nhắn Zalo cho shop.' })
      } else {
        setErrors({ form: 'Không gửi được đơn hàng (lỗi mạng). Bấm “Đặt hàng” để thử lại, đơn sẽ không bị tạo trùng.' })
      }
    } finally {
      if (!sent) {
        lockRef.current = false
        setBusy(false)
        prefetchTurnstileToken() // token đã dùng/hết hạn: chuẩn bị sẵn token mới cho lần bấm tiếp
      }
    }
  }

  if (!ready) return <div className="min-h-[40vh]" aria-busy="true" />
  if (lines.length === 0) {
    return (
      <div className="flex flex-col items-center gap-3 rounded-xl bg-white p-8 text-center">
        <p className="m-0 text-lg font-semibold">Giỏ hàng đang trống</p>
        <a href="/danh-muc" className="btn btn-primary">
          Xem sản phẩm
        </a>
      </div>
    )
  }

  const fieldErr = (m?: string, id?: string) =>
    m ? (
      <span id={id} role="alert" className="text-sm text-red-700">
        {m}
      </span>
    ) : null

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-3 md:grid md:grid-cols-[1fr_380px] md:items-start md:gap-6">
      <div className="flex flex-col gap-3">
      <section className="flex flex-col gap-2 rounded-2xl border border-line-soft bg-white p-3 md:p-4">
        <h2 className="m-0 flex items-center gap-2 text-base font-bold">
          <span className="grid h-6 w-6 place-items-center rounded-full bg-brand-700 text-xs text-white">1</span>
          Sản phẩm ({lines.reduce((n, l) => n + l.qty, 0)})
        </h2>
        <ul className="m-0 flex list-none flex-col gap-3 p-0" aria-label="Giỏ hàng">
          {lines.map((l) => (
            <li key={l.unit_id} className="flex gap-3 border-b border-line-soft pb-3 last:border-0 last:pb-0" data-oos={l.oos ? 'true' : undefined}>
              <img src={l.image || '/img/box.svg'} alt="" width={72} height={72} loading="lazy" decoding="async" className="h-[72px] w-[72px] flex-none rounded-xl border border-line-soft bg-brand-50 object-contain" />
              <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                <div className="flex items-start justify-between gap-2">
                  <span className="min-w-0">
                    <span className="line-clamp-2 font-medium leading-5">{l.name}</span>
                    <span className="text-sm text-muted">{l.unit_name}</span>
                    {l.oos && (
                      <span className="ml-2 badge bg-red-50 font-semibold text-red-700" role="alert">
                        {l.oos.available > 0 ? `Chỉ còn ${l.oos.available}` : 'Hết hàng'}
                      </span>
                    )}
                  </span>
                  <span className="flex flex-none flex-col items-end">
                    <b>{formatVND(l.qty * l.price)}</b>
                    {l.compare_at && l.compare_at > l.price && <s className="text-xs text-muted">{formatVND(l.qty * l.compare_at)}</s>}
                  </span>
                </div>
                <div className="flex items-center gap-2">
                  <button type="button" aria-label={`Giảm ${l.name}`} className="h-11 w-11 rounded-[10px] border border-line bg-white" onClick={() => setQty(l.unit_id, l.qty - 1)}>
                    −
                  </button>
                  <b className="w-8 text-center">{l.qty}</b>
                  <button type="button" aria-label={`Tăng ${l.name}`} className="h-11 w-11 rounded-[10px] border border-line bg-white" onClick={() => setQty(l.unit_id, l.qty + 1)}>
                    +
                  </button>
                  <button type="button" className="ml-auto inline-flex min-h-11 min-w-11 items-center justify-center px-2 font-semibold text-red-700" onClick={() => removeLine(l.unit_id)}>
                    Xóa<span className="sr-only"> {l.name}</span>
                  </button>
                </div>
              </div>
            </li>
          ))}
        </ul>
      </section>
      <CartGiftLines gifts={gifts} />
      <GiftNotices hints={quote.hints} warnings={quote.warnings} />
      {(FLAGS.voucher || vouchers.length > 0 || promos.length > 0) && (
        <section aria-labelledby="h-offers" className="flex flex-col gap-2 rounded-2xl border border-brand-300 bg-brand-50 p-3 md:p-4" data-testid="checkout-offers">
          <h2 id="h-offers" className="m-0 flex items-center gap-2 text-base font-bold text-brand-800">
            <span aria-hidden="true">🎟️</span> Mã giảm giá & ưu đãi
          </h2>
          {FLAGS.voucher && voucherRes && (
            <div role="status" className="flex items-center gap-2 rounded-xl border border-mint-700 bg-white p-2.5 text-sm" data-testid="voucher-ok">
              <span aria-hidden="true" className="text-mint-700">✓</span>
              <span className="min-w-0 flex-1 text-mint-700">
                Đã áp mã <b>{voucherRes.code}</b>: {voucherRes.free_shipping ? 'miễn phí giao hàng' : `giảm ${formatVND(voucherRes.discount)}`}
              </span>
              <button type="button" className="min-h-11 px-2 font-semibold text-red-700" onClick={removeVoucher}>
                Bỏ mã
              </button>
            </div>
          )}
          {FLAGS.voucher && !voucherRes && (
            <div className="flex flex-col gap-1.5 text-sm text-muted">
              <label htmlFor="voucher">Có mã? Nhập vào đây</label>
              <div className="flex gap-2">
                <input
                  id="voucher"
                  className="input text-ink"
                  value={voucher}
                  autoCapitalize="characters"
                  autoComplete="off"
                  enterKeyHint="done"
                  onChange={(e) => setVoucher(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault()
                      void applyVoucher()
                    }
                  }}
                />
                <button type="button" className="btn border border-brand-700 bg-white !text-brand-700 disabled:opacity-50" disabled={voucherBusy || !voucher.trim()} onClick={() => applyVoucher()}>
                  {voucherBusy ? 'Đang kiểm tra…' : 'Áp dụng'}
                </button>
              </div>
              {savedCodes.length > 0 && (
                <div className="flex flex-wrap gap-1.5" aria-label="Mã đã lưu">
                  {savedCodes.map((c) => (
                    <button key={c} type="button" className="chip" onClick={() => applyVoucher(c)}>
                      {c}
                    </button>
                  ))}
                </div>
              )}
            </div>
          )}
          {voucherMsg && (
            <p role="alert" className="m-0 rounded-lg bg-red-50 p-2 text-sm text-red-800">
              {voucherMsg}
            </p>
          )}
          {ranked.length > 0 && (
            <ul className="m-0 grid list-none gap-2 p-0 sm:grid-cols-2">
              {ranked.map(({ v, code, save, lack }) => {
                const used = voucherRes?.code === code || (!FLAGS.voucher && noteHasCode(code))
                return (
                  <li key={code} className={`flex items-center gap-3 rounded-xl border border-dashed bg-white p-2.5 ${lack > 0 ? 'border-line opacity-80' : 'border-brand-300'}`} data-testid="offer-voucher">
                    <span className="flex w-16 flex-none flex-col items-center rounded-lg bg-brand-50 py-2 text-center">
                      <b className="text-base text-brand-800">{voucherBadge(v)}</b>
                      {!!v.min_order && <span className="text-[10px] text-muted">từ {compactVND(v.min_order)}</span>}
                    </span>
                    <span className="flex min-w-0 flex-1 flex-col text-sm">
                      <b className="line-clamp-2 leading-5">
                        {v.name || v.code}
                        {code === bestCode && <span className="ml-1.5 badge bg-mint-50 align-middle text-[11px] font-semibold text-mint-700">Tốt nhất</span>}
                      </b>
                      <span className="text-muted">Mã {v.code}</span>
                      {lack > 0 ? <span className="text-amber-700">Mua thêm {formatVND(lack)} để dùng</span> : save > 0 ? <span className="font-semibold text-mint-700">Giảm khoảng {formatVND(save)}</span> : null}
                    </span>
                    <button
                      type="button"
                      className="btn !min-h-11 border border-brand-700 bg-white px-3 !text-brand-700 disabled:opacity-50"
                      disabled={lack > 0 || used || voucherBusy}
                      onClick={() => (FLAGS.voucher ? applyVoucher(code) : useCodeInNote(code))}
                    >
                      {used ? 'Đang dùng' : 'Dùng mã'}
                    </button>
                  </li>
                )
              })}
            </ul>
          )}
          {!FLAGS.voucher && vouchers.length > 0 && <p className="m-0 text-xs text-muted">Mã sẽ được ghi vào đơn, shop áp giảm giá khi gọi xác nhận.</p>}
          {promos.length > 0 && (
            <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0">
              {promos.map((p) => (
                <li key={p.slug}>
                  <a href={`/khuyen-mai/${p.slug}`} className="chip no-underline">
                    {p.name}
                  </a>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}
      </div>

      <div className="flex flex-col gap-3 rounded-2xl border border-line-soft bg-white p-3 md:p-4">
        <h2 className="m-0 flex items-center gap-2 text-base font-bold">
          <span className="grid h-6 w-6 place-items-center rounded-full bg-brand-700 text-xs text-white">2</span>
          Thông tin nhận hàng
        </h2>
        <label className="flex flex-col gap-1 text-sm text-muted">
          Họ tên
          <input className="input text-ink" autoComplete="name" value={name} onChange={(e) => setName(e.target.value)} aria-invalid={!!errors.name} aria-describedby="e-name" maxLength={100} />
          {fieldErr(errors.name, 'e-name')}
        </label>
        <label className="flex flex-col gap-1 text-sm text-muted">
          Số điện thoại
          <input className="input text-ink" type="tel" inputMode="tel" autoComplete="tel" value={phone} onChange={(e) => setPhone(e.target.value)} aria-invalid={!!errors.phone} aria-describedby="e-phone" onBlur={() => void recheckVoucherWithPhone()} />
          {fieldErr(errors.phone, 'e-phone')}
        </label>
        <fieldset className="m-0 grid grid-cols-2 gap-2 border-0 p-0">
          <legend className="mb-1 text-sm text-muted">Nhận hàng</legend>
          {(
            [
              ['DELIVERY', 'Giao tận nơi'],
              ['PICKUP', 'Lấy tại shop'],
            ] as const
          ).map(([v, label]) => (
            <label key={v} className={`flex min-h-12 items-center gap-2 rounded-[10px] p-2.5 ${fulfillment === v ? 'border-2 border-brand-700 bg-brand-50' : 'border border-line bg-white'}`}>
              <input type="radio" name="fulfillment" className="h-5 w-5 accent-brand-700" checked={fulfillment === v} onChange={() => setFulfillment(v)} />
              {label}
            </label>
          ))}
        </fieldset>
        {fulfillment === 'DELIVERY' && (
          <label className="flex flex-col gap-1 text-sm text-muted">
            Địa chỉ giao
            <input className="input text-ink" autoComplete="street-address" value={address} onChange={(e) => setAddress(e.target.value)} aria-invalid={!!errors.address} aria-describedby="e-address" />
            {fieldErr(errors.address, 'e-address')}
            <span className="text-xs">{FREE_SHIP_TEXT}. Ngoài huyện, shop báo phí khi gọi xác nhận. {CUTOFF_TEXT}.</span>
          </label>
        )}
        <fieldset className="m-0 grid grid-cols-2 gap-2 border-0 p-0">
          <legend className="mb-1 text-sm text-muted">Thanh toán</legend>
          {(
            [
              ['COD', 'COD'],
              ['BANK_TRANSFER', 'Chuyển khoản'],
            ] as const
          ).map(([v, label]) => (
            <label key={v} className={`flex min-h-12 items-center gap-2 rounded-[10px] p-2.5 ${payment === v ? 'border-2 border-brand-700 bg-brand-50' : 'border border-line bg-white'}`}>
              <input type="radio" name="payment" className="h-5 w-5 accent-brand-700" checked={payment === v} onChange={() => setPayment(v)} />
              {label}
            </label>
          ))}
        </fieldset>
        <label className="flex flex-col gap-1 text-sm text-muted">
          Ghi chú
          <input className="input text-ink" placeholder="Giờ giao, lời nhắn…" value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} />
        </label>
        {einvMode !== 'OFF' && (
          <fieldset className="m-0 flex flex-col gap-2 rounded-[10px] border border-line p-3" data-testid="einvoice-form">
            <legend className="px-1 text-sm text-muted">Hóa đơn điện tử</legend>
            {einvMode === 'ON_REQUEST' ? (
              <label className="flex min-h-11 items-center gap-2">
                <input type="checkbox" className="h-5 w-5 accent-brand-700" checked={invWanted} onChange={(e) => setInvWanted(e.target.checked)} />
                Tôi cần xuất hóa đơn
              </label>
            ) : (
              <p className="m-0 text-sm text-muted">Shop sẽ xuất hóa đơn điện tử cho đơn này. Nhập thông tin bên dưới nếu cần hóa đơn công ty.</p>
            )}
            {invOn && (
              <div className="flex flex-col gap-2">
                <label className="flex flex-col gap-1 text-sm text-muted">
                  Mã số thuế (bỏ trống nếu mua cá nhân)
                  <input className="input text-ink" inputMode="numeric" maxLength={13} value={inv.tax_code} aria-invalid={!!errors.tax_code} onChange={(e) => setInv({ ...inv, tax_code: e.target.value.replace(/\D/g, '') })} />
                  {errors.tax_code && <span role="alert" className="text-red-700">{errors.tax_code}</span>}
                </label>
                <label className="flex flex-col gap-1 text-sm text-muted">
                  Tên công ty / người mua
                  <input className="input text-ink" value={inv.name} onChange={(e) => setInv({ ...inv, name: e.target.value })} maxLength={200} />
                </label>
                <label className="flex flex-col gap-1 text-sm text-muted">
                  Địa chỉ trên hóa đơn
                  <input className="input text-ink" value={inv.address} onChange={(e) => setInv({ ...inv, address: e.target.value })} maxLength={300} />
                </label>
                <label className="flex flex-col gap-1 text-sm text-muted">
                  Email nhận hóa đơn
                  <input className="input text-ink" type="email" value={inv.email} aria-invalid={!!errors.invEmail} onChange={(e) => setInv({ ...inv, email: e.target.value })} />
                  {errors.invEmail && <span role="alert" className="text-red-700">{errors.invEmail}</span>}
                </label>
              </div>
            )}
          </fieldset>
        )}
        {FLAGS.web_redeem && redeem && maxPoints > 0 && (
          <div className="flex flex-col gap-1 rounded-xl bg-brand-50 p-3 text-sm">
            <label htmlFor="points">
              Đổi điểm ({redeem.name}, còn {redeem.balance.toLocaleString('vi-VN')} điểm, 1 điểm = 100đ, tối đa {maxPoints})
            </label>
            <input id="points" className="input" type="number" inputMode="numeric" min={0} max={maxPoints} value={points || ''} onChange={(e) => setPoints(Math.max(0, Math.min(maxPoints, Number(e.target.value) || 0)))} />
          </div>
        )}
        <p className="m-0 text-xs text-muted">Không cần tạo tài khoản. Có chống spam tự động (Turnstile).</p>

        {errors.form && (
          <p role="alert" className="m-0 rounded-xl bg-red-50 p-3 text-red-800">
            {errors.form}
          </p>
        )}

        <div className="safe-bottom fixed inset-x-0 bottom-0 z-30 flex flex-col gap-2 border-t border-line-soft bg-white px-4 pb-3 pt-3 md:static md:border-0 md:p-0">
          {(discount > 0 || points > 0 || listSaving > 0) && (
            <dl className="m-0 hidden text-sm md:block">
              <div className="flex justify-between"><dt className="text-muted">Tạm tính</dt><dd className="m-0">{formatVND(total)}</dd></div>
              {discount > 0 && <div className="flex justify-between"><dt className="text-muted">Mã {voucherRes?.code}</dt><dd className="m-0 text-mint-700">−{formatVND(discount)}</dd></div>}
              {points > 0 && <div className="flex justify-between"><dt className="text-muted">Đổi điểm</dt><dd className="m-0 text-mint-700">−{formatVND(points * 100)}</dd></div>}
              {totalSaving > 0 && <div className="flex justify-between font-semibold text-mint-700"><dt>Bạn tiết kiệm</dt><dd className="m-0">{formatVND(totalSaving)}</dd></div>}
            </dl>
          )}
          {totalSaving > 0 && <p className="m-0 text-xs font-semibold text-mint-700 md:hidden" data-testid="saving-mobile">Đã tiết kiệm {formatVND(totalSaving)}{discount > 0 && voucherRes ? ` (mã ${voucherRes.code})` : ''}</p>}
          <div className="flex items-baseline justify-between">
            <span>Tổng cộng</span>
            <b className="text-xl text-brand-800" data-testid="total">
              {formatVND(payable)}
            </b>
          </div>
          <button type="submit" className="btn btn-primary !min-h-[52px] gap-2 text-base" disabled={busy || hasOos} aria-busy={busy}>
            {busy && <span aria-hidden="true" className="inline-block h-4 w-4 animate-spin rounded-full border-2 border-white/40 border-t-white" />}
            {busy ? (step === 'verify' ? 'Đang xác minh…' : 'Đang gửi đơn…') : 'Đặt hàng'}
          </button>
        </div>
      </div>
    </form>
  )
}
