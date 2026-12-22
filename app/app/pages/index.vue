<script setup lang="ts">
import { backend, errorMessage, relativeTime, type Project } from '~/lib/backend'

/**
 * Every project on this computer. The list is local and small, so searching,
 * filtering and sorting happen right here as you type.
 */
useHead({ title: 'Projects' })

const app = useAppStore()
const route = useRoute()
const router = useRouter()

const creating = ref(false)
const choosingTemplate = ref(false)
const importing = ref(false)
const search = ref('')
const tag = ref(typeof route.query.tag === 'string' ? route.query.tag : '')
type Sort = 'recent' | 'name' | 'job'
const sort = ref<Sort>('recent')

watch(
  () => route.query.tag,
  (value) => (tag.value = typeof value === 'string' ? value : ''),
)

watch(
  () => route.query.new,
  (value) => {
    if (value !== undefined) {
      creating.value = true
      router.replace({ query: { ...route.query, new: undefined } })
    }
  },
  { immediate: true },
)

onMounted(() => app.refreshProjects())

function setTag(value: string) {
  tag.value = value
  router.replace({ query: { ...route.query, tag: value || undefined } })
}

const allTags = computed(() => {
  const seen = new Map<string, string>()
  for (const project of app.projects) {
    for (const t of project.tags) {
      if (!seen.has(t.toLowerCase())) seen.set(t.toLowerCase(), t)
    }
  }
  return [...seen.values()].sort((a, b) => a.localeCompare(b))
})

const visible = computed(() => {
  const needle = search.value.trim().toLowerCase()
  const wanted = tag.value.toLowerCase()
  const rows = app.projects.filter((project) => {
    if (wanted && !project.tags.some((t) => t.toLowerCase() === wanted)) {
      return false
    }
    if (!needle) {
      return true
    }
    return [project.name, project.job ?? '', project.description ?? '', ...project.tags]
      .some((field) => field.toLowerCase().includes(needle))
  })
  if (sort.value === 'name') {
    rows.sort((a, b) => a.name.localeCompare(b.name))
  } else if (sort.value === 'job') {
    rows.sort((a, b) => (a.job ?? '~').localeCompare(b.job ?? '~') || a.name.localeCompare(b.name))
  }
  return rows
})

async function importFile() {
  importing.value = true
  try {
    const project = await backend.importProjectFile()
    if (project) {
      await app.refreshProjects()
      app.toast(`Imported ${project.name}`)
      await navigateTo(`/projects/${project.id}`)
    }
  } catch (error) {
    app.toast(errorMessage(error, 'Could not import that file'), 'danger', 6000)
  } finally {
    importing.value = false
  }
}

function summary(project: Project): string {
  const parts = [`v${project.version}`]
  if (project.gearset_count) parts.push(`${project.gearset_count} ${project.gearset_count === 1 ? 'set' : 'sets'}`)
  if (project.mode_count) parts.push(`${project.mode_count} ${project.mode_count === 1 ? 'mode' : 'modes'}`)
  return parts.join(' · ')
}
</script>

<template>
  <div class="page">
    <PageHeader title="Projects" :subtitle="app.projects.length ? `${app.projects.length} on this computer` : undefined">
      <button class="button" :class="{ 'is-loading': importing }" title="Open a Gearswap Lab project file (.gsl.json)" @click="importFile">
        <AppIcon name="import" />
        <span>Import project</span>
      </button>
      <button class="button" title="Start from a blank project" @click="creating = true">
        <AppIcon name="plus" />
        <span>Blank project</span>
      </button>
      <button class="button is-primary" title="Start from a ready-made project for your job" @click="choosingTemplate = true">
        <AppIcon name="catalog" />
        <span>From a job template</span>
      </button>
    </PageHeader>

    <div class="page-body">
      <div v-if="app.projectsError" class="notification is-danger is-light" role="alert">
        {{ app.projectsError }}
      </div>

      <div v-if="app.projectsLoaded && app.projects.length === 0" class="empty-state">
        <div class="empty-state-icon"><AppIcon name="flow" :size="40" /></div>
        <h2 class="title is-4">Build your first GearSwap file</h2>
        <p class="has-text-grey mb-5">
          A project is one job's gear logic, laid out as blocks. The Lab writes the Lua — you drop
          it in your GearSwap folder.
        </p>
        <div class="empty-state-choices">
          <button class="button is-primary is-medium empty-state-main" @click="choosingTemplate = true">
            <AppIcon name="catalog" />
            <span>Start from a job template</span>
          </button>
          <p class="is-size-7 has-text-grey">Recommended: a ready-made file for your job, with empty gear sets to fill in.</p>
          <button class="button is-medium" @click="creating = true">
            <AppIcon name="plus" />
            <span>Blank project</span>
          </button>
          <a href="#" class="is-size-7" @click.prevent="importFile">Import a Gearswap Lab file (.gsl.json)</a>
        </div>
        <NuxtLink to="/docs" class="button is-text mt-5">
          <AppIcon name="docs" />
          <span>New here? Read how it works (five minutes)</span>
        </NuxtLink>
      </div>

      <template v-else-if="app.projects.length">
        <div class="list-toolbar">
          <div class="control has-icons-left list-search">
            <input v-model="search" class="input" type="search" placeholder="Search by name, job, tag…">
            <span class="icon is-left"><AppIcon name="search" :size="16" /></span>
          </div>

          <div v-if="allTags.length" class="select">
            <select :value="tag" aria-label="Filter by tag" @change="setTag(($event.target as HTMLSelectElement).value)">
              <option value="">All tags</option>
              <option v-for="t in allTags" :key="t" :value="t">{{ t }}</option>
            </select>
          </div>

          <div class="select">
            <select v-model="sort" aria-label="Sort">
              <option value="recent">Recently updated</option>
              <option value="name">Name</option>
              <option value="job">Job</option>
            </select>
          </div>
        </div>

        <p v-if="visible.length === 0" class="has-text-grey py-5">
          Nothing matches{{ tag ? ` the tag ${tag}` : '' }}{{ search ? ` “${search}”` : '' }}.
          <a @click.prevent="search = ''; setTag('')">Clear the filters</a>
        </p>

        <div class="project-grid">
          <article v-for="project in visible" :key="project.id" class="project-card">
            <NuxtLink :to="`/projects/${project.id}/edit`" class="project-card-main">
              <div class="project-card-job">{{ project.job || '—' }}</div>
              <div class="project-card-body">
                <h2 class="project-card-name">{{ project.name }}</h2>
                <p class="project-card-description">
                  {{ project.description || 'No description' }}
                </p>
              </div>
            </NuxtLink>
            <footer class="project-card-foot">
              <div class="tags mb-0">
                <a
                  v-for="t in project.tags"
                  :key="t"
                  class="tag is-light"
                  :class="{ 'is-primary': t.toLowerCase() === tag.toLowerCase() }"
                  @click.prevent="setTag(t)"
                >{{ t }}</a>
              </div>
              <span class="project-card-meta" :title="new Date(project.updated_at).toLocaleString()">
                {{ summary(project) }} · {{ relativeTime(project.updated_at) }}
              </span>
              <NuxtLink
                :to="`/projects/${project.id}`"
                class="project-card-more"
                title="History, duplicate, export the project file, delete"
              >History &amp; more</NuxtLink>
            </footer>
          </article>
        </div>
      </template>
    </div>

    <NewProjectDialog v-if="creating" @close="creating = false" />
    <TemplatePicker v-if="choosingTemplate" @close="choosingTemplate = false" />
  </div>
</template>
