<script setup lang="ts">
import { errorMessage, type Project } from '~/api/client'
import {
  generateLua,
  luaFileName,
  type CodegenGearset,
  type CodegenMode,
} from '~/lib/codegen'
import { normalizeGear, normalizeTree, type CompositionTree } from '~/lib/tree'

/**
 * The project as the file it is for.
 *
 * The generated Lua is the whole point of the editor, so it is shown rather
 * than handed over blind: someone about to drop this into their Windower
 * folder can read it first, copy it, or save it.
 *
 * The modes and the gear sets are fetched here rather than passed in, because
 * both pages that offer this have the project and its tree and neither of them
 * has any other use for the rest.
 */
const props = defineProps<{
  project: Project
  /** The tree as the page holds it, which on the editor is what is on screen. */
  tree: CompositionTree
  /**
   * The modes and gear sets as the page holds them. The editor has both in
   * hand, including edits nobody has saved, and what it is showing is what it
   * should be exporting; a page that has neither leaves them out and they are
   * read from the server instead.
   */
  modes?: CodegenMode[]
  gearsets?: CodegenGearset[]
}>()

const emit = defineEmits<{ close: [] }>()

const api = useApi()

const state = ref<'loading' | 'ok' | 'error'>('loading')
const error = ref('')
const lua = ref('')
const copied = ref(false)

const fileName = computed(() => luaFileName(props.project))

onMounted(async () => {
  let modes: CodegenMode[] = props.modes ?? []
  let gearsets: CodegenGearset[] = props.gearsets ?? []

  if (!props.modes || !props.gearsets) {
    const [loadedModes, loadedGearsets] = await Promise.all([
      api.GET('/projects/{projectId}/modes', {
        params: { path: { projectId: props.project.id } },
      }),
      api.GET('/projects/{projectId}/gearsets', {
        params: { path: { projectId: props.project.id } },
      }),
    ])

    if (loadedModes.error || loadedGearsets.error) {
      state.value = 'error'
      error.value = errorMessage(
        loadedModes.error ?? loadedGearsets.error,
        'Could not read everything this project needs',
      )
      return
    }

    modes = props.modes ?? loadedModes.data ?? []
    // The stored document is opaque on the wire, and is read the same way the
    // editor reads it.
    gearsets =
      props.gearsets ??
      (loadedGearsets.data ?? []).map((gearset) => ({
        name: gearset.name,
        description: gearset.description,
        gear: normalizeGear(gearset.gear),
      }))
  }

  lua.value = generateLua({
    project: {
      name: props.project.name,
      description: props.project.description,
      job: props.project.job,
      version: props.project.version,
      framework: { id: props.project.framework.id, version: props.project.framework.version },
    },
    // The tree the page is holding, normalized the same way it was on the way
    // in: what is generated is what is on screen.
    tree: normalizeTree(props.tree),
    modes,
    gearsets,
  })
  state.value = 'ok'
})

async function copy() {
  try {
    await navigator.clipboard.writeText(lua.value)
    copied.value = true
    setTimeout(() => (copied.value = false), 2000)
  } catch {
    // Clipboard access can be refused, and the code is on screen either way.
    error.value = 'Could not reach the clipboard. Select the code and copy it.'
  }
}

/** Hands the file over as a file, since that is where it is going. */
function download() {
  const blob = new Blob([lua.value], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = fileName.value
  link.click()
  URL.revokeObjectURL(url)
}
</script>

<template>
  <EditorDialog :title="`${project.name} as Lua`" confirm-label="Close" @done="emit('close')" @cancel="emit('close')">
    <p v-if="state === 'loading'" class="has-text-grey">Generating…</p>

    <div v-else-if="state === 'error'" class="notification is-danger is-light" role="alert">
      {{ error }}
    </div>

    <template v-else>
      <div class="is-flex is-justify-content-space-between is-align-items-center mb-3">
        <p class="is-size-7 has-text-grey">
          Version {{ project.version }}, for {{ project.framework.id }}
          {{ project.framework.version }}. Save it as
          <code>{{ fileName }}</code> in your GearSwap data folder.
        </p>

        <div class="buttons are-small mb-0">
          <button class="button is-light" @click="copy">
            {{ copied ? 'Copied' : 'Copy' }}
          </button>
          <button class="button is-primary is-light" @click="download">Download</button>
        </div>
      </div>

      <p v-if="error" class="help is-danger" role="alert">{{ error }}</p>

      <pre class="lua-export"><code>{{ lua }}</code></pre>
    </template>
  </EditorDialog>
</template>
