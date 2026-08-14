<script setup lang="ts">
import { createApiClient, errorMessage, type FrameworkTarget } from '~/api/client'

/**
 * Starting a project: the few things that cannot be changed later without
 * thinking about them, and nothing else. Everything a project actually
 * contains — modes, gear sets, the composition tree — is the editor's job, so
 * this form ends by opening it.
 *
 * The path is static, so it wins over `[id].vue` in route matching; a project
 * id is a uuid and can never be the literal "new".
 */
definePageMeta({ middleware: 'auth' })
useHead({ title: 'New project' })

const api = useApi()
const config = useRuntimeConfig()

/** The jobs a GearSwap file is usually written for, offered as suggestions. */
const JOBS = [
  'WAR', 'MNK', 'WHM', 'BLM', 'RDM', 'THF', 'PLD', 'DRK', 'BST', 'BRD', 'RNG',
  'SAM', 'NIN', 'DRG', 'SMN', 'BLU', 'COR', 'PUP', 'DNC', 'SCH', 'GEO', 'RUN',
]

const name = ref('')
const job = ref('')
const description = ref('')
const visibility = ref<'private' | 'public'>('private')
const framework = ref('')

const error = ref('')
const submitting = ref(false)

/**
 * The catalog is public, and a project is pinned to one of its entries, so the
 * choice is offered rather than assumed — even while there is only one.
 */
const { data: frameworks } = await useAsyncData<FrameworkTarget[]>(
  'frameworks',
  async () => {
    const { data } = await createApiClient(config.public.apiBase).GET('/frameworks')
    return data ?? []
  },
  { default: () => [], server: false },
)

watchEffect(() => {
  const first = frameworks.value?.[0]
  if (framework.value === '' && first) {
    framework.value = frameworkKey(first)
  }
})

/** A framework reference is an id and a version; a select carries one value. */
function frameworkKey(target: FrameworkTarget): string {
  return `${target.id}@${target.version}`
}

const canSubmit = computed(
  () => name.value.trim() !== '' && framework.value !== '' && !submitting.value,
)

async function submit() {
  if (!canSubmit.value) {
    return
  }

  const [id, version] = framework.value.split('@')
  if (!id || !version) {
    error.value = 'Pick what this project generates for'
    return
  }

  error.value = ''
  submitting.value = true

  const { data, error: failed } = await api.POST('/projects', {
    body: {
      name: name.value.trim(),
      framework: { id, version },
      visibility: visibility.value,
      ...(job.value.trim() ? { job: job.value.trim().toUpperCase() } : {}),
      ...(description.value.trim() ? { description: description.value.trim() } : {}),
    },
  })

  submitting.value = false
  if (failed || !data) {
    error.value = errorMessage(failed, 'Could not create the project')
    return
  }

  // Straight into the editor: an empty project is not worth looking at.
  await navigateTo(`/projects/${data.id}/edit`)
}
</script>

<template>
  <section class="section">
    <div class="container">
      <div class="auth-card">
        <p class="is-size-7 has-text-grey mb-1">
          <NuxtLink to="/projects">← Projects</NuxtLink>
        </p>
        <h1 class="title is-4">New project</h1>
        <p class="subtitle is-6 has-text-grey">
          One project is one GearSwap file, usually for one job.
        </p>

        <div v-if="error" class="notification is-danger is-light" role="alert">
          {{ error }}
        </div>

        <form novalidate @submit.prevent="submit">
          <div class="field">
            <label class="label" for="name">Name</label>
            <div class="control">
              <input
                id="name"
                v-model="name"
                class="input"
                type="text"
                maxlength="120"
                placeholder="e.g. WHM Endgame"
                required
                :disabled="submitting"
              >
            </div>
          </div>

          <div class="field">
            <label class="label" for="job">Job</label>
            <div class="control">
              <input
                id="job"
                v-model="job"
                class="input"
                type="text"
                list="jobs"
                placeholder="Optional, e.g. WHM"
                :disabled="submitting"
              >
              <datalist id="jobs">
                <option v-for="entry in JOBS" :key="entry" :value="entry" />
              </datalist>
            </div>
          </div>

          <div class="field">
            <label class="label" for="description">Description</label>
            <div class="control">
              <textarea
                id="description"
                v-model="description"
                class="textarea"
                rows="2"
                placeholder="Optional. What this file is for."
                :disabled="submitting"
              />
            </div>
          </div>

          <div class="field">
            <label class="label" for="framework">Generates for</label>
            <div class="control">
              <div class="select is-fullwidth">
                <select id="framework" v-model="framework" :disabled="submitting">
                  <option
                    v-for="target in frameworks"
                    :key="frameworkKey(target)"
                    :value="frameworkKey(target)"
                  >
                    {{ target.name }} {{ target.version }}
                  </option>
                </select>
              </div>
            </div>
            <p class="help">
              The framework the generated Lua targets. You choose when to move a project to a
              newer one.
            </p>
          </div>

          <div class="field">
            <label class="label" for="visibility">Visibility</label>
            <div class="control">
              <div class="select is-fullwidth">
                <select id="visibility" v-model="visibility" :disabled="submitting">
                  <option value="private">Private — only you can see it</option>
                  <option value="public">Public — anyone can read and fork it</option>
                </select>
              </div>
            </div>
          </div>

          <div class="field mt-5">
            <div class="control">
              <button
                type="submit"
                class="button is-primary is-fullwidth"
                :class="{ 'is-loading': submitting }"
                :disabled="!canSubmit"
              >
                Create project
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>
  </section>
</template>
