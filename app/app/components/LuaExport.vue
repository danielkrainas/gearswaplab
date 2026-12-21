<script setup lang="ts">
import { backend, errorMessage, type ExportDestination, type Project } from '~/lib/backend'
import { generateLua, luaFileName, type CodegenGearset, type CodegenMode } from '~/lib/codegen'
import { normalizeTree, type CompositionTree } from '~/lib/tree'

/**
 * The project as the file it is for.
 *
 * The generated Lua is the whole point of the editor, so it is shown rather
 * than handed over blind: read it, copy it, or write it where GearSwap will
 * find it. With a GearSwap folder set in Settings that last one is a single
 * click; otherwise it is a save dialog, and either way the project remembers
 * where it went so the next export can go back there.
 *
 * What is exported is what the page is holding — on the editor, unsaved edits
 * included — because trying something in game before committing to it is
 * half of what an export is for.
 */
const props = defineProps<{
  project: Project
  tree: CompositionTree
  modes: CodegenMode[]
  gearsets: CodegenGearset[]
  /** The file name the page would export as, when it has an unsaved one. */
  fileName?: string
}>()

const emit = defineEmits<{
  close: []
  exported: [path: string]
}>()

const app = useAppStore()

const copied = ref(false)
const error = ref('')
const busy = ref<ExportDestination | ''>('')
/** A file that is already there, waiting on "replace it?". */
const confirming = ref<{ destination: ExportDestination; path: string } | null>(null)

const name = computed(() => {
  const chosen = props.fileName?.trim() || props.project.lua_file_name
  if (!chosen) {
    return luaFileName({ ...props.project, description: undefined, job: undefined })
  }
  // The Rust side adds the extension too; this is so the dialog says it.
  return chosen.toLowerCase().endsWith('.lua') ? chosen : `${chosen}.lua`
})

const lua = computed(() =>
  generateLua({
    project: {
      name: props.project.name,
      description: props.project.description ?? undefined,
      job: props.project.job ?? undefined,
      version: props.project.version,
      framework: props.project.framework,
    },
    tree: normalizeTree(props.tree),
    modes: props.modes,
    gearsets: props.gearsets,
  }),
)

const gearswapDir = computed(() => app.settings?.gearswap_dir ?? null)

const gearswapTarget = computed(() =>
  gearswapDir.value ? joinPath(gearswapDir.value, name.value) : null,
)

/** Offered when the last export went somewhere other than the GearSwap folder. */
const lastPath = computed(() => {
  const last = props.project.last_export_path
  return last && last !== gearswapTarget.value ? last : null
})

function joinPath(dir: string, file: string): string {
  const separator = dir.includes('\\') && !dir.includes('/') ? '\\' : '/'
  return dir.endsWith(separator) ? `${dir}${file}` : `${dir}${separator}${file}`
}

async function copy() {
  try {
    await navigator.clipboard.writeText(lua.value)
    copied.value = true
    setTimeout(() => (copied.value = false), 2000)
  } catch {
    error.value = 'Could not reach the clipboard. Select the code and copy it.'
  }
}

async function write(destination: ExportDestination, overwrite = false) {
  busy.value = destination
  error.value = ''
  confirming.value = null
  try {
    const outcome = await backend.exportLua({
      projectId: props.project.id,
      fileName: name.value,
      contents: lua.value,
      destination,
      overwrite,
    })
    if (outcome.exists) {
      confirming.value = { destination, path: outcome.exists }
    } else if (outcome.path) {
      app.toast(`Saved ${outcome.path}`)
      emit('exported', outcome.path)
    }
  } catch (failure) {
    error.value = errorMessage(failure, 'Could not write the file')
  } finally {
    busy.value = ''
  }
}

function onKeydown(event: KeyboardEvent) {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'e' && gearswapDir.value) {
    event.preventDefault()
    write('gearswap_dir')
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <EditorDialog :title="`Export ${project.name}`" roomy confirm-label="Close" @done="emit('close')" @cancel="emit('close')">
    <div class="export-layout">
      <div class="export-code">
        <div class="export-code-bar">
          <span class="is-size-7 has-text-grey">
            <AppIcon name="file" :size="14" /> {{ name }} · version {{ project.version }} ·
            {{ project.framework.id }} {{ project.framework.version }}
          </span>
          <button class="button is-small" @click="copy">
            <AppIcon :name="copied ? 'check' : 'copy'" :size="14" />
            <span>{{ copied ? 'Copied' : 'Copy' }}</span>
          </button>
        </div>
        <pre class="lua-export"><code>{{ lua }}</code></pre>
      </div>

      <aside class="export-actions">
        <p class="label is-small">Save the file</p>

        <div v-if="error" class="notification is-danger is-light is-size-7 p-3" role="alert">{{ error }}</div>

        <div v-if="confirming" class="notification is-warning is-light is-size-7 p-3">
          <p class="mb-2"><strong>{{ confirming.path }}</strong> already exists.</p>
          <div class="buttons are-small">
            <button class="button is-warning" @click="write(confirming.destination, true)">Replace it</button>
            <button class="button" @click="confirming = null">Cancel</button>
          </div>
        </div>

        <template v-if="gearswapTarget">
          <button
            class="button is-primary is-fullwidth export-button"
            :class="{ 'is-loading': busy === 'gearswap_dir' }"
            @click="write('gearswap_dir')"
          >
            <AppIcon name="folder" />
            <span>Save to GearSwap folder</span>
          </button>
          <p class="help mb-4 export-path" :title="gearswapTarget">{{ gearswapTarget }} · <kbd>Ctrl</kbd>+<kbd>E</kbd></p>
        </template>
        <p v-else class="is-size-7 has-text-grey mb-4">
          Set your GearSwap data folder in <NuxtLink to="/settings" @click="emit('close')">Settings</NuxtLink>
          to save there in one click.
        </p>

        <template v-if="lastPath">
          <button
            class="button is-fullwidth export-button"
            :class="{ 'is-loading': busy === 'last' }"
            @click="write('last')"
          >
            <AppIcon name="refresh" />
            <span>Save again to last place</span>
          </button>
          <p class="help mb-4 export-path" :title="lastPath">{{ lastPath }}</p>
        </template>

        <button
          class="button is-fullwidth export-button"
          :class="{ 'is-loading': busy === 'choose' }"
          @click="write('choose')"
        >
          <AppIcon name="save" />
          <span>Save as…</span>
        </button>

        <div class="export-hint">
          <p class="is-size-7 has-text-grey">
            The file needs <a href="https://github.com/danielkrainas/snugswap">SnugSwap</a> installed
            where GearSwap can find it. After saving, run <code>//gs reload</code> in game.
          </p>
        </div>
      </aside>
    </div>
  </EditorDialog>
</template>
