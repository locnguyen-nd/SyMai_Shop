/** Máy quét USB gõ như bàn phím nhưng rất nhanh: mỗi ký tự cách nhau < 50ms rồi Enter. */
export const SCAN_MAX_GAP_MS = 50
export const SCAN_MIN_LEN = 4

/**
 * `times` = mốc thời gian (ms) của từng ký tự trong ô nhập; `length` = độ dài chuỗi trong ô.
 * Coi là quét khi mọi ký tự đều do phím gõ (không dán), đủ dài và mọi khoảng cách < 50ms.
 */
export function isScanBurst(times: number[], length: number, maxGap = SCAN_MAX_GAP_MS): boolean {
  if (times.length < SCAN_MIN_LEN || times.length !== length) return false
  for (let i = 1; i < times.length; i++) if (times[i] - times[i - 1] >= maxGap) return false
  return true
}
