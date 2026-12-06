import { createApiClient } from '@symai/api'
import { env } from './env'
import { useAuth } from '../auth/store'

/** Client API dùng chung cho toàn app (types sinh từ docs/04-api/openapi.yaml). */
export const api = createApiClient({
  baseUrl: env.apiBase,
  auth: {
    getToken: () => useAuth.getState().token,
    refresh: () => useAuth.getState().refresh(),
    onSessionExpired: () => useAuth.getState().clear(),
  },
})
