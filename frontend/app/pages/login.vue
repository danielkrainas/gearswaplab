<script setup lang="ts">
useHead({ title: 'Sign in' })

const auth = useAuthStore()
const route = useRoute()

const email = ref('')
const password = ref('')
const error = ref('')
const submitting = ref(false)

/** Where to land after signing in, defaulting to the account page. */
const redirectTo = computed(() => {
  const target = route.query.redirect
  // Only ever follow a path on this site; a full URL here would be an open
  // redirect handed to us in a query string.
  return typeof target === 'string' && target.startsWith('/') && !target.startsWith('//')
    ? target
    : '/account'
})

// Someone who is already signed in has no business on this page.
watchEffect(() => {
  if (!auth.restoring && auth.isAuthenticated) {
    navigateTo(redirectTo.value, { replace: true })
  }
})

async function submit() {
  error.value = ''
  submitting.value = true
  try {
    await auth.login(email.value, password.value)
    await navigateTo(redirectTo.value)
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Could not sign in'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <section class="section">
    <div class="container">
      <div class="auth-card">
        <h1 class="title is-4">Sign in</h1>
        <p class="subtitle is-6 has-text-grey">Welcome back.</p>

        <div v-if="error" class="notification is-danger is-light" role="alert">
          {{ error }}
        </div>

        <form novalidate @submit.prevent="submit">
          <div class="field">
            <label class="label" for="email">Email</label>
            <div class="control">
              <input
                id="email"
                v-model="email"
                class="input"
                type="email"
                autocomplete="email"
                required
                :disabled="submitting"
              >
            </div>
          </div>

          <div class="field">
            <label class="label" for="password">Password</label>
            <div class="control">
              <input
                id="password"
                v-model="password"
                class="input"
                type="password"
                autocomplete="current-password"
                required
                :disabled="submitting"
              >
            </div>
          </div>

          <div class="field mt-5">
            <div class="control">
              <button
                type="submit"
                class="button is-primary is-fullwidth"
                :class="{ 'is-loading': submitting }"
                :disabled="submitting"
              >
                Sign in
              </button>
            </div>
          </div>
        </form>

        <p class="has-text-centered is-size-7 has-text-grey mt-5">
          No account yet?
          <NuxtLink to="/register">Create one</NuxtLink>
        </p>
      </div>
    </div>
  </section>
</template>
