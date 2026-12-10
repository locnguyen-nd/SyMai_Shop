import type { PublicCampaign, PublicPrize } from '@symai/api'

/** Logic thuần của vòng quay (A) và quay lấy số (B): hình học vòng quay, thông báo lỗi, ngày giờ, thẻ ảnh. */

/** Thời gian xoay vòng quay (ms); reduced-motion bỏ qua. */
export const WHEEL_DURATION_MS = 4600

export const sliceAngle = (n: number) => 360 / Math.max(n, 1)

/**
 * Góc quay tuyệt đối (độ) để ô `index` dừng đúng dưới mũi tên (ở đỉnh). Ô 0 có tâm ở đỉnh khi góc = 0, ô i tăng theo chiều kim đồng hồ.
 * Luôn quay thêm ít nhất `turns` vòng so với `current` và không bao giờ quay ngược. `jitter` ∈ [-1, 1] lệch tâm ô (tối đa 35% bề rộng ô, vẫn trong ô).
 */
export function targetRotation(current: number, index: number, n: number, turns = 5, jitter = 0): number {
  const a = sliceAngle(n)
  const j = Math.max(-1, Math.min(1, jitter)) * a * 0.35
  const wanted = (((360 - index * a - j) % 360) + 360) % 360
  const base = Math.ceil(current / 360) * 360
  return base + turns * 360 + wanted
}

/** Ô đang nằm dưới mũi tên ở góc `rotation` (để test và kiểm tra tính nhất quán). */
export function sliceUnderPointer(rotation: number, n: number): number {
  const a = sliceAngle(n)
  const pointer = (((360 - rotation) % 360) + 360) % 360
  return Math.floor(((pointer + a / 2) % 360) / a)
}

const toRad = (deg: number) => ((deg - 90) * Math.PI) / 180
/** Đường SVG của ô thứ i (tâm vòng quay tại 0,0, bán kính r). */
export function slicePath(i: number, n: number, r: number): string {
  const a = sliceAngle(n)
  const s = i * a - a / 2
  const e = i * a + a / 2
  const p = (deg: number) => `${(r * Math.cos(toRad(deg))).toFixed(2)} ${(r * Math.sin(toRad(deg))).toFixed(2)}`
  return `M0 0 L${p(s)} A${r} ${r} 0 ${a > 180 ? 1 : 0} 1 ${p(e)} Z`
}

export function shortenLabel(name: string, max = 16): string {
  const t = name.trim()
  return t.length <= max ? t : `${t.slice(0, max - 1).trimEnd()}…`
}

/** Màu ô (token thương hiệu): hai ô kề nhau (kể cả ô cuối với ô đầu) luôn khác màu. */
export const WHEEL_COLORS = [
  { bg: '#be185d', fg: '#ffffff' },
  { bg: '#fce7f3', fg: '#9d174d' },
  { bg: '#047857', fg: '#ffffff' },
  { bg: '#fef3c7', fg: '#92400e' },
] as const
export function sliceColors(n: number): (typeof WHEEL_COLORS)[number][] {
  const idx: number[] = []
  for (let i = 0; i < n; i++) {
    let k = i % 2 === 0 ? (i % 4 === 0 ? 0 : 2) : i % 4 === 1 ? 1 : 3
    if (i === n - 1 && n > 1) while (k === idx[i - 1] || k === idx[0]) k = (k + 1) % WHEEL_COLORS.length
    idx.push(k)
  }
  return idx.map((k) => WHEEL_COLORS[k])
}

export interface ProblemLike {
  status?: number
  code?: string
  message?: string
  fieldErrors?: Record<string, string>
}

/** Thông báo cho lỗi chống spam (Cloudflare Turnstile), kèm mã lỗi để shop báo lại; mã 110xxx/400020 là lỗi cấu hình site key. */
export function turnstileErrorMessage(e: unknown): string | null {
  const msg = String((e as Error | undefined)?.message ?? '')
  const code = (e as { code?: string } | undefined)?.code
  if (code === 'CAPTCHA_FAILED') return 'Máy chủ từ chối xác thực chống spam (mã CAPTCHA_FAILED). Vui lòng tải lại trang rồi thử lại; nếu vẫn lỗi hãy báo shop.'
  if (!msg.startsWith('TURNSTILE')) return null
  const [kind, c] = msg.split(':')
  const tag = c ? `${kind} ${c}` : kind
  return `Không xác thực được chống spam (mã ${tag}). Vui lòng tải lại trang rồi thử lại; nếu vẫn lỗi hãy chụp màn hình báo shop.`
}

/** Thông báo thân thiện cho lỗi API của chương trình (không lộ lý do chi tiết). */
export function campaignErrorMessage(e: unknown): string {
  const err = (e ?? {}) as ProblemLike
  if (err.status === 429 || err.code === 'RATE_LIMITED') return 'Bạn thao tác quá nhanh. Vui lòng thử lại sau ít phút.'
  if (err.code === 'CAMPAIGN_NOT_ACTIVE') return 'Chương trình hiện chưa mở hoặc đã kết thúc.'
  if (err.code === 'NUMBERS_EXHAUSTED') return 'Rất tiếc, số đã được phát hết.'
  if (err.code === 'NO_SPIN_AVAILABLE') return 'Hiện chưa có lượt quay phù hợp cho số điện thoại này.'
  if (err.status === 422) {
    const first = Object.values(err.fieldErrors ?? {})[0]
    return first || 'Thông tin chưa hợp lệ, vui lòng kiểm tra lại.'
  }
  const ts = turnstileErrorMessage(e)
  if (ts) return ts
  if (err.status === 503) return 'Hệ thống tạm thời chưa sẵn sàng, vui lòng thử lại sau ít phút.'
  if (err.status === 0 || err.code === 'NETWORK_ERROR') return 'Mất kết nối, vui lòng thử lại.'
  return 'Có lỗi xảy ra, vui lòng thử lại sau.'
}

const dtf = new Intl.DateTimeFormat('vi-VN', { timeZone: 'Asia/Ho_Chi_Minh', hour: '2-digit', minute: '2-digit', day: '2-digit', month: '2-digit', year: 'numeric' })
const df = new Intl.DateTimeFormat('vi-VN', { timeZone: 'Asia/Ho_Chi_Minh', day: '2-digit', month: '2-digit', year: 'numeric' })
export const formatDateTimeVN = (iso: string) => dtf.format(new Date(iso))
export const formatDateVN = (iso: string) => df.format(new Date(iso))

/** "Còn 20 giờ 5 phút" cho cửa sổ quay (làm tròn xuống phút). */
export function remainingText(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return ''
  const ms = Date.parse(iso) - now
  if (ms <= 0) return 'Đã hết hạn'
  const m = Math.floor(ms / 60_000)
  const d = Math.floor(m / 1440)
  const h = Math.floor((m % 1440) / 60)
  if (d > 0) return `Còn ${d} ngày ${h} giờ`
  if (h > 0) return `Còn ${h} giờ ${m % 60} phút`
  return `Còn ${m} phút`
}

/** Dòng thông báo ngày công bố, ví dụ "Công bố tại cửa hàng lúc 12:00 31/12/2026". */
export function announceText(iso: string | null | undefined): string {
  return iso ? `Công bố tại cửa hàng lúc ${formatDateTimeVN(iso)}` : 'Shop sẽ thông báo ngày công bố tại cửa hàng'
}

export function pickCampaign(list: PublicCampaign[], kind: 'WHEEL' | 'NUMBER'): PublicCampaign | undefined {
  const of = list.filter((c) => c.kind === kind)
  const running = of.find((c) => !(kind === 'NUMBER' && c.announced_at))
  return running ?? of[0]
}

export const prizeKindLabel: Record<PublicPrize['kind'], string> = {
  NONE: 'Chúc may mắn',
  VOUCHER: 'Mã giảm giá',
  POINTS: 'Điểm tích lũy',
  PHYSICAL: 'Quà tặng',
}

// ---------------------------------------------------------------- Pháo giấy
export interface ConfettiPiece {
  left: number // %
  delay: number // s
  duration: number // s
  size: number // px
  color: string
  rotate: number
  drift: number // px
}
const CONFETTI_COLORS = ['#be185d', '#f472b6', '#34d399', '#fbbf24', '#7c3aed', '#38bdf8']
/** Danh sách mảnh pháo giấy (rand tiêm vào để test xác định). */
export function confettiPieces(count: number, rand: () => number = Math.random): ConfettiPiece[] {
  return Array.from({ length: count }, (_, i) => ({
    left: Math.round(rand() * 100),
    delay: Math.round(rand() * 6) / 10,
    duration: 2 + Math.round(rand() * 15) / 10,
    size: 6 + Math.round(rand() * 6),
    color: CONFETTI_COLORS[i % CONFETTI_COLORS.length],
    rotate: Math.round(rand() * 360),
    drift: Math.round((rand() - 0.5) * 120),
  }))
}

// ---------------------------------------------------------------- Thẻ ảnh để tải về (canvas)
export interface CardSpec {
  title: string
  big: string
  lines: string[]
  footer: string
}

/** Chia chữ theo bề rộng tối đa (đo bằng hàm measure, thường là ctx.measureText). */
export function wrapText(text: string, maxWidth: number, measure: (s: string) => number): string[] {
  const out: string[] = []
  for (const para of text.split('\n')) {
    let line = ''
    for (const w of para.split(/\s+/).filter(Boolean)) {
      const t = line ? `${line} ${w}` : w
      if (line && measure(t) > maxWidth) {
        out.push(line)
        line = w
      } else line = t
    }
    out.push(line)
  }
  return out
}

/** Vẽ thẻ 1080x1350 lên canvas (nền gradient thương hiệu, số/mã lớn ở giữa). */
export function drawCard(canvas: HTMLCanvasElement, spec: CardSpec): void {
  const W = 1080
  const H = 1350
  canvas.width = W
  canvas.height = H
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  const g = ctx.createLinearGradient(0, 0, W, H)
  g.addColorStop(0, '#be185d')
  g.addColorStop(1, '#f472b6')
  ctx.fillStyle = g
  ctx.fillRect(0, 0, W, H)
  ctx.fillStyle = '#ffffff'
  ctx.beginPath()
  ctx.roundRect(60, 60, W - 120, H - 120, 48)
  ctx.fill()
  ctx.textAlign = 'center'
  ctx.fillStyle = '#9d174d'
  ctx.font = '700 44px "Be Vietnam Pro", system-ui, sans-serif'
  ctx.fillText('SỸ MAI SHOP', W / 2, 170)
  ctx.fillStyle = '#5f5866'
  ctx.font = '600 38px "Be Vietnam Pro", system-ui, sans-serif'
  wrapText(spec.title, W - 260, (s) => ctx.measureText(s).width).forEach((l, i) => ctx.fillText(l, W / 2, 270 + i * 54))
  ctx.fillStyle = '#be185d'
  let size = 220
  ctx.font = `800 ${size}px "Be Vietnam Pro", system-ui, sans-serif`
  while (ctx.measureText(spec.big).width > W - 220 && size > 60) {
    size -= 10
    ctx.font = `800 ${size}px "Be Vietnam Pro", system-ui, sans-serif`
  }
  ctx.fillText(spec.big, W / 2, 640)
  ctx.fillStyle = '#1f1a24'
  ctx.font = '500 40px "Be Vietnam Pro", system-ui, sans-serif'
  let y = 770
  for (const line of spec.lines) for (const l of wrapText(line, W - 260, (s) => ctx.measureText(s).width)) ((ctx.fillText(l, W / 2, y)), (y += 58))
  ctx.fillStyle = '#5f5866'
  ctx.font = '500 34px "Be Vietnam Pro", system-ui, sans-serif'
  wrapText(spec.footer, W - 260, (s) => ctx.measureText(s).width).forEach((l, i) => ctx.fillText(l, W / 2, H - 200 + i * 48))
}

/** Tạo thẻ rồi tải về dạng PNG (không gửi gì lên mạng). */
export function downloadCard(spec: CardSpec, filename: string): void {
  const canvas = document.createElement('canvas')
  drawCard(canvas, spec)
  canvas.toBlob((blob) => {
    if (!blob) return
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = filename
    document.body.append(a)
    a.click()
    a.remove()
    setTimeout(() => URL.revokeObjectURL(url), 2000)
  }, 'image/png')
}

export const numberCard = (c: { name: string }, numberText: string, announce: string | null): CardSpec => ({
  title: c.name,
  big: numberText,
  lines: ['Số dự thưởng của bạn', announce ? announceText(announce) : 'Shop sẽ thông báo ngày công bố'],
  footer: 'Mang số này và số điện thoại đã đăng ký đến cửa hàng khi trúng giải.',
})
