import { useEffect, useState } from 'react'
import type { StoreOrderResult } from '../lib/types'
import { formatVND } from '../lib/format'
import { loadLastOrder } from '../lib/storage'
import WheelBanner from './lottery/WheelBanner'
import { orderGifts } from '../lib/gifts'
import { OrderGifts } from './GiftPromo'

const BANKS: Record<string, string> = { '970436': 'Vietcombank', '970422': 'MB Bank', '970415': 'VietinBank', '970418': 'BIDV', '970407': 'Techcombank' }

export default function SuccessView() {
  const [order, setOrder] = useState<StoreOrderResult | null>(null)
  const [loaded, setLoaded] = useState(false)
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    setOrder(loadLastOrder<StoreOrderResult>())
    setLoaded(true)
  }, [])

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text)
    } catch {
      const ta = document.createElement('textarea')
      ta.value = text
      document.body.appendChild(ta)
      ta.select()
      document.execCommand('copy')
      ta.remove()
    }
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }

  if (!loaded) return <div className="min-h-[40vh]" aria-busy="true" />
  if (!order) {
    return (
      <div className="flex flex-col items-center gap-3 rounded-xl bg-white p-8 text-center">
        <p className="m-0 font-semibold">Không tìm thấy đơn vừa đặt trên thiết bị này.</p>
        <a href="/tra-cuu-don" className="btn btn-primary">
          Tra cứu đơn hàng
        </a>
      </div>
    )
  }

  const qr = order.vietqr
  return (
    <div className="mx-auto flex max-w-md flex-col items-center gap-3.5 text-center">
      <div className="flex h-16 w-16 items-center justify-center rounded-full bg-mint-50">
        <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="#047857" strokeWidth="2.5" aria-hidden="true">
          <path d="m5 12 5 5 9-10" />
        </svg>
      </div>
      <h1 className="m-0 text-[22px]">Đặt hàng thành công!</h1>
      <div className="flex items-center gap-2 rounded-[10px] border border-line-soft bg-white px-3.5 py-1.5">
        <span className="text-muted">Mã đơn</span>
        <b className="text-lg tracking-wide" data-testid="order-code">
          {order.code}
        </b>
        <button type="button" aria-label="Sao chép mã đơn" className="inline-flex min-h-11 min-w-11 items-center justify-center font-semibold text-brand-700" onClick={() => copy(order.code)}>
          {copied ? 'Đã chép' : 'Copy'}
        </button>
      </div>
      <p className="m-0 text-muted">
        Tổng thanh toán: <b className="text-brand-800">{formatVND(order.total)}</b> (miễn phí giao hàng)
      </p>

      <OrderGifts gifts={orderGifts(order)} />

      {qr ? (
        <section aria-label="Chuyển khoản" className="flex w-full flex-col items-center gap-2.5 rounded-2xl border border-line-soft bg-white p-4">
          <img src={qr.image_url} alt="Mã VietQR" width={190} height={190} className="h-[190px] w-[190px] rounded-[10px] border border-line" />
          <div className="leading-[22px]">
            {BANKS[qr.bank_bin ?? ''] ?? 'Ngân hàng'} · {qr.account_no} · {qr.account_name}
            <br />
            Số tiền: <b className="text-mint-700">{formatVND(qr.amount ?? order.total)}</b>
            <br />
            Nội dung: <b>{qr.content ?? order.code}</b>
          </div>
          <p className="m-0 text-xs text-muted">Đã chuyển? Shop sẽ xác nhận và nhắn lại cho bạn.</p>
        </section>
      ) : (
        <p className="m-0 w-full rounded-xl bg-white p-3 text-muted">Thanh toán khi nhận hàng (COD). Shop sẽ liên hệ xác nhận đơn.</p>
      )}

      <a href={order.zalo_link} target="_blank" rel="noopener noreferrer" onClick={() => void copy(order.code)} className="btn w-full bg-zalo !text-white">
        Gửi mã đơn qua Zalo
      </a>
      <a href={order.messenger_link} target="_blank" rel="noopener noreferrer" className="btn w-full bg-messenger !text-white">
        Gửi qua Messenger
      </a>
      <WheelBanner />
      <a href="/danh-muc" className="inline-flex min-h-11 min-w-11 items-center font-semibold">
        Tiếp tục mua sắm
      </a>
      <a href="/tra-cuu-don" className="inline-flex min-h-11 items-center text-sm">
        Tra cứu đơn: mã đơn + 4 số cuối SĐT
      </a>
    </div>
  )
}
