<script setup lang="ts">
import { openUrl } from '@tauri-apps/plugin-opener'

import { backend, errorMessage, relativeTime, type Catalog } from '~/lib/backend'

/**
 * Settings → Catalogs: the lists of recipes and project templates the user
 * has added, by web address or from a file. Each is kept as it was last
 * fetched, so browsing one needs no connection; Refresh fetches it again.
 */
const app = useAppStore()

const source = ref('')
const adding = ref('')
const busy = ref('')
const removing = ref<Catalog | null>(null)

onMounted(() => app.loadCatalogs())

async function add(fromFile: boolean) {
  if (!fromFile && !source.value.trim()) return
  adding.value = fromFile ? 'file' : 'address'
  try {
    const catalog = await backend.addCatalog(fromFile ? undefined : source.value.trim())
    if (catalog) {
      app.keepCatalog(catalog)
      source.value = ''
      app.toast(`Added ${catalog.name}.`)
    }
  } catch (error) {
    app.toast(errorMessage(error, 'Could not add that catalog'), 'danger', 7000)
  } finally {
    adding.value = ''
  }
}

/** The starter catalog is added on first run; this puts it back. */
const hasStarter = computed(() => app.catalogs.some((catalog) => catalog.starter))

async function addStarter() {
  adding.value = 'starter'
  try {
    const catalog = await backend.addStarterCatalog()
    app.keepCatalog(catalog)
    app.toast(`Added ${catalog.name}.`)
  } catch (error) {
    app.toast(errorMessage(error, 'Could not add the starter catalog'), 'danger', 7000)
  } finally {
    adding.value = ''
  }
}

async function refresh(catalog: Catalog) {
  busy.value = catalog.id
  try {
    app.keepCatalog(await backend.refreshCatalog(catalog.id))
    app.toast(`${catalog.name} is up to date.`)
  } catch (error) {
    app.toast(errorMessage(error, `Could not refresh ${catalog.name}`), 'danger', 7000)
  } finally {
    busy.value = ''
  }
}

async function remove() {
  const catalog = removing.value
  if (!catalog) return
  removing.value = null
  try {
    await backend.removeCatalog(catalog.id)
    app.forgetCatalog(catalog.id)
  } catch (error) {
    app.toast(errorMessage(error, `Could not remove ${catalog.name}`), 'danger')
  }
}

function counts(catalog: Catalog): string {
  const recipes = catalog.items.filter((item) => item.kind === 'recipe').length
  const projects = catalog.items.length - recipes
  const parts = [
    `${recipes} ${recipes === 1 ? 'recipe' : 'recipes'}`,
    `${projects} ${projects === 1 ? 'template' : 'templates'}`,
  ]
  if (catalog.skipped) parts.push(`${catalog.skipped} this version can't read`)
  return parts.join(' · ')
}
</script>

<template>
  <section id="catalogs" class="settings-group">
    <h2 class="settings-group-title">Catalogs</h2>
    <div class="settings-card">
      <div class="settings-row is-stacked">
        <div class="settings-row-text">
          <p class="settings-row-label">Add a catalog</p>
          <p class="settings-row-help">
            A catalog is a list of recipes and project templates someone has shared. Give its web
            address, or the path to a catalog file on this computer. Recipes then show up under
            <strong>Recipes</strong> in the editor, and templates under <strong>From a template</strong>
            on the Projects page.
          </p>
        </div>
        <form class="catalog-add" @submit.prevent="add(false)">
          <input
            v-model="source"
            class="input is-small"
            type="text"
            placeholder="https://example.com/catalog.json or a file path"
            aria-label="Catalog address or path"
          >
          <button type="submit" class="button is-small is-primary" :class="{ 'is-loading': adding === 'address' }" :disabled="!source.trim() || !!adding">
            Add
          </button>
          <button type="button" class="button is-small" :class="{ 'is-loading': adding === 'file' }" :disabled="!!adding" @click="add(true)">
            Choose file…
          </button>
        </form>
        <p v-if="app.catalogsLoaded && !hasStarter" class="settings-row-help mt-2">
          The starter catalog, with a project for every job, comes with the app.
          <button class="button is-small is-text px-1 py-0" :disabled="!!adding" @click="addStarter">Add it back</button>
        </p>
      </div>

      <div v-for="catalog in app.catalogs" :key="catalog.id" class="settings-row">
        <div class="settings-row-text">
          <p class="settings-row-label">
            {{ catalog.name }}
            <span v-if="catalog.starter" class="tag is-light is-small ml-1">Comes with the app</span>
            <span v-if="catalog.mine" class="tag is-light is-small ml-1">Recipes you saved</span>
            <span v-if="catalog.author" class="has-text-grey has-text-weight-normal"> · {{ catalog.author }}</span>
          </p>
          <p v-if="catalog.description" class="settings-row-help">{{ catalog.description }}</p>
          <p class="settings-row-help">{{ counts(catalog) }} · fetched {{ relativeTime(catalog.refreshed_at) }}</p>
          <p class="settings-path">
            <AppIcon :name="catalog.source.startsWith('http') ? 'external' : 'folder'" :size="14" />
            <span>{{ catalog.source }}</span>
          </p>
        </div>
        <div class="buttons are-small is-flex-wrap-nowrap mb-0">
          <button v-if="catalog.homepage" class="button" title="Open the author's page" @click="openUrl(catalog.homepage)">
            <AppIcon name="external" :size="15" />
          </button>
          <button class="button" :class="{ 'is-loading': busy === catalog.id }" title="Fetch it again" @click="refresh(catalog)">
            <AppIcon name="refresh" :size="15" />
          </button>
          <button class="button" title="Remove" @click="removing = catalog">
            <AppIcon name="trash" :size="15" />
          </button>
        </div>
      </div>
    </div>

    <ConfirmDialog
      v-if="removing"
      :title="`Remove ${removing.name}?`"
      confirm-label="Remove"
      danger
      @confirm="remove"
      @cancel="removing = null"
    >
      Its recipes and templates stop showing up. Projects you made from it, and recipes you added
      from it, stay as they are.
    </ConfirmDialog>
  </section>
</template>
