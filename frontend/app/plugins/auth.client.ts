/**
 * Restores the stored session before the app renders on the client.
 *
 * This is client-only on purpose: the refresh token lives in localStorage, so
 * the server has no way to know who is asking. Anything that renders
 * differently for a signed-in user has to wait for hydration — see the navbar's
 * `<ClientOnly>`.
 */
export default defineNuxtPlugin(async () => {
  await useAuthStore().restore()
})
