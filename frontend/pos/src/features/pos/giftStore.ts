import { create } from 'zustand'
import { choicesFresh, pruneChoices, type GiftChoice, type GiftChoices } from './giftLogic'
import type { QuoteGift } from '@symai/api'

/** Lựa chọn bỏ/đổi quà theo tab đơn (không lưu localStorage: token PIN chỉ sống 2 phút). */
interface GiftState {
  byTab: Record<string, GiftChoices>
  choose(tabId: string, c: GiftChoice): void
  restore(tabId: string, promotionId: number): void
  prune(tabId: string, gifts: QuoteGift[]): void
  clear(tabId: string): void
  refreshTokens(tabId: string, token: string): void
}

export const useGiftChoices = create<GiftState>()((set) => ({
  byTab: {},
  choose: (tabId, c) => set((s) => ({ byTab: { ...s.byTab, [tabId]: { ...s.byTab[tabId], [c.promotion_id]: c } } })),
  restore: (tabId, pid) =>
    set((s) => {
      const { [pid]: _gone, ...rest } = s.byTab[tabId] ?? {}
      return { byTab: { ...s.byTab, [tabId]: rest } }
    }),
  prune: (tabId, gifts) =>
    set((s) => {
      const cur = s.byTab[tabId]
      if (!cur) return s
      const next = pruneChoices(cur, gifts)
      return Object.keys(next).length === Object.keys(cur).length ? s : { byTab: { ...s.byTab, [tabId]: next } }
    }),
  clear: (tabId) =>
    set((s) => {
      const { [tabId]: _gone, ...rest } = s.byTab
      return { byTab: rest }
    }),
  refreshTokens: (tabId, token) =>
    set((s) => ({
      byTab: {
        ...s.byTab,
        [tabId]: Object.fromEntries(Object.entries(s.byTab[tabId] ?? {}).map(([k, v]) => [k, { ...v, approval_token: token, at: Date.now() }])),
      },
    })),
}))

export { choicesFresh }
