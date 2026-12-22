<script setup lang="ts">
import { backend, errorMessage, JOBS, LIMITS } from '~/lib/backend'

/**
 * Starting a project: the few things worth saying up front, and nothing else.
 * Everything a project contains — modes, gear sets, the flow — is the
 * editor's job, so creating one opens it.
 */
const emit = defineEmits<{ close: [] }>()

const app = useAppStore()

const name = ref('')
const job = ref('')
const description = ref('')
const framework = ref(app.frameworks[0] ? `${app.frameworks[0].id}@${app.frameworks[0].version}` : '')
const error = ref('')
const submitting = ref(false)

const nameInput = useTemplateRef<HTMLInputElement>('nameInput')
onMounted(() => nameInput.value?.focus())

const canSubmit = computed(() => name.value.trim() !== '' && framework.value !== '' && !submitting.value)

/** Set once someone tries to create a project with no name, so they are told. */
const nameMissing = ref(false)
watch(name, (value) => {
  if (value.trim() !== '') nameMissing.value = false
})

async function submit() {
  if (name.value.trim() === '') {
    nameMissing.value = true
    nameInput.value?.focus()
    return
  }
  if (!canSubmit.value) {
    return
  }
  const [id, version] = framework.value.split('@')
  submitting.value = true
  error.value = ''
  try {
    const project = await backend.createProject({
      name: name.value.trim(),
      framework: { id: id!, version: version! },
      ...(job.value.trim() ? { job: job.value.trim().toUpperCase() } : {}),
      ...(description.value.trim() ? { description: description.value.trim() } : {}),
    })
    await app.refreshProjects()
    emit('close')
    await navigateTo(`/projects/${project.id}/edit`)
  } catch (failure) {
    error.value = errorMessage(failure, 'Could not create the project')
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <EditorDialog title="New project" confirm-label="Create project" @done="submit" @cancel="emit('close')">
    <form novalidate @submit.prevent="submit">
      <p class="has-text-grey is-size-7 mb-4">
        One project is one GearSwap file, usually for one job. Everything here can be changed later.
      </p>

      <div v-if="error" class="notification is-danger is-light" role="alert">{{ error }}</div>

      <div class="field">
        <label class="label is-small" for="new-name">Name</label>
        <div class="control">
          <input
            id="new-name"
            ref="nameInput"
            v-model="name"
            class="input"
            :class="{ 'is-danger': nameMissing }"
            type="text"
            :maxlength="LIMITS.name"
            placeholder="e.g. WHM Endgame"
            :aria-invalid="nameMissing"
          >
        </div>
        <p v-if="nameMissing" class="help is-danger" role="alert">Give the project a name.</p>
      </div>

      <div class="columns is-variable is-3 mb-0">
        <div class="column" :class="{ 'is-4': app.frameworks.length > 1 }">
          <div class="field">
            <label class="label is-small" for="new-job">Job</label>
            <div class="control">
              <input
                id="new-job"
                v-model="job"
                class="input"
                type="text"
                list="new-jobs"
                maxlength="8"
                placeholder="WHM"
              >
              <datalist id="new-jobs">
                <option v-for="entry in JOBS" :key="entry" :value="entry" />
              </datalist>
            </div>
          </div>
        </div>
        <!-- Only a choice when there is more than one library to write for. -->
        <div v-if="app.frameworks.length > 1" class="column">
          <div class="field">
            <label class="label is-small" for="new-framework">Write the Lua for</label>
            <div class="control">
              <div class="select is-fullwidth">
                <select id="new-framework" v-model="framework">
                  <option
                    v-for="target in app.frameworks"
                    :key="`${target.id}@${target.version}`"
                    :value="`${target.id}@${target.version}`"
                  >
                    {{ target.name }}
                  </option>
                </select>
              </div>
            </div>
            <p class="help">Either one; you can switch later under File info.</p>
          </div>
        </div>
      </div>

      <div class="field">
        <label class="label is-small" for="new-description">Description</label>
        <div class="control">
          <textarea
            id="new-description"
            v-model="description"
            class="textarea"
            rows="2"
            placeholder="Optional. What this file is for."
          />
        </div>
      </div>

      <!-- Enter in a field submits, as it would in any form. -->
      <button type="submit" class="is-hidden" />
    </form>
  </EditorDialog>
</template>
