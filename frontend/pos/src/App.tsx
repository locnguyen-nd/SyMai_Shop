import { useEffect } from 'react'
import { QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider } from 'react-router'
import { useAuth } from './auth/store'
import { queryClient } from './lib/queryClient'
import { router } from './router'
import { UpdateBanner } from './components/UpdateBanner'
import { ConfirmProvider } from './components/Confirm'
import { useBrandSync } from './lib/useBrandSync'

export function App() {
  const bootstrap = useAuth((s) => s.bootstrap)
  const status = useAuth((s) => s.status)
  useBrandSync()
  useEffect(() => {
    if (status === 'loading') void bootstrap()
  }, [bootstrap, status])
  useEffect(() => {
    // Đăng xuất / hết phiên: xoá cache để role sau không thấy dữ liệu role trước.
    if (status === 'anonymous') queryClient.clear()
  }, [status])

  return (
    <QueryClientProvider client={queryClient}>
      <ConfirmProvider>
        <RouterProvider router={router} />
        <UpdateBanner />
      </ConfirmProvider>
    </QueryClientProvider>
  )
}
