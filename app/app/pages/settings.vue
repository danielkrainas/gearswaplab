<script setup lang="ts">
import { revealItemInDir } from '@tauri-apps/plugin-opener'

import { backend, errorMessage, relativeTime, type Settings } from '~/lib/backend'

/**
 * Preferences: where GearSwap lives, how the app keeps itself current, and
 * how it looks. Each change is saved as it is made — there is no Save button
 * to forget.
 */
useHead({ title: 'Settings' })

const app = useAppStore()

const draft = ref<Settings>({ ...app.settings! })
const error = ref('')
const checking = ref(false)

watch(
  () => app.settings,
  (value) => value && (draft.value = { ...value }),
)

async function commit(patch: Partial<Settings>) {
  const next = { ...draft.value, ...patch }
  error.value = ''
  try {
    draft.value = await app.saveSettings(next)
  } catch (failure) {
    error.value = errorMessage(failure, 'Could not save the settings')
    draft.value = { ...app.settings! }
  }
}

async function chooseFolder() {
  try {
    const folder = await backend.chooseFolder(draft.value.gearswap_dir)
    if (folder) {
      await commit({ gearswap_dir: folder })
    }
  } catch (failure) {
    error.value = errorMessage(failure, 'Could not open the folder picker')
  }
}

async function checkNow() {
  checking.value = true
  try {
    const status = await backend.updateCheck()
    if (status.phase === 'upToDate') {
      app.toast(`You have the latest version (${status.current}).`, 'info')
    }
  } catch (failure) {
    app.toast(errorMessage(failure, 'Could not check for updates'), 'danger', 6000)
  } finally {
    checking.value = false
  }
}

function reveal(path: string) {
  revealItemInDir(path).catch((failure) => app.toast(errorMessage(failure, 'Could not open the folder'), 'danger'))
}

const updateLine = computed(() => {
  const s = app.update
  if (!s) return ''
  switch (s.phase) {
    case 'disabled':
      return 'Updates are switched off in this build.'
    case 'checking':
      return 'Checking…'
    case 'upToDate':
      return 'You have the latest version.'
    case 'available':
      return `Version ${s.latest} is available.`
    case 'downloading':
      return `Downloading version ${s.latest}…`
    case 'ready':
      return `Version ${s.latest} is downloaded and installs when you restart.`
    case 'error':
      return s.error ?? 'The last check failed.'
    default:
      return 'Not checked yet.'
  }
})
</script>

<template>
  <div class="page">
    <PageHeader title="Settings" />

    <div class="page-body">
      <div class="settings">
        <div v-if="error" class="notification is-danger is-light" role="alert">{{ error }}</div>

        <section class="settings-group">
          <h2 class="settings-group-title">GearSwap</h2>
          <div class="settings-card">
            <div class="settings-row">
              <div class="settings-row-text">
                <p class="settings-row-label">Data folder</p>
                <p class="settings-row-help">
                  Where GearSwap reads job files — usually
                  <code>Windower/addons/GearSwap/data</code>. With this set, exporting is one click.
                </p>
                <p v-if="draft.gearswap_dir" class="settings-path">
                  <AppIcon name="folder" :size="14" />
                  <span>{{ draft.gearswap_dir }}</span>
                </p>
                <SnugswapStatus v-if="draft.gearswap_dir" class="mt-2" />
              </div>
              <div class="buttons mb-0">
                <button v-if="draft.gearswap_dir" class="button is-small" @click="reveal(draft.gearswap_dir)">Open</button>
                <button v-if="draft.gearswap_dir" class="button is-small" @click="commit({ gearswap_dir: null })">Clear</button>
                <button class="button is-small is-primary" @click="chooseFolder">
                  {{ draft.gearswap_dir ? 'Change…' : 'Choose…' }}
                </button>
              </div>
            </div>
          </div>
        </section>

        <section class="settings-group">
          <h2 class="settings-group-title">Appearance</h2>
          <div class="settings-card">
            <div class="settings-row">
              <div class="settings-row-text">
                <p class="settings-row-label">Theme</p>
                <p class="settings-row-help">System follows your operating system's light or dark setting.</p>
              </div>
              <div class="segmented is-small">
                <button
                  v-for="theme in (['system', 'light', 'dark'] as const)"
                  :key="theme"
                  class="segmented-item"
                  :class="{ 'is-active': draft.theme === theme }"
                  @click="commit({ theme })"
                >
                  {{ theme[0]!.toUpperCase() + theme.slice(1) }}
                </button>
              </div>
            </div>
          </div>
        </section>

        <CatalogSettings />

        <AgentSettings :settings="draft" @commit="commit" />

        <section class="settings-group">
          <h2 class="settings-group-title">Updates</h2>
          <div class="settings-card">
            <div class="settings-row">
              <div class="settings-row-text">
                <p class="settings-row-label">Version {{ app.info?.version }}</p>
                <p class="settings-row-help">
                  {{ updateLine }}
                  <template v-if="app.update?.checkedAt"> Checked {{ relativeTime(app.update.checkedAt) }}.</template>
                </p>
              </div>
              <button
                class="button is-small"
                :class="{ 'is-loading': checking }"
                :disabled="app.update?.phase === 'disabled'"
                @click="checkNow"
              >
                Check now
              </button>
            </div>

            <label class="settings-row is-toggle">
              <div class="settings-row-text">
                <p class="settings-row-label">Check for updates automatically</p>
                <p class="settings-row-help">When the app starts, and every few hours while it runs.</p>
              </div>
              <input
                type="checkbox"
                class="switch"
                :checked="draft.check_updates"
                @change="commit({ check_updates: ($event.target as HTMLInputElement).checked })"
              >
            </label>

            <label class="settings-row is-toggle">
              <div class="settings-row-text">
                <p class="settings-row-label">Download updates in the background</p>
                <p class="settings-row-help">A downloaded update installs the next time the app restarts.</p>
              </div>
              <input
                type="checkbox"
                class="switch"
                :checked="draft.auto_download_updates"
                @change="commit({ auto_download_updates: ($event.target as HTMLInputElement).checked })"
              >
            </label>
          </div>

          <div v-if="app.update?.notes && app.update.phase !== 'upToDate'" class="settings-notes">
            <p class="settings-row-label mb-1">What's new in {{ app.update.latest }}</p>
            <p class="settings-row-help" style="white-space: pre-line">{{ app.update.notes }}</p>
          </div>
        </section>

        <section class="settings-group">
          <h2 class="settings-group-title">Storage</h2>
          <div class="settings-card">
            <div class="settings-row">
              <div class="settings-row-text">
                <p class="settings-row-label">Your projects</p>
                <p class="settings-row-help">
                  Everything lives in one database on this computer. Back up this folder, or use Export
                  project on any project, to keep a copy.
                </p>
                <p class="settings-path">
                  <AppIcon name="folder" :size="14" />
                  <span>{{ app.info?.data_dir }}</span>
                </p>
              </div>
              <button v-if="app.info" class="button is-small" @click="reveal(app.info.db_path)">Open</button>
            </div>
          </div>
        </section>

        <section class="settings-group">
          <h2 class="settings-group-title">Keyboard</h2>
          <dl class="shortcuts">
            <dt><kbd>Ctrl</kbd>+<kbd>S</kbd></dt>
            <dd>Save the project</dd>
            <dt><kbd>Ctrl</kbd>+<kbd>E</kbd></dt>
            <dd>Export Lua — again in the dialog to save to the GearSwap folder</dd>
            <dt><kbd>Ctrl</kbd>+<kbd>L</kbd></dt>
            <dd>Show or hide the Lua beside the flow</dd>
            <dt><kbd>Ctrl</kbd>+<kbd>1</kbd>…<kbd>4</kbd></dt>
            <dd>Switch editor tabs</dd>
          </dl>
        </section>
      </div>
    </div>
  </div>
</template>
