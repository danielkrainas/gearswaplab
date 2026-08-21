<script setup lang="ts">
const auth = useAuthStore()
const router = useRouter()

const menuOpen = ref(false)
const signingOut = ref(false)

// Collapse the mobile menu whenever the route changes.
watch(() => router.currentRoute.value.fullPath, () => (menuOpen.value = false))

async function signOut() {
  signingOut.value = true
  try {
    await auth.logout()
    await navigateTo('/')
  } finally {
    signingOut.value = false
  }
}
</script>

<template>
  <div class="is-flex is-flex-direction-column" style="min-height: 100vh">
    <nav class="navbar" aria-label="main navigation">
      <div class="container">
        <div class="navbar-brand">
          <NuxtLink class="navbar-item has-text-weight-semibold" to="/">
            <span class="icon-text">
              <span class="icon has-text-primary">⚙</span>
              <span>Gearswap Lab</span>
            </span>
          </NuxtLink>

          <a
            role="button"
            class="navbar-burger"
            :class="{ 'is-active': menuOpen }"
            aria-label="menu"
            :aria-expanded="menuOpen"
            @click="menuOpen = !menuOpen"
          >
            <span aria-hidden="true" />
            <span aria-hidden="true" />
            <span aria-hidden="true" />
            <span aria-hidden="true" />
          </a>
        </div>

        <div class="navbar-menu" :class="{ 'is-active': menuOpen }">
          <div class="navbar-end">
            <!--
              The documentation is the one part of the site that does not care
              who is asking, so its link sits outside the client-only block and
              renders for everyone, signed in or not.
            -->
            <NuxtLink class="navbar-item" to="/docs">Docs</NuxtLink>

            <!--
              Auth state is only known after hydration, since the session is
              restored from localStorage. Rendering it client-side keeps the
              server and client markup in agreement.
            -->
            <ClientOnly>
              <template v-if="auth.restoring">
                <div class="navbar-item">
                  <span class="is-size-7 has-text-grey">Restoring session…</span>
                </div>
              </template>

              <template v-else-if="auth.isAuthenticated">
                <NuxtLink class="navbar-item" to="/projects">Projects</NuxtLink>
                <NuxtLink class="navbar-item" to="/projects/starred">
                  <span class="icon-text">
                    <span class="icon" aria-hidden="true">★</span>
                    <span>Starred</span>
                  </span>
                </NuxtLink>
                <NuxtLink class="navbar-item" to="/account">
                  {{ auth.displayName }}
                </NuxtLink>
                <div class="navbar-item">
                  <button
                    class="button is-light"
                    :class="{ 'is-loading': signingOut }"
                    @click="signOut"
                  >
                    Sign out
                  </button>
                </div>
              </template>

              <template v-else>
                <NuxtLink class="navbar-item" to="/login">Sign in</NuxtLink>
                <div class="navbar-item">
                  <NuxtLink class="button is-primary" to="/register">
                    Create account
                  </NuxtLink>
                </div>
              </template>

              <template #fallback>
                <div class="navbar-item">
                  <span class="is-size-7 has-text-grey">…</span>
                </div>
              </template>
            </ClientOnly>
          </div>
        </div>
      </div>
    </nav>

    <main class="is-flex-grow-1">
      <slot />
    </main>

    <footer class="page-footer section py-5">
      <div class="container">
        <div class="level is-mobile">
          <div class="level-left">
            <p class="is-size-7 has-text-grey">
              Gearswap Lab — a visual authoring environment for FFXI GearSwap
            </p>
          </div>
          <div class="level-right">
            <NuxtLink class="is-size-7 has-text-grey mr-4" to="/docs">Documentation</NuxtLink>
            <a
              class="is-size-7 has-text-grey"
              href="https://github.com/danielkrainas/snugswap"
              target="_blank"
              rel="noopener"
            >
              SnugSwap
            </a>
          </div>
        </div>
      </div>
    </footer>
  </div>
</template>
