import { defineStore } from 'pinia'
import { createApiClient, errorMessage, type ApiClient, type User } from '~/api/client'

/**
 * Where the session lives.
 *
 * The refresh token is the only thing that outlives a page load, so it is the
 * only thing written to storage. The access token is kept in memory and
 * re-obtained by refreshing on boot: a token sitting in localStorage is
 * readable by any script that gets injected into the page, and the access
 * token is the one that actually opens doors.
 *
 * The backend rotates refresh tokens on every use and treats a replayed token
 * as theft, so refreshes are single-flighted here. Two tabs refreshing at the
 * same instant can still collide and sign the account out — the safe end of
 * that tradeoff, and the reason we never fire two refreshes ourselves.
 */
const REFRESH_TOKEN_KEY = 'gsl.refresh_token'

/** Refresh this far ahead of expiry rather than waiting for a 401. */
const REFRESH_SKEW_MS = 60_000

interface AuthState {
  user: User | null
  accessToken: string | null
  accessTokenExpiresAt: number | null
  refreshToken: string | null
  /** True from boot until the stored session has been restored (or found absent). */
  restoring: boolean
  /** In-flight refresh, so concurrent callers share one request. */
  pendingRefresh: Promise<string | null> | null
}

export const useAuthStore = defineStore('auth', {
  state: (): AuthState => ({
    user: null,
    accessToken: null,
    accessTokenExpiresAt: null,
    refreshToken: null,
    restoring: true,
    pendingRefresh: null,
  }),

  getters: {
    isAuthenticated: (state): boolean => state.user !== null,

    displayName: (state): string => state.user?.display_name ?? '',

    /** The name everyone else knows this account by, once it has chosen one. */
    username: (state): string => state.user?.username ?? '',

    /**
     * Whether the account still owes us a username. Accounts made before
     * usernames existed have none, and neither does one that arrived through
     * Discord, so the app asks for one before letting them get on with it.
     */
    needsUsername: (state): boolean => state.user !== null && !state.user.username,

    /** Roles are carried on the user; `admin` implies every other role. */
    hasRole:
      (state) =>
      (role: string): boolean => {
        const roles = state.user?.roles ?? []
        return roles.includes(role as never) || roles.includes('admin' as never)
      },
  },

  actions: {
    /** A client with no credentials, for the endpoints that take none. */
    client(): ApiClient {
      return createApiClient(useRuntimeConfig().public.apiBase)
    },

    /**
     * Restores a session from storage. Called once on the client at boot; a
     * missing or rejected refresh token simply leaves the app signed out.
     */
    async restore(): Promise<void> {
      this.restoring = true
      try {
        const stored = localStorage.getItem(REFRESH_TOKEN_KEY)
        if (!stored) {
          return
        }
        this.refreshToken = stored

        const token = await this.refresh()
        if (token) {
          await this.fetchUser()
        }
      } finally {
        this.restoring = false
      }
    },

    async register(
      email: string,
      password: string,
      username: string,
      displayName?: string,
    ): Promise<void> {
      const { data, error } = await this.client().POST('/auth/register', {
        body: {
          email,
          password,
          username,
          ...(displayName ? { display_name: displayName } : {}),
        },
      })
      if (error) {
        throw new Error(errorMessage(error, 'Could not create the account'))
      }

      this.applyTokens(data)
      await this.fetchUser()
    },

    /**
     * Claims a username for the signed-in account. The updated account comes
     * back from the server rather than being patched together here, so what
     * the app holds is what was actually stored.
     */
    async setUsername(username: string): Promise<void> {
      const token = await this.ensureAccessToken()
      if (!token) {
        throw new Error('Your session has expired. Sign in again.')
      }

      const { data, error } = await this.client().PATCH('/me', {
        headers: { Authorization: `Bearer ${token}` },
        body: { username },
      })
      if (error || !data) {
        throw new Error(errorMessage(error, 'Could not save that username'))
      }
      this.user = data
    },

    async login(email: string, password: string): Promise<void> {
      const { data, error } = await this.client().POST('/auth/login', {
        body: { email, password },
      })
      if (error) {
        throw new Error(errorMessage(error, 'Could not sign in'))
      }

      this.applyTokens(data)
      await this.fetchUser()
    },

    /**
     * Signs out. The stored session is cleared even if the call fails —
     * whatever happened on the server, this browser is done with the session.
     */
    async logout(allSessions = false): Promise<void> {
      const token = this.refreshToken
      this.clear()

      if (!token) {
        return
      }
      // The backend answers 204 whether or not the token was still live, so
      // there is nothing to branch on; a network failure is not worth
      // reporting to someone who just asked to leave.
      await this.client()
        .POST('/auth/logout', { body: { refresh_token: token, all_sessions: allSessions } })
        .catch(() => undefined)
    },

    /**
     * Exchanges the stored refresh token for a new pair. Returns the new
     * access token, or null when there is no usable session.
     */
    async refresh(): Promise<string | null> {
      if (this.pendingRefresh) {
        return this.pendingRefresh
      }
      if (!this.refreshToken) {
        return null
      }

      this.pendingRefresh = this.performRefresh().finally(() => {
        this.pendingRefresh = null
      })
      return this.pendingRefresh
    },

    async performRefresh(): Promise<string | null> {
      const token = this.refreshToken
      if (!token) {
        return null
      }

      const { data, error } = await this.client().POST('/auth/refresh', {
        body: { refresh_token: token },
      })
      if (error || !data) {
        // Expired, revoked, or unknown: the session is over.
        this.clear()
        return null
      }

      this.applyTokens(data)
      return this.accessToken
    },

    /**
     * Returns an access token that is good for the next request, refreshing
     * ahead of expiry so callers do not have to handle a 401 they could have
     * avoided.
     */
    async ensureAccessToken(): Promise<string | null> {
      const expiresAt = this.accessTokenExpiresAt
      const fresh = this.accessToken && expiresAt && Date.now() < expiresAt - REFRESH_SKEW_MS

      if (fresh) {
        return this.accessToken
      }
      return this.refresh()
    },

    async fetchUser(): Promise<void> {
      const token = await this.ensureAccessToken()
      if (!token) {
        this.clear()
        return
      }

      const { data, error } = await this.client().GET('/me', {
        headers: { Authorization: `Bearer ${token}` },
      })
      if (error || !data) {
        this.clear()
        return
      }
      this.user = data
    },

    applyTokens(tokens: { access_token: string; refresh_token?: string; expires_in: number }): void {
      this.accessToken = tokens.access_token
      this.accessTokenExpiresAt = Date.now() + tokens.expires_in * 1000

      if (tokens.refresh_token) {
        this.refreshToken = tokens.refresh_token
        if (import.meta.client) {
          localStorage.setItem(REFRESH_TOKEN_KEY, tokens.refresh_token)
        }
      }
    },

    clear(): void {
      this.user = null
      this.accessToken = null
      this.accessTokenExpiresAt = null
      this.refreshToken = null
      if (import.meta.client) {
        localStorage.removeItem(REFRESH_TOKEN_KEY)
      }
    },
  },
})
