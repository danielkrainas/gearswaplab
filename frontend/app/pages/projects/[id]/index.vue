<script setup lang="ts">
import { errorMessage, type Project, type ProjectVersion } from '~/api/client'
import { emptyTree, normalizeTree, type CompositionTree } from '~/lib/tree'

definePageMeta({ middleware: 'auth' })

const route = useRoute()
const api = useApi()
const auth = useAuthStore()

const projectId = computed(() => String(route.params.id))

/** Only the owner can change a project, so only they are offered the editor. */
const isOwner = computed(() => project.value?.owner.id === auth.user?.id)

const state = ref<'loading' | 'ok' | 'missing' | 'error'>('loading')
const loadError = ref('')
const project = ref<Project | null>(null)

/**
 * The flow, to look at. A project is its flow more than it is its name and
 * its star count, so the page shows it rather than describing it — read-only,
 * because this is where someone decides whether to fork it, not where they
 * change it.
 */
const tree = ref<CompositionTree>(emptyTree())

/**
 * Star failures are reported next to the button rather than replacing the
 * page: the project is still perfectly readable when a star does not land.
 */
const starring = ref(false)
const starError = ref('')

/**
 * Forking is reported the same way, and for the same reason: a copy that did
 * not happen leaves the project it was made from perfectly readable.
 */
const forking = ref(false)
const forkError = ref('')

/** The generated file, which is what the project is for. */
const exporting = ref(false)

useHead(() => ({ title: project.value?.name ?? 'Project' }))

async function loadProject() {
  state.value = 'loading'
  loadError.value = ''

  const { data, error, response } = await api.GET('/projects/{projectId}', {
    params: { path: { projectId: projectId.value } },
  })
  if (error) {
    state.value = response?.status === 404 ? 'missing' : 'error'
    loadError.value = errorMessage(error, 'Could not load the project')
    return
  }

  project.value = data
  tree.value = normalizeTree(data.tree)
  state.value = 'ok'
  await loadHistory()
}

onMounted(loadProject)

/**
 * Toggles the caller's star.
 *
 * The request sent is the one the button offers, not the opposite of what the
 * server last said, and both calls are idempotent — so a view that has gone
 * stale corrects itself on the next response instead of flipping back and
 * forth. The count comes back from the server rather than being incremented
 * here, since other people star the project too.
 */
async function toggleStar() {
  if (!project.value || starring.value) {
    return
  }

  starring.value = true
  starError.value = ''

  const params = { params: { path: { projectId: project.value.id } } }
  const { data, error } = project.value.viewer_has_starred
    ? await api.DELETE('/projects/{projectId}/star', params)
    : await api.PUT('/projects/{projectId}/star', params)

  starring.value = false
  if (error || !data) {
    starError.value = errorMessage(error, 'Could not update the star')
    return
  }

  project.value.viewer_has_starred = data.starred
  project.value.star_count = data.star_count
}

/**
 * Copies the project into the caller's account and opens the copy.
 *
 * The server does the copying — tree, modes, and gearsets — and always makes
 * the result private, so there is nothing to assemble here. Forking your own
 * project is allowed and is how you duplicate one, which is why the button is
 * offered to the owner too.
 *
 * The new project is where the user wants to be afterwards: a fork is made to
 * be worked on, and staying on the source would leave it ambiguous whether
 * anything happened at all.
 */
async function fork() {
  if (!project.value || forking.value) {
    return
  }

  forking.value = true
  forkError.value = ''

  const { data, error } = await api.POST('/projects/{projectId}/fork', {
    params: { path: { projectId: project.value.id } },
  })

  forking.value = false
  if (error || !data) {
    forkError.value = errorMessage(error, 'Could not fork the project')
    return
  }

  await navigateTo(`/projects/${data.id}`)
}

const updatedAt = computed(() =>
  project.value ? new Date(project.value.updated_at).toLocaleString() : '',
)

/**
 * Who wrote it. The username is the name everyone knows an account by; an
 * account that has not chosen one yet still has to be called something, so
 * the display name stands in until it does.
 */
const author = computed(() => {
  const owner = project.value?.owner
  if (!owner) {
    return ''
  }
  return owner.username ? `@${owner.username}` : owner.display_name
})

/**
 * What a fork came from, as the name of the thing rather than a link with
 * nothing to read: whose it was, then what they called it. An account that has
 * not chosen a username is "unknown" — the display name is theirs to change
 * and is not a handle, so it would read as one thing here and another
 * everywhere else.
 */
const forkedFrom = computed(() => {
  const source = project.value?.forked_from
  return source ? `${source.owner.username ?? 'unknown'}/${source.name}@${source.version}` : ''
})

/**
 * What has been saved, newest first. The version on its own is a number; the
 * notes beside it are what make it mean anything to somebody deciding whether
 * to take a copy.
 */
const history = ref<ProjectVersion[]>([])

async function loadHistory() {
  const { data } = await api.GET('/projects/{projectId}/versions', {
    params: { path: { projectId: projectId.value } },
  })
  // A history that would not load is not worth an error over the whole page:
  // the project is still perfectly readable without it.
  history.value = data ?? []
}

function savedOn(version: ProjectVersion): string {
  return new Date(version.created_at).toLocaleDateString()
}
</script>

<template>
  <section class="section">
    <div class="container">
      <p v-if="state === 'loading'" class="has-text-grey">Loading…</p>

      <div v-else-if="state === 'missing'" class="content">
        <h1 class="title is-4">No such project</h1>
        <p class="has-text-grey">
          It may have been deleted, or it may be private to someone else.
        </p>
        <NuxtLink class="button is-light" to="/account">Back to your account</NuxtLink>
      </div>

      <div v-else-if="state === 'error'" class="notification is-danger is-light" role="alert">
        {{ loadError }}
      </div>

      <div v-else-if="project">
        <div class="level">
          <div class="level-left">
            <div>
              <h1 class="title is-4 mb-2">
                {{ project.name }}
                <span v-if="project.job" class="tag is-light ml-2">{{ project.job }}</span>
                <NuxtLink
                  v-for="tag in project.tags"
                  :key="tag"
                  class="tag is-light ml-2"
                  :to="{ path: '/projects', query: { tag } }"
                >
                  {{ tag }}
                </NuxtLink>
              </h1>
              <p class="is-size-7 has-text-grey">
                by <span class="has-text-weight-medium">{{ author }}</span>
                <span aria-hidden="true">&nbsp;·&nbsp;</span>
                {{ project.framework.id }} {{ project.framework.version }}
                <span aria-hidden="true">·</span>
                updated {{ updatedAt }}
              </p>
            </div>
          </div>

          <div class="level-right">
            <NuxtLink
              v-if="isOwner"
              class="button is-primary is-light mr-3"
              :to="`/projects/${project.id}/edit`"
            >
              Open editor
            </NuxtLink>

            <button class="button is-light mr-3" title="See this project as a GearSwap file" @click="exporting = true">
              Export Lua
            </button>

            <button
              class="button is-light mr-3"
              :class="{ 'is-loading': forking }"
              :title="
                isOwner
                  ? 'Make a private copy of this project'
                  : 'Copy this project into your account as a private project'
              "
              @click="fork"
            >
              {{ isOwner ? 'Duplicate' : 'Fork' }}
            </button>

            <div class="field has-addons mb-0">
              <p class="control">
                <button
                  class="button"
                  :class="{ 'is-warning': project.viewer_has_starred, 'is-loading': starring }"
                  :aria-pressed="project.viewer_has_starred"
                  :title="project.viewer_has_starred ? 'Remove your star' : 'Star this project'"
                  @click="toggleStar"
                >
                  <span class="icon" aria-hidden="true">
                    {{ project.viewer_has_starred ? '★' : '☆' }}
                  </span>
                  <span>{{ project.viewer_has_starred ? 'Starred' : 'Star' }}</span>
                </button>
              </p>
              <p class="control">
                <span class="button is-static" :title="`${project.star_count} stars`">
                  {{ project.star_count }}
                </span>
              </p>
            </div>
          </div>
        </div>

        <p
          v-if="starError || forkError"
          class="has-text-danger is-size-7 has-text-right"
          role="alert"
        >
          {{ starError || forkError }}
        </p>

        <div class="card mt-4">
          <div class="card-content">
            <p v-if="project.description" class="content">{{ project.description }}</p>
            <p v-else class="has-text-grey">No description.</p>

            <table class="table is-fullwidth is-narrow">
              <tbody>
                <tr>
                  <th class="has-text-grey has-text-weight-normal">Visibility</th>
                  <td>
                    <span
                      class="tag"
                      :class="project.visibility === 'public' ? 'is-info is-light' : 'is-light'"
                    >
                      {{ project.visibility }}
                    </span>
                  </td>
                </tr>
                <tr>
                  <th class="has-text-grey has-text-weight-normal">Version</th>
                  <td>{{ project.version }}</td>
                </tr>
                <tr>
                  <th class="has-text-grey has-text-weight-normal">Stars</th>
                  <td>{{ project.star_count }}</td>
                </tr>
                <tr>
                  <th class="has-text-grey has-text-weight-normal">Author</th>
                  <td>{{ author }}</td>
                </tr>
                <tr v-if="project.forked_from">
                  <th class="has-text-grey has-text-weight-normal">Forked from</th>
                  <td>
                    <NuxtLink :to="`/projects/${project.forked_from.id}`">
                      {{ forkedFrom }}
                    </NuxtLink>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <div v-if="history.length > 1" class="card mt-4">
          <div class="card-content">
            <h2 class="title is-6 mb-3">History</h2>
            <table class="table is-fullwidth is-narrow">
              <tbody>
                <tr v-for="version in history" :key="version.version">
                  <th class="has-text-grey has-text-weight-normal version-number">
                    {{ version.version }}
                  </th>
                  <td class="has-text-grey is-size-7 version-date">{{ savedOn(version) }}</td>
                  <td>
                    <span v-if="version.reason">{{ version.reason }}</span>
                    <span v-else class="has-text-grey">
                      {{ version.version === 1 ? 'Created' : 'Saved' }}
                    </span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <div class="card mt-4">
          <div class="card-content">
            <h2 class="title is-6 mb-3">Flow</h2>
            <FlowCanvas v-if="tree.registrations.length" :model-value="tree" readonly />
            <p v-else class="has-text-grey">
              Nothing here yet. A flow is the gear this project wears, and what it wears it for.
            </p>
          </div>
        </div>
        <LuaExport
          v-if="exporting"
          :project="project"
          :tree="tree"
          @close="exporting = false"
        />
      </div>
    </div>
  </section>
</template>
