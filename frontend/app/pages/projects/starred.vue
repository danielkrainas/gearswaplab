<script setup lang="ts">
import { errorMessage, type Project } from '~/api/client'

/**
 * The projects this user has starred.
 *
 * The path is static, so it wins over `[id].vue` in route matching — a
 * project id is a uuid and can never be the literal "starred".
 */
definePageMeta({ middleware: 'auth' })
useHead({ title: 'Starred projects' })

const api = useApi()

const state = ref<'loading' | 'ok' | 'error'>('loading')
const loadError = ref('')
const projects = ref<Project[]>([])

/** Cursor for the next page, empty once the end has been reached. */
const cursor = ref('')
const loadingMore = ref(false)

async function loadPage(append = false) {
  loadError.value = ''
  if (append) {
    loadingMore.value = true
  } else {
    state.value = 'loading'
  }

  const { data, error } = await api.GET('/projects', {
    params: {
      query: {
        starred: 'me',
        limit: 25,
        ...(append && cursor.value ? { cursor: cursor.value } : {}),
      },
    },
  })

  loadingMore.value = false
  if (error) {
    // A failed "load more" leaves what is already on screen in place; only a
    // failed first page has nothing to show but the error.
    loadError.value = errorMessage(error, 'Could not load starred projects')
    if (!append) {
      state.value = 'error'
    }
    return
  }

  projects.value = append ? [...projects.value, ...data.items] : data.items
  cursor.value = data.next_cursor ?? ''
  state.value = 'ok'
}

onMounted(() => loadPage())
</script>

<template>
  <section class="section">
    <div class="container">
      <h1 class="title is-4">Starred projects</h1>
      <p class="subtitle is-6 has-text-grey">
        Everything you have starred, most recently updated first.
      </p>

      <p v-if="state === 'loading'" class="has-text-grey">Loading…</p>

      <div v-else-if="state === 'error'" class="notification is-danger is-light" role="alert">
        {{ loadError }}
      </div>

      <div v-else-if="projects.length === 0" class="card">
        <div class="card-content has-text-centered">
          <p class="has-text-grey">
            Nothing starred yet. Star a project and it will be waiting here.
          </p>
        </div>
      </div>

      <div v-else class="card">
        <div class="card-content">
          <ProjectTable :projects="projects" />

          <p v-if="loadError" class="has-text-danger is-size-7" role="alert">
            {{ loadError }}
          </p>

          <button
            v-if="cursor"
            class="button is-light is-fullwidth"
            :class="{ 'is-loading': loadingMore }"
            @click="loadPage(true)"
          >
            Load more
          </button>
        </div>
      </div>
    </div>
  </section>
</template>
