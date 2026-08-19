<script setup lang="ts">
/**
 * The one thing an account can be missing.
 *
 * Usernames arrived after the first accounts did, and an account that signs in
 * through Discord never picks one on the way in, so both land here: signed in,
 * with nothing to be called. The guard sends them here from wherever they were
 * going and this page sends them back on once they have a name.
 */
definePageMeta({ middleware: 'auth' })
useHead({ title: 'Choose a username' })

const auth = useAuthStore()
const route = useRoute()

/** The same shape the API accepts, so a bad name is caught before the trip. */
const USERNAME_PATTERN = /^[A-Za-z0-9][A-Za-z0-9_-]*$/
const MIN_USERNAME_LENGTH = 3
const MAX_USERNAME_LENGTH = 32

const username = ref('')
const error = ref('')
const submitting = ref(false)

/** Where they were headed when the guard stopped them. */
const goingTo = computed(() => {
  const redirect = route.query.redirect
  return typeof redirect === 'string' && redirect.startsWith('/') ? redirect : '/account'
})

const usernameOk = computed(
  () =>
    username.value.length >= MIN_USERNAME_LENGTH &&
    username.value.length <= MAX_USERNAME_LENGTH &&
    USERNAME_PATTERN.test(username.value),
)
const usernameWrong = computed(() => username.value.length > 0 && !usernameOk.value)

// Someone who already has a username has no business here, however they
// arrived — a bookmark, a back button, or a second tab that just set one.
watchEffect(() => {
  if (!auth.restoring && auth.isAuthenticated && !auth.needsUsername) {
    navigateTo(goingTo.value, { replace: true })
  }
})

async function submit() {
  if (!usernameOk.value || submitting.value) {
    return
  }

  error.value = ''
  submitting.value = true
  try {
    await auth.setUsername(username.value)
    await navigateTo(goingTo.value, { replace: true })
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Could not save that username'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <section class="section">
    <div class="container">
      <div class="auth-card">
        <h1 class="title is-4">Choose a username</h1>
        <p class="subtitle is-6 has-text-grey">
          It is how you appear on the projects you publish, and it belongs to you alone.
        </p>

        <div v-if="error" class="notification is-danger is-light" role="alert">
          {{ error }}
        </div>

        <form novalidate @submit.prevent="submit">
          <div class="field">
            <label class="label" for="username">Username</label>
            <div class="control">
              <input
                id="username"
                v-model="username"
                class="input"
                :class="{ 'is-danger': usernameWrong }"
                type="text"
                autocomplete="username"
                autofocus
                required
                :disabled="submitting"
              >
            </div>
            <p class="help" :class="usernameWrong ? 'is-danger' : 'has-text-grey'">
              Letters, digits, hyphens, and underscores; {{ MIN_USERNAME_LENGTH }} to
              {{ MAX_USERNAME_LENGTH }} characters.
            </p>
          </div>

          <div class="field mt-5">
            <div class="control">
              <button
                type="submit"
                class="button is-primary is-fullwidth"
                :class="{ 'is-loading': submitting }"
                :disabled="submitting || !usernameOk"
              >
                Continue
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>
  </section>
</template>
