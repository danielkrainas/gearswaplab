<script setup lang="ts">
import { openUrl } from '@tauri-apps/plugin-opener'

import { backend, errorMessage } from '~/lib/backend'

/**
 * Word of a newer version, at the foot of the sidebar: only there when there
 * is something to say, and saying the one thing to do next — download it,
 * wait for it, or restart into it. A build that cannot replace itself (a
 * system package, a read-only folder) points at the release page instead.
 */
const app = useAppStore()
const busy = ref(false)

const status = computed(() => app.update)

const percent = computed(() => {
  const s = status.value
  if (!s?.total) return null
  return Math.min(100, Math.round((s.downloaded / s.total) * 100))
})

async function act(fn: () => Promise<unknown>) {
  busy.value = true
  try {
    await fn()
  } catch (error) {
    app.toast(errorMessage(error, 'The update did not work'), 'danger', 6000)
  } finally {
    busy.value = false
  }
}

function restart() {
  if (app.unsavedWork) {
    app.toast('Save your project first — restarting would lose the changes.', 'info', 5000)
    return
  }
  act(() => backend.updateRestart())
}

function openPage() {
  if (status.value?.page) {
    openUrl(status.value.page)
  }
}
</script>

<template>
  <div v-if="app.updateWorthShowing && status" class="update-card" :class="{ 'is-required': status.required }">
    <p class="update-card-title">
      <AppIcon name="update" :size="16" />
      <span v-if="status.phase === 'ready'">Version {{ status.latest }} is ready</span>
      <span v-else-if="status.phase === 'downloading'">Downloading {{ status.latest }}…</span>
      <span v-else>Version {{ status.latest }} is out</span>
    </p>

    <p v-if="status.required && status.phase !== 'ready'" class="update-card-text">
      This version is no longer supported. Please update.
    </p>

    <progress
      v-if="status.phase === 'downloading'"
      class="progress is-primary is-small mb-0"
      :value="percent ?? undefined"
      max="100"
    />

    <template v-else-if="status.blocked">
      <p class="update-card-text">{{ status.blocked }}</p>
      <button v-if="status.page" class="button is-small is-fullwidth" @click="openPage">
        Open release page
      </button>
    </template>

    <button
      v-else-if="status.phase === 'ready'"
      class="button is-small is-primary is-fullwidth"
      :class="{ 'is-loading': busy }"
      @click="restart"
    >
      Restart to update
    </button>

    <button
      v-else-if="status.phase === 'available'"
      class="button is-small is-fullwidth"
      :class="{ 'is-loading': busy }"
      @click="act(() => backend.updateDownload())"
    >
      Download
    </button>
  </div>
</template>
