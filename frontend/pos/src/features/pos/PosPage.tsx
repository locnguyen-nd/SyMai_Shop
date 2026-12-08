import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { formatVND } from '../../lib/format'
import { useAuth } from '../../auth/store'
import { Button } from '../../components/Button'
import { Card, PageHeader } from '../../components/Card'
import { TextField } from '../../components/Field'
import { useMinWidth } from '../../lib/useMediaQuery'
import { CartLineRow } from './CartLineRow'
import { selectActive, useCart, type CartLine } from './cartStore'
import { CustomerBox } from './CustomerBox'
import { GiftLineRow, GiftNotices } from './GiftLines'
import { GiftSwapDialog } from './GiftSwapDialog'
import { displayGifts, giftQtyGiven, pruneChoices, type DisplayGift, type GiftChoices } from './giftLogic'
import { useGiftChoices } from './giftStore'
import { usePosQuote } from './usePosQuote'
import { PinDialog } from './PinDialog'
import { DiscountDialog, type DiscountTarget } from './DiscountDialog'
import { calcTotals } from './money'
import { PaymentModal, type PayMode, type PaySession } from './PaymentModal'
import { ScanBox } from './ScanBox'

/** F-03 + F-13b: màn bán hàng POS. Desktop ≥ 1280: 2 cột + phím tắt; nhỏ hơn: 1 cột, thanh tổng tiền dính đáy. */
export function PosPage() {
  const qc = useQueryClient()
  const user = useAuth((s) => s.user)
  const desktop = useMinWidth('xl')
  const tabs = useCart((s) => s.tabs)
  const activeId = useCart((s) => s.activeId)
  const tab = useMemo(() => selectActive({ tabs, activeId }), [tabs, activeId])
  const cart = useCart.getState // actions ổn định

  const [selected, setSelected] = useState<string | null>(null)
  const [discountTarget, setDiscountTarget] = useState<DiscountTarget | null>(null)
  const [pay, setPay] = useState<PaySession | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const paySeq = useRef(0)
  const scanRef = useRef<HTMLInputElement>(null)
  const customerRef = useRef<HTMLInputElement>(null)

  // ---------- Quà tặng (chương trình C): server tính qua /pos/quote, thu ngân bỏ/đổi cần PIN OWNER ----------
  const { quote, failed: quoteFailed } = usePosQuote(tab.lines)
  const rawChoices = useGiftChoices((s) => s.byTab[tab.id])
  const choices: GiftChoices = useMemo(() => pruneChoices(rawChoices ?? {}, quote.gifts), [rawChoices, quote.gifts])
  const gifts = useMemo(() => displayGifts(quote.gifts, choices), [quote.gifts, choices])
  const [giftPin, setGiftPin] = useState<{ gift: DisplayGift; swap?: { unit: Schemas['SellableUnit']; qty: number } } | null>(null)
  const [swapTarget, setSwapTarget] = useState<DisplayGift | null>(null)
  useEffect(() => {
    if (!quoteFailed && quote.lines.length >= 0) useGiftChoices.getState().prune(tab.id, quote.gifts)
  }, [tab.id, quote.gifts, quoteFailed])

  const totals = useMemo(() => calcTotals(tab.lines, tab.orderDiscount), [tab.lines, tab.orderDiscount])
  const itemCount = tab.lines.reduce((s, l) => s + l.qty, 0)
  const selectedLine = tab.lines.find((l) => l.lid === selected) ?? tab.lines[tab.lines.length - 1]
  const modalOpen = pay !== null || discountTarget !== null || giftPin !== null || swapTarget !== null

  const focusScan = useCallback(() => {
    if (desktop) scanRef.current?.focus()
  }, [desktop])

  // Ô quét luôn focus (desktop): khi vào trang, khi đóng hộp thoại, khi bấm ra vùng trống.
  useEffect(() => {
    if (!modalOpen) focusScan()
  }, [modalOpen, focusScan, activeId])
  useEffect(() => {
    if (!desktop) return
    const onClick = (e: MouseEvent) => {
      if (!(e.target as HTMLElement).closest('input,select,textarea,button,a,dialog,[role=tab],[role=option]')) scanRef.current?.focus()
    }
    document.addEventListener('click', onClick)
    return () => document.removeEventListener('click', onClick)
  }, [desktop])

  function addItem(item: Schemas['SellableUnit']) {
    const lid = cart().addItem(item)
    setSelected(lid)
    setNotice(null)
    // Nạp các ĐVT khác của sản phẩm để đổi Lon ↔ Thùng trong dòng.
    if (item.product_id) {
      void qc
        .fetchQuery({
          queryKey: ['product', item.product_id],
          queryFn: () => unwrap(api.GET('/products/{id}', { params: { path: { id: item.product_id! } } })),
          staleTime: 60_000,
        })
        .then((p) =>
          cart().setLineUnits(
            lid,
            (p.units ?? []).map((u) => ({ unit_id: u.id ?? 0, name: u.name ?? '', factor: u.factor ?? 1, price: u.price ?? 0 })),
          ),
        )
        .catch(() => undefined)
    }
  }

  function openPay(mode: PayMode) {
    if (!tab.lines.length) {
      setNotice('Giỏ hàng đang trống — quét hoặc tìm sản phẩm trước.')
      return
    }
    setNotice(null)
    setPay({
      id: ++paySeq.current,
      mode,
      lines: tab.lines,
      customer: tab.customer,
      orderDiscount: tab.orderDiscount,
      note: tab.note,
      totals,
      giftChoices: choices,
      gifts,
    })
  }

  /** PRICE_CHANGED → lấy lại giá hiện hành của các SP trong giỏ rồi cho thu ngân kiểm tra lại. */
  async function refreshPrices() {
    const ids = [...new Set(tab.lines.map((l) => l.product_id))]
    const prices: Record<number, number> = {}
    await Promise.all(
      ids.map(async (id) => {
        try {
          const p = await unwrap(api.GET('/products/{id}', { params: { path: { id } } }))
          for (const u of p.units ?? []) if (u.id != null && u.price != null) prices[u.id] = u.price
        } catch {
          /* giữ giá cũ nếu không tải được */
        }
      }),
    )
    cart().applyPrices(prices)
    setPay(null)
    setNotice('Giá một số sản phẩm vừa thay đổi. Đã cập nhật giá mới vào giỏ — kiểm tra lại tổng tiền rồi thanh toán lại.')
  }

  // ---------- Phím tắt (chỉ desktop) ----------
  const hotkeyState = useRef({ openPay, selectedLine, modalOpen })
  useEffect(() => {
    hotkeyState.current = { openPay, selectedLine, modalOpen }
  })
  useEffect(() => {
    if (!desktop) return
    const onKey = (e: KeyboardEvent) => {
      const h = hotkeyState.current
      if (h.modalOpen) return
      const el = e.target as HTMLElement
      const typing = (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA') && (el as HTMLInputElement).value !== ''
      switch (e.key) {
        case 'F2':
          e.preventDefault()
          scanRef.current?.focus()
          scanRef.current?.select()
          break
        case 'F3': {
          e.preventDefault()
          if (h.selectedLine) document.querySelector<HTMLInputElement>(`[data-qty-lid="${h.selectedLine.lid}"]`)?.focus()
          break
        }
        case 'F4':
          e.preventDefault()
          customerRef.current?.focus()
          break
        case 'F6':
          e.preventDefault()
          setDiscountTarget({ kind: 'order' })
          break
        case 'F7':
          e.preventDefault()
          useCart.getState().addTab()
          break
        case 'F8':
          e.preventDefault()
          h.openPay('CASH')
          break
        case 'F9':
          e.preventDefault()
          h.openPay('BANK')
          break
        case 'F10':
          e.preventDefault()
          h.openPay('DEBT')
          break
        case 'Delete':
          if (typing || !h.selectedLine) return
          e.preventDefault()
          useCart.getState().removeLine(h.selectedLine.lid)
          break
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [desktop])

  const discountBase =
    discountTarget?.kind === 'line'
      ? (() => {
          const l = tab.lines.find((x) => x.lid === discountTarget.lid)
          return l ? l.price * l.qty : 0
        })()
      : totals.subtotal - totals.lineDiscount
  const discountCurrent =
    discountTarget?.kind === 'line' ? (tab.lines.find((l) => l.lid === discountTarget.lid)?.discount ?? 0) : tab.orderDiscount

  const empty = tab.lines.length === 0

  return (
    <>
      <PageHeader title="Bán hàng" />

      {/* Tab đơn (treo đơn) */}
      <div role="tablist" aria-label="Đơn đang bán" className="mb-3 flex items-center gap-2 overflow-x-auto pb-1">
        {tabs.map((t) => (
          <div key={t.id} className={`inline-flex shrink-0 items-center rounded-[10px] border ${t.id === activeId ? 'border-brand-700 bg-brand-50' : 'border-line bg-white'}`}>
            <button
              type="button"
              role="tab"
              aria-selected={t.id === activeId}
              onClick={() => useCart.getState().setActive(t.id)}
              className="min-h-11 px-3 text-base font-semibold"
            >
              {t.name}
              {t.lines.length > 0 && <span className="ml-1.5 rounded-full bg-brand-700 px-2 text-sm text-white">{t.lines.length}</span>}
            </button>
            {tabs.length > 1 && (
              <button
                type="button"
                aria-label={`Đóng ${t.name}`}
                onClick={() => useCart.getState().closeTab(t.id)}
                className="inline-flex size-11 items-center justify-center text-xl text-muted hover:text-red-700"
              >
                ×
              </button>
            )}
          </div>
        ))}
        <button
          type="button"
          onClick={() => useCart.getState().addTab()}
          aria-label="Thêm đơn mới (F7 – treo đơn)"
          className="inline-flex min-h-11 shrink-0 items-center rounded-[10px] border border-dashed border-brand-600 bg-white px-4 text-base font-semibold text-brand-800"
        >
          + Đơn
        </button>
        {desktop && <span className="ml-auto shrink-0 text-base text-muted">F2 quét · F3 SL · F4 khách · F6 giảm giá · F7 treo đơn · F8/F9/F10 thanh toán · Del xóa dòng</span>}
      </div>

      {notice && (
        <div role="alert" className="mb-3 flex items-start gap-3 rounded-xl bg-amber-100 px-4 py-3 text-base text-amber-800">
          <span className="flex-1">{notice}</span>
          <button type="button" onClick={() => setNotice(null)} className="min-h-11 shrink-0 font-semibold underline">Đã hiểu</button>
        </div>
      )}

      <div className="grid grid-cols-1 gap-3 xl:grid-cols-[minmax(0,1fr)_380px]">
        <div className="xl:col-start-1 xl:row-start-1">
          <ScanBox inputRef={scanRef} onAdd={addItem} showCamera={!desktop} />
        </div>

        <div className="xl:col-start-2 xl:row-start-1">
          <CustomerBox customer={tab.customer} onChange={(c) => cart().setCustomer(c)} inputRef={customerRef} />
        </div>

        <div className="xl:col-start-1 xl:row-start-2">
          {empty ? (
            <Card className="text-center text-base text-muted">Chưa có sản phẩm. Quét mã vạch hoặc gõ tên để thêm vào đơn.</Card>
          ) : (
            <ul aria-label="Giỏ hàng" className="m-0 flex list-none flex-col gap-2 p-0">
              {tab.lines.map((l: CartLine, i) => (
                <CartLineRow
                  key={l.lid}
                  line={l}
                  index={i}
                  selected={selectedLine?.lid === l.lid}
                  onSelect={() => setSelected(l.lid)}
                  onQty={(q) => cart().setQty(l.lid, q)}
                  onUnit={(u) => cart().changeUnit(l.lid, u)}
                  onDiscount={() => setDiscountTarget({ kind: 'line', lid: l.lid, name: l.product_name })}
                  onRemove={() => {
                    cart().removeLine(l.lid)
                    focusScan()
                  }}
                />
              ))}
              {gifts.map((g) => (
                <GiftLineRow
                  key={g.key}
                  gift={g}
                  onRemove={() => setGiftPin({ gift: g })}
                  onSwap={() => setSwapTarget(g)}
                  onRestore={() => useGiftChoices.getState().restore(tab.id, g.promotion_id)}
                />
              ))}
            </ul>
          )}
          {!empty && <div className="mt-2"><GiftNotices hints={quote.hints} warnings={quote.warnings} /></div>}
        </div>

        <aside aria-label="Tổng tiền" className="flex flex-col gap-3 xl:sticky xl:top-4 xl:col-start-2 xl:row-start-2 xl:self-start">
          <Card className="flex flex-col gap-2 text-base">
            <div className="flex justify-between"><span>Tạm tính</span><span data-testid="subtotal">{formatVND(totals.subtotal)}</span></div>
            {giftQtyGiven(gifts) > 0 && <div className="flex justify-between text-emerald-800" data-testid="gift-summary"><span>Quà tặng kèm</span><span>{giftQtyGiven(gifts)} món · 0</span></div>}
            <div className="flex items-center justify-between gap-2">
              <button type="button" onClick={() => setDiscountTarget({ kind: 'order' })} className="min-h-11 rounded-[10px] border border-dashed border-brand-600 px-3 text-base font-medium text-brand-800">
                Giảm giá đơn {desktop && '(F6)'}
              </button>
              <span data-testid="discount">{totals.discount > 0 ? `−${formatVND(totals.discount)}` : '0'}</span>
            </div>
            <div className="mt-1 flex items-baseline justify-between border-t border-line pt-3">
              <b>KHÁCH CẦN TRẢ</b>
              <b data-testid="total" className="text-3xl text-brand-800">{formatVND(totals.total)}</b>
            </div>
            <div className="mt-2 hidden flex-col gap-2 xl:flex">
              <Button size="lg" block disabled={empty} onClick={() => openPay('CASH')}>TIỀN MẶT <kbd className="ml-1 font-normal opacity-80">F8</kbd></Button>
              <Button size="lg" block variant="secondary" disabled={empty} onClick={() => openPay('BANK')}>CHUYỂN KHOẢN <kbd className="ml-1 font-normal opacity-60">F9</kbd></Button>
              <Button size="lg" block variant="secondary" disabled={empty} onClick={() => openPay('DEBT')}>GHI NỢ <kbd className="ml-1 font-normal opacity-60">F10</kbd></Button>
              <Button size="lg" block variant="secondary" disabled={empty} onClick={() => openPay('MIXED')}>KẾT HỢP</Button>
            </div>
          </Card>
          <TextField label="Ghi chú" value={tab.note} maxLength={200} onChange={(e) => cart().setNote(e.target.value)} />
        </aside>
      </div>

      {/* Thanh tổng tiền dính đáy (< xl) */}
      <div className="sticky bottom-16 z-10 -mx-4 mt-4 border-t border-line bg-white px-4 py-3 shadow-[0_-6px_18px_rgba(60,20,40,.08)] md:bottom-0 md:-mx-6 md:px-6 xl:hidden">
        <div className="flex items-center gap-3">
          <div className="min-w-0 flex-1 text-base">
            <div className="text-muted">
              {itemCount} món{totals.discount > 0 ? ` · giảm ${formatVND(totals.discount)}` : ''}
            </div>
            <b data-testid="total-mobile" className="text-2xl text-brand-800">{formatVND(totals.total)}</b>
          </div>
          <Button size="lg" className="min-h-14 px-7 text-lg" disabled={empty} onClick={() => openPay('CASH')}>
            Thanh toán
          </Button>
        </div>
      </div>

      <DiscountDialog
        target={discountTarget}
        base={discountBase}
        current={discountCurrent}
        maxPct={user?.max_discount_pct ?? 0}
        onClose={() => setDiscountTarget(null)}
        onApply={(amount) => {
          if (discountTarget?.kind === 'line') cart().setLineDiscount(discountTarget.lid, amount)
          else cart().setOrderDiscount(amount)
          setDiscountTarget(null)
        }}
      />

      <GiftSwapDialog
        gift={swapTarget}
        onClose={() => setSwapTarget(null)}
        onPick={(unit, qty) => {
          if (swapTarget) setGiftPin({ gift: swapTarget, swap: { unit, qty } })
          setSwapTarget(null)
        }}
      />

      <PinDialog
        action={giftPin ? 'GIFT_REMOVE' : null}
        onCancel={() => setGiftPin(null)}
        onApproved={(token) => {
          if (giftPin) {
            const { gift, swap } = giftPin
            useGiftChoices.getState().choose(tab.id, {
              promotion_id: gift.promotion_id,
              action: swap ? 'SWAP' : 'REMOVE',
              ...(swap ? { unit_id: swap.unit.unit_id, product_name: swap.unit.product_name, unit_name: swap.unit.unit_name, qty: swap.qty } : {}),
              approval_token: token,
              at: Date.now(),
            })
          }
          setGiftPin(null)
        }}
      />

      <PaymentModal
        session={pay}
        onClose={() => setPay(null)}
        onPaid={() => {
          useGiftChoices.getState().clear(tab.id)
          cart().finishActive()
          setSelected(null)
          void qc.invalidateQueries({ queryKey: ['products'] })
        }}
        onPriceChanged={() => void refreshPrices()}
      />
    </>
  )
}
