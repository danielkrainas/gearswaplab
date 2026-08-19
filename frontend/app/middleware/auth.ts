/**
 * Guards pages that need a signed-in user.
 *
 * The session lives in localStorage, so only the client can answer "who is
 * this" — the guard is a no-op on the server. Pages using it must also be
 * marked `ssr: false` in nuxt.config, or the server would render content for
 * a user it cannot identify and the client would tear it down on redirect.
 */
export default defineNuxtRouteMiddleware((to) => {
  if (import.meta.server) {
    return
  }

  const auth = useAuthStore()
  if (auth.restoring) {
    return
  }

  if (!auth.isAuthenticated) {
    return navigateTo({ path: '/login', query: { redirect: to.fullPath } })
  }

  // An account with no username has one thing to do first. The welcome page
  // is where that is done, so it is the one guarded page that lets an account
  // without one through.
  if (auth.needsUsername && to.path !== '/welcome') {
    return navigateTo({ path: '/welcome', query: { redirect: to.fullPath } })
  }
})
