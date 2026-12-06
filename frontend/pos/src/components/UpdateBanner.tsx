import { useRegisterSW } from 'virtual:pwa-register/react'

/**
 * PWA (M-06): không tự reload khi có bản mới để không cắt ngang đơn đang bán;
 * hiện banner để nhân viên bấm "Tải lại" khi rảnh.
 */
export function UpdateBanner() {
  const {
    needRefresh: [needRefresh, setNeedRefresh],
    updateServiceWorker,
  } = useRegisterSW()
  if (!needRefresh) return null
  return (
    <div role="status" className="fixed inset-x-3 bottom-20 z-50 flex items-center gap-3 rounded-card bg-ink p-3 text-white shadow-lg md:right-4 md:bottom-4 md:left-auto md:max-w-sm">
      <span className="flex-1 text-sm">Có phiên bản mới của ứng dụng.</span>
      <button type="button" className="min-h-11 rounded-lg px-3 text-sm text-white/80" onClick={() => setNeedRefresh(false)}>
        Để sau
      </button>
      <button type="button" className="min-h-11 rounded-lg bg-brand-600 px-3 text-sm font-semibold" onClick={() => void updateServiceWorker(true)}>
        Tải lại
      </button>
    </div>
  )
}
