<script setup lang="ts">
import { errorMessage, type Project } from '~/api/client'

definePageMeta({ middleware: 'auth' })
useHead({ title: 'Your account' })

const auth = useAuthStore()
const api = useApi()

const signingOutEverywhere = ref(false)

/** The caller's own projects, newest first. */
const projectsState = ref<'loading' | 'ok' | 'error'>('loading')
const projectsError = ref('')
const projects = ref<Project[]>([])

async function loadProjects() {
  projectsState.value = 'loading'
  projectsError.value = ''

  const { data, error } = await api.GET('/projects', {
    params: { query: { owner: 'me', limit: 10 } },
  })
  if (error) {
    projectsState.value = 'error'
    projectsError.value = errorMessage(error, 'Could not load projects')
    return
  }

  projects.value = data.items
  projectsState.value = 'ok'
}

onMounted(loadProjects)

async function signOutEverywhere() {
  signingOutEverywhere.value = true
  try {
    await auth.logout(true)
    await navigateTo('/')
  } finally {
    signingOutEverywhere.value = false
  }
}

const memberSince = computed(() => {
  const created = auth.user?.created_at
  return created ? new Date(created).toLocaleDateString() : ''
})
</script>

<template>
  <section class="section">
    <div class="container">
      <div v-if="auth.restoring" class="has-text-grey">Restoring session…</div>

      <div v-else-if="auth.user">
        <h1 class="title is-4">Your account</h1>

        <div class="card mb-5">
          <div class="card-content">
            <div class="media">
              <div v-if="auth.user.avatar_url" class="media-left">
                <figure class="image is-64x64">
                  <img class="is-rounded" :src="auth.user.avatar_url" alt="">
                </figure>
              </div>
              <div class="media-content">
                <p class="title is-5">{{ auth.user.display_name }}</p>
                <p class="subtitle is-6 has-text-grey">
                  {{ auth.user.email ?? 'No email on this account' }}
                </p>
              </div>
            </div>

            <div class="content">
              <div class="tags">
                <span v-for="role in auth.user.roles" :key="role" class="tag is-primary is-light">
                  {{ role }}
                </span>
              </div>

              <table class="table is-fullwidth is-narrow">
                <tbody>
                  <tr>
                    <th class="has-text-grey has-text-weight-normal">Member since</th>
                    <td>{{ memberSince }}</td>
                  </tr>
                  <tr>
                    <th class="has-text-grey has-text-weight-normal">Password sign-in</th>
                    <td>{{ auth.user.has_password ? 'Enabled' : 'Not set' }}</td>
                  </tr>
                  <tr>
                    <th class="has-text-grey has-text-weight-normal">Linked accounts</th>
                    <td>
                      <span v-if="auth.user.identities.length === 0" class="has-text-grey">
                        None
                      </span>
                      <span
                        v-for="identity in auth.user.identities"
                        :key="identity.provider"
                        class="tag is-info is-light mr-1"
                      >
                        {{ identity.provider }}
                      </span>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>

        <div class="card mb-5">
          <div class="card-content">
            <h2 class="title is-6">Your projects</h2>

            <p v-if="projectsState === 'loading'" class="has-text-grey">Loading…</p>
            <p v-else-if="projectsState === 'error'" class="has-text-danger">
              {{ projectsError }}
            </p>
            <p v-else-if="projects.length === 0" class="has-text-grey">
              No projects yet. Each one becomes a single GearSwap Lua file.
            </p>
            <table v-else class="table is-fullwidth is-narrow">
              <tbody>
                <tr v-for="project in projects" :key="project.id">
                  <td>
                    <NuxtLink class="has-text-weight-medium" :to="`/projects/${project.id}`">
                      {{ project.name }}
                    </NuxtLink>
                    <span v-if="project.job" class="tag is-light ml-2">{{ project.job }}</span>
                  </td>
                  <td class="has-text-grey">
                    {{ project.framework.id }} {{ project.framework.version }}
                  </td>
                  <td>
                    <span
                      class="tag"
                      :class="project.visibility === 'public' ? 'is-info is-light' : 'is-light'"
                    >
                      {{ project.visibility }}
                    </span>
                  </td>
                  <td class="has-text-grey" :title="`${project.star_count} stars`">
                    <span aria-hidden="true">★</span> {{ project.star_count }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <div class="buttons">
          <button
            class="button is-light"
            :class="{ 'is-loading': signingOutEverywhere }"
            @click="signOutEverywhere"
          >
            Sign out everywhere
          </button>
        </div>
        <p class="is-size-7 has-text-grey">
          Signing out everywhere revokes every session on every device.
        </p>
      </div>
    </div>
  </section>
</template>
