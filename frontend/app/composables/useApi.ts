import type { Middleware } from 'openapi-fetch'
import { createApiClient, type ApiClient } from '~/api/client'

/**
 * The authenticated API client.
 *
 * Every request gets a valid access token attached — the store refreshes ahead
 * of expiry, so a 401 here means the session is genuinely over rather than
 * merely stale. When that happens the session is cleared, which flips the UI
 * back to signed out wherever it is watching the store.
 *
 * Use this for anything that needs a signed-in user. The auth endpoints
 * themselves take no credentials and live on the store.
 */
export function useApi(): ApiClient {
  const auth = useAuthStore()
  const client = createApiClient(useRuntimeConfig().public.apiBase)

  const authMiddleware: Middleware = {
    async onRequest({ request }) {
      const token = await auth.ensureAccessToken()
      if (token) {
        request.headers.set('Authorization', `Bearer ${token}`)
      }
      return request
    },

    async onResponse({ response }) {
      if (response.status === 401) {
        auth.clear()
      }
      return response
    },
  }

  client.use(authMiddleware)
  return client
}
