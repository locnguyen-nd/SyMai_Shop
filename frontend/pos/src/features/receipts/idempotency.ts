import { newIdempotencyKey } from '@symai/api'

/**
 * Giữ Idempotency-Key ổn định cho cùng 1 payload: bấm lại sau timeout dùng lại key cũ,
 * đổi nội dung thì sinh key mới (server sẽ từ chối key cũ với payload khác: IDEMPOTENCY_CONFLICT).
 */
export function createKeyHolder(gen: () => string = newIdempotencyKey) {
  let sig: string | undefined
  let key: string | undefined
  return {
    keyFor(payload: unknown): string {
      const s = JSON.stringify(payload)
      if (!key || s !== sig) {
        sig = s
        key = gen()
      }
      return key
    },
    /** Gọi sau khi thành công để lần thao tác mới có key mới. */
    reset() {
      sig = undefined
      key = undefined
    },
  }
}
