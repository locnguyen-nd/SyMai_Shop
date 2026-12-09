import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useStore } from '@nanostores/react'
import { cartTotal, clearCart, markOutOfStock, removeLine, setQty } from '../lib/cart'
import { useCart } from '../lib/useCart'
import { track } from '../lib/analytics'
import { formatVND, isValidVnPhone, normalizePhone } from '../lib/format'
import { ApiError, createOrder, validateVoucher, getTurnstileToken, preloadTurnstile, newIdempotencyKey, shortagesOf, type OrderPayload } from '../lib/api'
import { loadContact, loadRedeem, loadSavedVouchers, saveContact, saveLastOrder, type RedeemSession } from '../lib/storage'
import { FLAGS } from '../lib/flags'
import { useQuote } from '../lib/useQuote'
import { mergeGifts } from '../lib/gifts'
import { CartGiftLines, GiftNotices } from './GiftPromo'
import { FREE_SHIP_TEXT, SHIP_OUTSIDE_NOTE, deliveryEta, isYenThanhAddress } from '../lib/config'

type Errors = Partial<Record<'name' | 'phone' | 'address' | 'form', string>>

/** Giỏ hàng + checkout 1 trang, không tài khoản (C-03). */
export default function CheckoutView() {
  const { lines, ready } = useCart()
  const total = useStore(cartTotal)
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [address, setAddress] = useState('')
  const [fulfillment, setFulfillment] = useState<'DELIVERY' | 'PICKUP'>('DELIVERY')
  const [payment, setPayment] = useState<'COD' | 'BANK_TRANSFER'>('COD')
  const [note, setNote] = useState('')
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)
  // Idempotency-Key giữ nguyên khi bấm lại với cùng nội dung (timeout/mạng chập chờn).
  const [voucher, setVoucher] = useState('')
  const [voucherRes, setVoucherRes] = useState<{ code: string; discount: number; free_shipping: boolean } | null>(null)
  const [voucherMsg, setVoucherMsg] = useState('')
  const [savedCodes, setSavedCodes] = useState<string[]>([])
  const [redeem, setRedeem] = useState<RedeemSession | null>(null)
  const [points, setPoints] = useState(0)
  const keyRef = useRef<{ sig: string; key: string } | null>(null)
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
    preloadTurnstile()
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

  async function applyVoucher(code = voucher) {
    setVoucherMsg('')
    setVoucherRes(null)
    if (!code.trim()) return
    if (!isValidVnPhone(phone)) return setVoucherMsg('Nhập số điện thoại hợp lệ trước khi áp mã (mỗi SĐT có giới hạn lượt dùng).')
    try {
      const r = await validateVoucher(code.trim().toUpperCase(), normalizePhone(phone), lines.map((l) => ({ unit_id: l.unit_id, qty: l.qty })))
      setVoucher(code.trim().toUpperCase())
      setVoucherRes({ code: code.trim().toUpperCase(), discount: r.discount ?? 0, free_shipping: !!(r as { free_shipping?: boolean }).free_shipping })
    } catch (e) {
      setVoucherMsg(e instanceof ApiError ? e.message : 'Không kiểm tra được mã, thử lại sau.')
    }
  }

  const hasOos = lines.some((l) => l.oos)

  function validate(): Errors {
    const e: Errors = {}
    if (!name.trim()) e.name = 'Vui lòng nhập họ tên'
    if (!isValidVnPhone(phone)) e.phone = 'Số điện thoại không hợp lệ (vd 0912 345 678)'
    if (fulfillment === 'DELIVERY' && !address.trim()) e.address = 'Vui lòng nhập địa chỉ giao hàng'
    return e
  }

  async function submit(ev: FormEvent) {
    ev.preventDefault()
    if (busy || lines.length === 0 || hasOos) return
    const e = validate()
    setErrors(e)
    if (Object.keys(e).length) return
    let token: string
    setBusy(true)
    try {
      token = await getTurnstileToken()
    } catch {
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
    }
    const sig = JSON.stringify({ ...body, turnstile_token: undefined })
    if (keyRef.current?.sig !== sig) keyRef.current = { sig, key: newIdempotencyKey() }
    try {
      const res = await createOrder(body, keyRef.current.key)
      saveContact({ name: body.name, phone: body.phone, address, fulfillment, payment })
      saveLastOrder({ ...res, customer_name: body.name, quoted_gifts: gifts })
      track('purchase', { value: res.total ?? 0 })
      clearCart()
      location.assign('/dat-hang-thanh-cong')
    } catch (err) {
      const short = shortagesOf(err)
      if (short.length) {
        markOutOfStock(short)
        setErrors({ form: 'Một số sản phẩm đã hết hoặc không đủ hàng. Vui lòng xóa hoặc giảm số lượng các dòng được đánh dấu.' })
      } else if (err instanceof ApiError && (err.code === 'VOUCHER_INVALID' || err.code === 'POINTS_OVER_LIMIT' || err.code === 'POINTS_INSUFFICIENT')) {
        setVoucherRes(null)
        setPoints(0)
        setErrors({ form: err.message + '. Vui lòng kiểm tra lại mã giảm giá / điểm đổi.' })
      } else if (err instanceof ApiError && (err.code as string) === 'GIFT_OUT_OF_STOCK') {
        setErrors({ form: 'Quà tặng kèm của chương trình vừa hết nên chưa đặt được đơn này. Vui lòng bỏ sản phẩm áp dụng quà hoặc nhắn Zalo cho shop.' })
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
      } else {
        setErrors({ form: 'Không gửi được đơn hàng (lỗi mạng). Bấm “Đặt hàng” để thử lại, đơn sẽ không bị tạo trùng.' })
      }
    } finally {
      setBusy(false)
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
      <ul className="m-0 flex list-none flex-col gap-2 rounded-xl border border-line-soft bg-white p-3" aria-label="Giỏ hàng">
        {lines.map((l) => (
          <li key={l.unit_id} className="flex flex-col gap-1.5 border-b border-line-soft pb-2 last:border-0 last:pb-0" data-oos={l.oos ? 'true' : undefined}>
            <div className="flex items-start justify-between gap-2">
              <span>
                {l.name} · {l.unit_name}
                {l.oos && (
                  <span className="ml-2 badge bg-red-50 font-semibold text-red-700" role="alert">
                    {l.oos.available > 0 ? `Chỉ còn ${l.oos.available}` : 'Hết hàng'}
                  </span>
                )}
              </span>
              <b>{formatVND(l.qty * l.price)}</b>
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
          </li>
        ))}
      </ul>
      <CartGiftLines gifts={gifts} />
      <GiftNotices hints={quote.hints} warnings={quote.warnings} />
      </div>

      <div className="flex flex-col gap-3">
        <label className="flex flex-col gap-1 text-sm text-muted">
          Họ tên
          <input className="input text-ink" autoComplete="name" value={name} onChange={(e) => setName(e.target.value)} aria-invalid={!!errors.name} aria-describedby="e-name" maxLength={100} />
          {fieldErr(errors.name, 'e-name')}
        </label>
        <label className="flex flex-col gap-1 text-sm text-muted">
          Số điện thoại
          <input className="input text-ink" type="tel" inputMode="tel" autoComplete="tel" value={phone} onChange={(e) => setPhone(e.target.value)} aria-invalid={!!errors.phone} aria-describedby="e-phone" />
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
            <span data-testid="ship-note" className={isYenThanhAddress(address) ? 'text-mint-800' : 'text-amber-800'}>
              {isYenThanhAddress(address) ? FREE_SHIP_TEXT + '.' : SHIP_OUTSIDE_NOTE}
            </span>
            <span data-testid="eta-note">{deliveryEta()}</span>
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
        {FLAGS.voucher && (
          <div className="flex flex-col gap-1.5 text-sm text-muted">
            <label htmlFor="voucher">Mã giảm giá</label>
            <div className="flex gap-2">
              <input id="voucher" className="input text-ink" value={voucher} onChange={(e) => setVoucher(e.target.value)} autoCapitalize="characters" />
              <button type="button" className="btn border border-brand-700 bg-white !text-brand-700" onClick={() => applyVoucher()}>
                Áp dụng
              </button>
            </div>
            {savedCodes.length > 0 && !voucherRes && (
              <div className="flex flex-wrap gap-1.5" aria-label="Mã đã lưu">
                {savedCodes.map((c) => (
                  <button key={c} type="button" className="chip" onClick={() => applyVoucher(c)}>
                    {c}
                  </button>
                ))}
              </div>
            )}
            {voucherRes && (
              <span role="status" className="text-mint-700" data-testid="voucher-ok">
                Đã áp mã {voucherRes.code}: {voucherRes.free_shipping ? 'miễn phí giao hàng' : `giảm ${formatVND(voucherRes.discount)}`}
              </span>
            )}
            {voucherMsg && (
              <span role="alert" className="text-red-700">
                {voucherMsg}
              </span>
            )}
          </div>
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
          <div className="flex items-baseline justify-between">
            <span>Tổng (miễn phí giao hàng)</span>
            <b className="text-xl text-brand-800" data-testid="total">
              {formatVND(payable)}
            </b>
          </div>
          <button type="submit" className="btn btn-primary !min-h-[52px] text-base" disabled={busy || hasOos}>
            {busy ? 'Đang gửi…' : 'Đặt hàng'}
          </button>
        </div>
      </div>
    </form>
  )
}
