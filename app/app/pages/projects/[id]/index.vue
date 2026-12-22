<script setup lang="ts">
import { revealItemInDir } from '@tauri-apps/plugin-opener'

import {
  backend,
  errorCode,
  errorMessage,
  relativeTime,
  type ProjectDocument,
  type ProjectVersion,
} from '~/lib/backend'
import { normalizeGear, normalizeTree } from '~/lib/tree'

/**
 * A project at a glance: what it is, what it holds, where its file went, and
 * how it got here. The editor is where it changes; this is where it is
 * duplicated, exported as a file, or deleted.
 */
const route = useRoute()
const app = useAppStore()

const projectId = computed(() => String(route.params.id))

const state = ref<'loading' | 'ok' | 'missing' | 'error'>('loading')
const loadError = ref('')
const doc = ref<ProjectDocument | null>(null)
const history = ref<ProjectVersion[]>([])

const project = computed(() => doc.value?.project ?? null)

/** The framework the Lua is written for, by the name the app gives it. */
const frameworkName = computed(() => {
  const id = project.value?.framework.id
  return app.frameworks.find((target) => target.id === id)?.name ?? id ?? ''
})

const tree = computed(() => normalizeTree(project.value?.tree))

useHead(() => ({ title: project.value?.name ?? 'Project' }))

async function load() {
  state.value = 'loading'
  try {
    const [loaded, versions] = await Promise.all([
      backend.getProject(projectId.value),
      backend.projectHistory(projectId.value),
    ])
    doc.value = loaded
    history.value = versions
    state.value = 'ok'
  } catch (error) {
    state.value = errorCode(error) === 'not_found' ? 'missing' : 'error'
    loadError.value = errorMessage(error, 'Could not load the project')
  }
}

onMounted(load)

// A note added from the save toast after landing here.
watch(
  () => app.historyChanged,
  async () => {
    history.value = await backend.projectHistory(projectId.value).catch(() => history.value)
  },
)
watch(projectId, load)

/** Catching up with a change made elsewhere, without the loading flash. */
async function refresh() {
  try {
    const [loaded, versions] = await Promise.all([
      backend.getProject(projectId.value),
      backend.projectHistory(projectId.value),
    ])
    doc.value = loaded
    history.value = versions
  } catch {
    // Deleted or unreadable: the next full load says which.
  }
}

watch(
  () => app.projectChange,
  (change) => {
    if (change && change.project_id === projectId.value) {
      refresh()
    }
  },
)

/* -------------------------------------------------------------- restore -- */

const restoring = ref<ProjectVersion | null>(null)

async function restore() {
  const version = restoring.value
  if (!version || !project.value || busy.value) {
    return
  }
  busy.value = 'restore'
  try {
    const restored = await backend.restoreVersion(project.value.id, version.version)
    restoring.value = null
    await refresh()
    await app.refreshProjects()
    app.toast(`Restored version ${version.version} as version ${restored.project.version}.`)
  } catch (error) {
    app.toast(errorMessage(error, 'Could not restore that version'), 'danger', 6000)
  } finally {
    busy.value = ''
  }
}

const codegenModes = computed(() =>
  (doc.value?.modes ?? []).map((mode) => ({
    name: mode.name,
    description: mode.description ?? undefined,
    kind: mode.kind,
    values: mode.values,
    initial_value: mode.initial_value ?? undefined,
    shortcut: mode.shortcut ?? undefined,
    gearset_mappings: mode.gearset_mappings,
  })),
)

const codegenGearsets = computed(() =>
  (doc.value?.gearsets ?? []).map((gearset) => ({
    name: gearset.name,
    description: gearset.description ?? undefined,
    gear: normalizeGear(gearset.gear),
  })),
)

const exporting = ref(false)
/**
 * What the page is in the middle of, if anything. One thing at a time: a
 * second click while the first is still going (a double-click on Duplicate,
 * say) is ignored rather than doing it twice.
 */
const busy = ref('')
const confirmingDelete = ref(false)

const duplicatedFrom = computed(() => {
  const source = project.value?.duplicated_from
  return source ? app.projects.find((entry) => entry.id === source) ?? null : null
})

async function duplicate(event?: MouseEvent) {
  // The second click of a double-click lands on the copy's page, which this
  // one has already opened, and would copy the copy.
  if ((event?.detail ?? 1) > 1) return
  if (!project.value || busy.value) return
  busy.value = 'duplicate'
  try {
    const copy = await backend.duplicateProject(project.value.id)
    await app.refreshProjects()
    app.toast(`Made ${copy.name}`)
    await navigateTo(`/projects/${copy.id}`)
  } catch (error) {
    app.toast(errorMessage(error, 'Could not duplicate the project'), 'danger')
  } finally {
    busy.value = ''
  }
}

async function exportFile() {
  if (!project.value || busy.value) return
  busy.value = 'file'
  try {
    const path = await backend.exportProjectFile(project.value.id)
    if (path) app.toast(`Saved ${path}`)
  } catch (error) {
    app.toast(errorMessage(error, 'Could not write the project file'), 'danger')
  } finally {
    busy.value = ''
  }
}

async function remove() {
  if (!project.value || busy.value) return
  busy.value = 'delete'
  try {
    await backend.deleteProject(project.value.id)
    const name = project.value.name
    await app.refreshProjects()
    app.toast(`Deleted ${name}`)
    await navigateTo('/')
  } catch (error) {
    app.toast(errorMessage(error, 'Could not delete the project'), 'danger')
  } finally {
    busy.value = ''
    confirmingDelete.value = false
  }
}

function reveal(path: string) {
  revealItemInDir(path).catch((error) => app.toast(errorMessage(error, 'Could not open the folder'), 'danger'))
}

function exported(path: string) {
  if (doc.value) {
    doc.value.project = { ...doc.value.project, last_export_path: path, last_exported_at: Date.now() }
  }
  app.refreshProjects()
}
</script>

<template>
  <div class="page">
    <div v-if="state === 'loading'" class="page-body has-text-grey">Loading…</div>

    <div v-else-if="state === 'missing'" class="page-body">
      <div class="empty-state">
        <h1 class="title is-4">No such project</h1>
        <p class="has-text-grey mb-4">It may have been deleted.</p>
        <NuxtLink class="button" to="/">Back to projects</NuxtLink>
      </div>
    </div>

    <div v-else-if="state === 'error'" class="page-body">
      <div class="notification is-danger is-light" role="alert">{{ loadError }}</div>
    </div>

    <template v-else-if="project && doc">
      <PageHeader
        :title="project.name"
        :back="{ to: '/', label: 'Projects' }"
        :subtitle="project.description ?? undefined"
      >
        <template #badges>
          <span v-if="project.job" class="tag is-primary is-light">{{ project.job }}</span>
          <NuxtLink v-for="tag in project.tags" :key="tag" class="tag is-light" :to="{ path: '/', query: { tag } }">
            {{ tag }}
          </NuxtLink>
        </template>

        <button class="button" title="Make an independent copy" :class="{ 'is-loading': busy === 'duplicate' }" @click="duplicate($event)">
          <AppIcon name="copy" />
          <span>Duplicate</span>
        </button>
        <button class="button" title="Save as a .gsl.json file to back up or share" :class="{ 'is-loading': busy === 'file' }" @click="exportFile">
          <AppIcon name="export" />
          <span>Export project</span>
        </button>
        <button class="button" title="See and save the Lua" @click="exporting = true">
          <AppIcon name="code" />
          <span>Export Lua</span>
        </button>
        <NuxtLink class="button is-primary" :to="`/projects/${project.id}/edit`">
          <AppIcon name="edit" />
          <span>Open editor</span>
        </NuxtLink>
      </PageHeader>

      <div class="page-body overview">
        <section class="overview-flow">
          <div class="card-plain">
            <div class="card-plain-head">
              <h2 class="title is-6 mb-0">Flow</h2>
              <span class="is-size-7 has-text-grey">
                {{ tree.registrations.length }} {{ tree.registrations.length === 1 ? 'event' : 'events' }}
              </span>
            </div>
            <FlowCanvas v-if="tree.registrations.length" :model-value="tree" readonly />
            <div v-else class="pane-empty">
              <AppIcon name="flow" :size="32" />
              <p>Nothing here yet.</p>
              <NuxtLink class="button is-small is-primary is-light" :to="`/projects/${project.id}/edit`">Start building</NuxtLink>
            </div>
          </div>
        </section>

        <aside class="overview-side">
          <div class="card-plain">
            <dl class="facts">
              <dt>Version</dt>
              <dd>{{ project.version }}</dd>
              <dt>Gear sets</dt>
              <dd>{{ doc.gearsets.length }}</dd>
              <dt>Modes</dt>
              <dd>{{ doc.modes.length }}</dd>
              <dt>Lua written for</dt>
              <dd>{{ frameworkName }}</dd>
              <dt>Created</dt>
              <dd :title="new Date(project.created_at).toLocaleString()">{{ relativeTime(project.created_at) }}</dd>
              <dt>Updated</dt>
              <dd :title="new Date(project.updated_at).toLocaleString()">{{ relativeTime(project.updated_at) }}</dd>
              <template v-if="duplicatedFrom">
                <dt>Copied from</dt>
                <dd><NuxtLink :to="`/projects/${duplicatedFrom.id}`">{{ duplicatedFrom.name }}</NuxtLink></dd>
              </template>
            </dl>

            <div v-if="project.last_export_path" class="last-export">
              <p class="is-size-7 has-text-grey mb-1">
                Last exported {{ project.last_exported_at ? relativeTime(project.last_exported_at) : '' }}
              </p>
              <a class="is-size-7 last-export-path" :title="project.last_export_path" @click.prevent="reveal(project.last_export_path)">
                <AppIcon name="folder" :size="14" />
                <span>{{ project.last_export_path }}</span>
              </a>
            </div>
          </div>

          <div class="card-plain">
            <div class="card-plain-head">
              <h2 class="title is-6 mb-0">History</h2>
            </div>
            <ol class="timeline">
              <li v-for="version in history" :key="version.version">
                <span class="timeline-version">v{{ version.version }}</span>
                <div class="timeline-body">
                  <p :class="{ 'has-text-grey': !version.reason }">
                    {{ version.reason || (version.version === 1 ? 'Created' : 'Saved') }}
                  </p>
                  <p class="is-size-7 has-text-grey" :title="new Date(version.created_at).toLocaleString()">
                    {{ relativeTime(version.created_at) }}
                  </p>
                </div>
                <button
                  v-if="version.restorable && version.version !== project.version"
                  class="button is-small is-light timeline-action"
                  :title="`Put the project back the way it was at version ${version.version}`"
                  @click="restoring = version"
                >
                  Restore
                </button>
              </li>
            </ol>
          </div>

          <button class="button is-danger is-light is-fullwidth" @click="confirmingDelete = true">
            <AppIcon name="trash" />
            <span>Delete project</span>
          </button>
        </aside>
      </div>

      <LuaExport
        v-if="exporting"
        :project="project"
        :tree="tree"
        :modes="codegenModes"
        :gearsets="codegenGearsets"
        @exported="exported"
        @close="exporting = false"
        @gearsets="$router.push({ path: `/projects/${project.id}/edit`, query: { tab: 'gearsets' } })"
      />

      <ConfirmDialog
        v-if="confirmingDelete"
        :title="`Delete ${project.name}?`"
        confirm-label="Delete"
        danger
        :busy="busy === 'delete'"
        @confirm="remove"
        @cancel="confirmingDelete = false"
      >
        Its flow, gear sets, modes and history go with it. Lua files you already exported stay where
        they are. To keep a copy, use Export project first.
      </ConfirmDialog>

      <ConfirmDialog
        v-if="restoring"
        :title="`Restore version ${restoring.version}?`"
        confirm-label="Restore"
        :busy="busy === 'restore'"
        @confirm="restore"
        @cancel="restoring = null"
      >
        The project goes back to how it was at version {{ restoring.version }}: its flow, gear sets,
        modes and details. This is saved as a new version, so nothing in between is lost and you can
        restore that too.
      </ConfirmDialog>
    </template>
  </div>
</template>
