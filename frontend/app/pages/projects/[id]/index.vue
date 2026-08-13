<script setup lang="ts">
import { errorMessage, type Project } from '~/api/client'

definePageMeta({ middleware: 'auth' })

const route = useRoute()
const api = useApi()
const auth = useAuthStore()

const projectId = computed(() => String(route.params.id))

/** Only the owner can change a project, so only they are offered the editor. */
const isOwner = computed(() => project.value?.owner_id === auth.user?.id)

const state = ref<'loading' | 'ok' | 'missing' | 'error'>('loading')
const loadError = ref('')
const project = ref<Project | null>(null)

/**
 * Star failures are reported next to the button rather than replacing the
 * page: the project is still perfectly readable when a star does not land.
 */
const starring = ref(false)
const starError = ref('')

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
  state.value = 'ok'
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

const updatedAt = computed(() =>
  project.value ? new Date(project.value.updated_at).toLocaleString() : '',
)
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
              </h1>
              <p class="is-size-7 has-text-grey">
                {{ project.framework.id }} {{ project.framework.version }} · updated
                {{ updatedAt }}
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

        <p v-if="starError" class="has-text-danger is-size-7 has-text-right" role="alert">
          {{ starError }}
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
                  <th class="has-text-grey has-text-weight-normal">Stars</th>
                  <td>{{ project.star_count }}</td>
                </tr>
                <tr v-if="project.forked_from_id">
                  <th class="has-text-grey has-text-weight-normal">Forked from</th>
                  <td>
                    <NuxtLink :to="`/projects/${project.forked_from_id}`">
                      the original project
                    </NuxtLink>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
