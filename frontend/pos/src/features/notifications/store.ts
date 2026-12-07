import { create } from 'zustand'
import { pushBell, type BellItem } from './logic'

interface BellState {
  items: BellItem[]
  unread: number
  connected: boolean
  add: (i: BellItem) => void
  markRead: () => void
  setConnected: (v: boolean) => void
  clear: () => void
}

export const useBell = create<BellState>((set) => ({
  items: [],
  unread: 0,
  connected: false,
  add: (i) => set((s) => {
    const items = pushBell(s.items, i)
    return items === s.items ? s : { items, unread: s.unread + 1 }
  }),
  markRead: () => set({ unread: 0 }),
  setConnected: (connected) => set({ connected }),
  clear: () => set({ items: [], unread: 0, connected: false }),
}))
