import { QueryClient } from '@tanstack/react-query'
import { ApiError } from '@symai/api'

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      refetchOnWindowFocus: false,
      // Không retry lỗi 4xx (quyền, validate); retry 1 lần lỗi mạng/5xx.
      retry: (count, err) => !(err instanceof ApiError && err.status >= 400 && err.status < 500) && count < 1,
    },
  },
})
