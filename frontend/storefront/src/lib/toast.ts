import { atom } from 'nanostores'

export interface Toast {
  id: number
  text: string
}
export const toast = atom<Toast | null>(null)
let seq = 0
let timer: ReturnType<typeof setTimeout> | undefined

/** Toast cố định đáy màn hình, tự tắt sau 4 giây. */
export function showToast(text: string) {
  clearTimeout(timer)
  toast.set({ id: ++seq, text })
  timer = setTimeout(() => toast.set(null), 4000)
}
