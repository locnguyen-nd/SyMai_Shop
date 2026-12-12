import { ApiError } from '@symai/api'
import { env } from './env'
import { useAuth } from '../auth/store'

/** Lấy ảnh/PDF hóa đơn do server vẽ (đúng bố cục máy in nhiệt): GET /orders/{id}/receipt?format=png|pdf. */
export async function fetchReceiptFile(orderId: number, format: 'png' | 'pdf', paper: 58 | 80): Promise<Blob> {
  const token = useAuth.getState().token
  const res = await fetch(`${env.apiBase}/orders/${orderId}/receipt?format=${format}&paper=${paper}`, {
    credentials: 'include',
    headers: token ? { Authorization: `Bearer ${token}` } : {},
  })
  if (!res.ok) throw new ApiError(res.status, { title: 'Không tạo được file hóa đơn' })
  return await res.blob()
}

export const receiptFileName = (code: string, ext: 'png' | 'pdf') => `hoa-don-${code.replace(/[^A-Za-z0-9_-]/g, '')}.${ext}`

/** Lưu về máy (tải xuống). */
export function downloadBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.append(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}

export type ShareResult = 'shared' | 'cancelled' | 'unsupported'

/** Web Share API (điện thoại: chọn Zalo/Messenger… trong bảng chia sẻ). Trình duyệt không hỗ trợ file → 'unsupported'. */
export async function shareReceiptFile(blob: Blob, code: string, text: string): Promise<ShareResult> {
  const file = new File([blob], receiptFileName(code, 'png'), { type: 'image/png' })
  const nav = navigator as Navigator & { canShare?: (d: ShareData) => boolean }
  if (!nav.share || !nav.canShare?.({ files: [file] })) return 'unsupported'
  try {
    await nav.share({ files: [file], title: `Hóa đơn ${code}`, text })
    return 'shared'
  } catch (e) {
    return (e as DOMException)?.name === 'AbortError' ? 'cancelled' : 'unsupported'
  }
}

/** Số điện thoại VN 0xxxxxxxxx (bỏ khoảng trắng, đổi +84/84 → 0). */
export function localPhone(p: string | null | undefined): string {
  const d = (p ?? '').replace(/\D/g, '')
  if (d.startsWith('84')) return '0' + d.slice(2)
  return d
}

export type ChatApp = 'zalo' | 'messenger'

/** Link mở cuộc trò chuyện: Zalo theo SĐT khách (nếu có), Messenger mở trang Messenger. */
export function chatUrl(app: ChatApp, customerPhone?: string | null): string {
  if (app === 'zalo') {
    const ph = localPhone(customerPhone)
    return ph.length >= 9 ? `https://zalo.me/${ph}` : 'https://chat.zalo.me/'
  }
  return 'https://www.messenger.com/'
}

export const receiptShareText = (code: string, total: number, shop = 'Sỹ Mai Shop') =>
  `${shop} gửi hóa đơn ${code}, tổng ${new Intl.NumberFormat('vi-VN').format(total)}đ. Cảm ơn quý khách!`
