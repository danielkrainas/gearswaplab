<script setup lang="ts">
useHead({ title: 'Create an account' })

const auth = useAuthStore()

/** Mirrors the minimum the API enforces, so the check happens before the trip. */
const MIN_PASSWORD_LENGTH = 12

const email = ref('')
const password = ref('')
const displayName = ref('')
const error = ref('')
const submitting = ref(false)

const passwordTooShort = computed(
  () => password.value.length > 0 && password.value.length < MIN_PASSWORD_LENGTH,
)
const canSubmit = computed(
  () => email.value.length > 0 && password.value.length >= MIN_PASSWORD_LENGTH,
)

watchEffect(() => {
  if (!auth.restoring && auth.isAuthenticated) {
    navigateTo('/account', { replace: true })
  }
})

async function submit() {
  error.value = ''
  submitting.value = true
  try {
    await auth.register(email.value, password.value, displayName.value || undefined)
    await navigateTo('/account')
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Could not create the account'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <section class="section">
    <div class="container">
      <div class="auth-card">
        <h1 class="title is-4">Create an account</h1>
        <p class="subtitle is-6 has-text-grey">
          Projects are private by default.
        </p>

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
            <label class="label" for="display-name">
              Display name
              <span class="has-text-weight-normal has-text-grey">(optional)</span>
            </label>
            <div class="control">
              <input
                id="display-name"
                v-model="displayName"
                class="input"
                type="text"
                autocomplete="nickname"
                placeholder="Defaults to your email name"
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
                :class="{ 'is-danger': passwordTooShort }"
                type="password"
                autocomplete="new-password"
                required
                :disabled="submitting"
              >
            </div>
            <p class="help" :class="passwordTooShort ? 'is-danger' : 'has-text-grey'">
              At least {{ MIN_PASSWORD_LENGTH }} characters.
            </p>
          </div>

          <div class="field mt-5">
            <div class="control">
              <button
                type="submit"
                class="button is-primary is-fullwidth"
                :class="{ 'is-loading': submitting }"
                :disabled="submitting || !canSubmit"
              >
                Create account
              </button>
            </div>
          </div>
        </form>

        <p class="has-text-centered is-size-7 has-text-grey mt-5">
          Already have an account?
          <NuxtLink to="/login">Sign in</NuxtLink>
        </p>
      </div>
    </div>
  </section>
</template>
