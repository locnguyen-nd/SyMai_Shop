import { useEffect, useRef, useState, type RefObject } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { formatDate, formatVND } from '../../lib/format'
import { Icon } from '../../components/Icon'
import { BarcodeScanner } from '../../components/scanner/BarcodeScanner'
import { isNearExpiry } from './expiry'
import { isScanBurst } from './scanTiming'

type Sellable = Schemas['SellableUnit']

const DEBOUNCE_MS = 150

/**
 * Ô quét / tìm: input kết thúc Enter với các ký tự cách < 50ms = quét (→ ?barcode=);
 * gõ tay debounce 150ms → ?q= (dropdown, mũi tên + Enter chọn).
 */
export function ScanBox({
  inputRef,
  onAdd,
  showCamera,
}: {
  inputRef: RefObject<HTMLInputElement>
  onAdd: (item: Sellable) => void
  showCamera: boolean
}) {
  const qc = useQueryClient()
  const [text, setText] = useState('')
  const [debounced, setDebounced] = useState('')
  const [active, setActive] = useState(0)
  const [status, setStatus] = useState<{ ok: boolean; msg: string } | null>(null)
  const [camera, setCamera] = useState(false)
  const times = useRef<number[]>([])

  useEffect(() => {
    const t = window.setTimeout(() => setDebounced(text.trim()), DEBOUNCE_MS)
    return () => window.clearTimeout(t)
  }, [text])

  const lookup = (q: string) => ({
    queryKey: ['pos-lookup', 'q', q],
    queryFn: () => unwrap(api.GET('/pos/lookup', { params: { query: { q } } })),
    staleTime: 30_000,
  })
  const results = useQuery({ ...lookup(debounced), enabled: debounced.length > 0 })
  const items = debounced === text.trim() ? (results.data?.items ?? []) : []

  function reset() {
    setText('')
    setDebounced('')
    setActive(0)
    times.current = []
  }

  function add(item: Sellable) {
    onAdd(item)
    setStatus({ ok: true, msg: `Đã thêm: ${item.product_name} (${item.unit_name})` })
    reset()
  }

  async function scan(code: string) {
    try {
      const res = await unwrap(api.GET('/pos/lookup', { params: { query: { barcode: code } } }))
      const hit = res.items?.[0]
      if (hit) add(hit)
      else setStatus({ ok: false, msg: `Không tìm thấy mã vạch ${code}` })
    } catch (e) {
      setStatus({ ok: false, msg: e instanceof ApiError && e.status === 404 ? `Không tìm thấy mã vạch ${code}` : 'Không tra được mã vạch, thử lại' })
    }
  }

  async function onEnter() {
    const value = text.trim()
    if (!value) return
    const wasScan = isScanBurst(times.current, text.length)
    // Mã vạch gõ tay (toàn số, dài) cũng tra theo barcode.
    if (wasScan || /^\d{8,14}$/.test(value)) {
      reset()
      await scan(value)
      return
    }
    const list = items.length ? items : ((await qc.fetchQuery(lookup(value)).catch(() => null))?.items ?? [])
    const pick = list[active] ?? list[0]
    if (pick) add(pick)
    else setStatus({ ok: false, msg: `Không tìm thấy "${value}"` })
  }

  return (
    <div className="relative">
      <div className="flex gap-2">
        <div className="relative min-w-0 flex-1">
          <label htmlFor="pos-scan" className="sr-only">Quét mã hoặc tìm sản phẩm</label>
          <span className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted"><Icon name="search" /></span>
          <input
            id="pos-scan"
            ref={inputRef}
            type="text"
            inputMode="search"
            enterKeyHint="search"
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            role="combobox"
            aria-expanded={items.length > 0}
            aria-controls="pos-scan-list"
            aria-autocomplete="list"
            placeholder='Quét mã / tìm "mej 0"…  (F2)'
            value={text}
            onChange={(e) => {
              setText(e.target.value)
              setActive(0)
              if (!e.target.value) times.current = []
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault()
                void onEnter()
              } else if (e.key === 'ArrowDown' && items.length) {
                e.preventDefault()
                setActive((a) => Math.min(a + 1, items.length - 1))
              } else if (e.key === 'ArrowUp' && items.length) {
                e.preventDefault()
                setActive((a) => Math.max(a - 1, 0))
              } else if (e.key === 'Escape') {
                reset()
              } else if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
                times.current.push(performance.now())
              }
            }}
            className="min-h-12 w-full rounded-[10px] border-2 border-brand-700 bg-white pr-3 pl-10 text-base focus:ring-2 focus:ring-brand-100 focus:outline-none"
          />
        </div>
        {showCamera && (
          <button
            type="button"
            onClick={() => setCamera(true)}
            aria-label="Quét bằng camera"
            className="inline-flex size-12 shrink-0 items-center justify-center rounded-[10px] bg-brand-700 text-base text-white"
          >
            <Icon name="scan" size={24} />
          </button>
        )}
      </div>

      {items.length > 0 && (
        <ul
          id="pos-scan-list"
          role="listbox"
          aria-label="Gợi ý sản phẩm"
          className="absolute inset-x-0 z-30 mt-1 max-h-80 list-none overflow-y-auto rounded-xl border border-line bg-white p-1 shadow-lg"
        >
          {items.map((it, i) => (
            <li key={it.unit_id} role="option" aria-selected={i === active}>
              <button
                type="button"
                onMouseEnter={() => setActive(i)}
                onClick={() => add(it)}
                className={`flex min-h-12 w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-base ${i === active ? 'bg-brand-50' : ''}`}
              >
                <span className="min-w-0 flex-1">
                  <b className="block truncate">{it.product_name}</b>
                  <span className="text-muted">
                    {it.unit_name} · Tồn {it.available_base_qty}
                    {it.nearest_expiry && (
                      <span className={isNearExpiry(it.nearest_expiry) ? ' text-amber-800' : ''}> · HSD {formatDate(it.nearest_expiry)}</span>
                    )}
                  </span>
                </span>
                <b className="shrink-0">{formatVND(it.price)}</b>
              </button>
            </li>
          ))}
        </ul>
      )}
      {debounced && debounced === text.trim() && results.isSuccess && items.length === 0 && (
        <p className="m-0 mt-1 text-base text-muted">Không có sản phẩm khớp "{debounced}"</p>
      )}
      {camera && (
        <BarcodeScanner
          // Quét liên tục: giữ camera mở để quét nhiều món; bấm Đóng khi xong.
          onDetect={(code) => void scan(code)}
          onClose={() => setCamera(false)}
        />
      )}
      <p role="status" aria-live="polite" className={`m-0 mt-1 min-h-6 text-base ${status ? (status.ok ? 'text-emerald-700' : 'text-red-800') : ''}`}>
        {status?.msg}
      </p>
    </div>
  )
}
