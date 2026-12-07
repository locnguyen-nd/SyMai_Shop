/** Số icon nhãn tối đa trên card (spec 6.3). */
export const MAX_CARD_ICONS = 3

/** 3 nhãn đầu (đã theo sort_order từ server) + phần còn lại để gom thành "+N". */
export function splitCardLabels<T>(labels: readonly T[] | undefined, max = MAX_CARD_ICONS): { shown: T[]; rest: T[] } {
  const all = labels ?? []
  return { shown: all.slice(0, max), rest: all.slice(max) }
}
