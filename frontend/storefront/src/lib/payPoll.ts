export const PAY_POLL_MS = 4000
export const PAY_POLL_MAX_MS = 10 * 60 * 1000

/** Dừng hỏi khi đã trả đủ, hoặc đơn đã hủy/trả (không còn chờ tiền). */
export function isPollDone(paymentStatus: string | undefined, status: string | undefined): boolean {
  return paymentStatus === 'PAID' || paymentStatus === 'REFUNDED' || status === 'CANCELLED' || status === 'RETURNED'
}
