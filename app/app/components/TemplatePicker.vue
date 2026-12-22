<script setup lang="ts">
import { backend, errorMessage, type CatalogItem } from '~/lib/backend'

/**
 * Starting a project from a template in one of the user's catalogs. A
 * template is a whole project file; using one imports it as a new project of
 * the user's own, which has nothing further to do with where it came from.
 */
const emit = defineEmits<{ close: [] }>()
const app = useAppStore()

const query = ref('')
const fetching = ref('')
const error = ref('')

onMounted(() => {
  if (!app.catalogsLoaded) app.loadCatalogs()
})

const entries = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return app.catalogs
    .flatMap((catalog) =>
      catalog.items
        .filter((item) => item.kind === 'project')
        .map((item) => ({ key: `${catalog.id}:${item.index}`, catalogId: catalog.id, catalog: catalog.name, item })),
    )
    .filter(({ item, catalog }) =>
      !needle ||
      [item.name, item.description, item.author, item.job, catalog, ...item.tags].some((text) =>
        text?.toLowerCase().includes(needle),
      ),
    )
})

async function use(entry: { key: string; catalogId: string; item: CatalogItem }) {
  fetching.value = entry.key
  error.value = ''
  try {
    const project = await backend.catalogProject(entry.catalogId, entry.item.index)
    await app.refreshProjects()
    app.toast(`Created ${project.name}. Its gear sets are empty: fill in your gear next.`, 'success', 6000)
    emit('close')
    // Straight to what needs doing: a template's flow is ready, its gear isn't.
    await navigateTo({ path: `/projects/${project.id}/edit`, query: { tab: 'gearsets' } })
  } catch (cause) {
    error.value = errorMessage(cause, `Could not use ${entry.item.name}`)
  } finally {
    fetching.value = ''
  }
}
</script>

<template>
  <EditorDialog title="New project from a template" confirm-label="Close" roomy @done="emit('close')" @cancel="emit('close')">
    <div v-if="error" class="notification is-danger is-light" role="alert">{{ error }}</div>

    <div class="recipe-search">
      <div class="control has-icons-left is-expanded">
        <input v-model="query" class="input" type="search" placeholder="Search templates">
        <span class="icon is-left"><AppIcon name="search" :size="16" /></span>
      </div>
    </div>

    <div v-if="!app.catalogsLoaded" class="has-text-grey">Loading…</div>

    <div v-else-if="app.catalogs.length === 0" class="recipe-empty">
      <p class="mb-2">You haven't added any catalogs.</p>
      <p class="has-text-grey is-size-7">
        A catalog is a list of recipes and project templates someone has shared. Add one in
        <NuxtLink to="/settings#catalogs" @click="emit('close')">Settings</NuxtLink>.
      </p>
    </div>

    <div v-else-if="entries.length === 0" class="recipe-empty has-text-grey">
      {{ query ? 'No templates match.' : 'Your catalogs have no project templates in them.' }}
    </div>

    <ul v-else class="recipe-list">
      <li v-for="entry in entries" :key="entry.key" class="recipe-row">
        <div class="recipe-row-main">
          <p class="recipe-row-name">
            {{ entry.item.name }}
            <span v-if="entry.item.job" class="tag is-small">{{ entry.item.job }}</span>
          </p>
          <p v-if="entry.item.description" class="recipe-row-text">{{ entry.item.description }}</p>
          <p class="recipe-row-meta">
            {{ entry.catalog }}<template v-if="entry.item.author"> · {{ entry.item.author }}</template>
            <template v-if="entry.item.tags.length"> · {{ entry.item.tags.join(', ') }}</template>
          </p>
          <p v-if="entry.item.problem" class="help is-danger">{{ entry.item.problem }}</p>
        </div>
        <button
          class="button is-small is-primary"
          :class="{ 'is-loading': fetching === entry.key }"
          :disabled="!!entry.item.problem || !!fetching"
          @click="use(entry)"
        >
          Create project
        </button>
      </li>
    </ul>
  </EditorDialog>
</template>
