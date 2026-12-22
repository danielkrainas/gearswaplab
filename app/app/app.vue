<script setup lang="ts">
import { openUrl } from '@tauri-apps/plugin-opener'

import { errorMessage } from '~/lib/backend'

/**
 * The window. Boots the store, then hands over to the layout.
 *
 * Links to the web — SnugSwap's repository, a release page — open in the
 * system browser: the window is the app, and navigating it to a website would
 * leave no way back.
 */
const app = useAppStore()
const booted = ref(false)
const bootError = ref('')

function openExternally(event: MouseEvent) {
  const link = (event.target as HTMLElement | null)?.closest('a')
  const href = link?.getAttribute('href')
  if (link && href && /^https?:\/\//i.test(href)) {
    event.preventDefault()
    openUrl(href).catch((error) => app.toast(errorMessage(error, 'Could not open the link'), 'danger'))
  }
}

onMounted(async () => {
  document.addEventListener('click', openExternally)
  try {
    await app.boot()
  } catch (error) {
    bootError.value = errorMessage(error, 'Gearswap Lab could not start')
  } finally {
    booted.value = true
  }
})

onUnmounted(() => document.removeEventListener('click', openExternally))
</script>

<template>
  <div class="app-root">
    <NuxtLayout>
      <div v-if="!booted" class="app-splash" />

      <div v-else-if="bootError" class="app-splash">
        <div class="notification is-danger is-light" role="alert">
          <p class="has-text-weight-semibold mb-1">Gearswap Lab could not start.</p>
          <p>{{ bootError }}</p>
        </div>
      </div>

      <NuxtPage v-else />
    </NuxtLayout>

    <VersionNoteDialog />

    <div class="toast-stack" aria-live="polite">
      <div
        v-for="toast in app.toasts"
        :key="toast.id"
        class="toast"
        :class="`is-${toast.kind}`"
        @click="app.dismiss(toast.id)"
      >
        <AppIcon :name="toast.kind === 'danger' ? 'warning' : toast.kind === 'info' ? 'info' : 'check'" />
        <span>{{ toast.message }}</span>
        <button v-if="toast.action" class="button is-small is-white toast-action" @click.stop="app.dismiss(toast.id); toast.action.run()">
          {{ toast.action.label }}
        </button>
      </div>
    </div>
  </div>
</template>
