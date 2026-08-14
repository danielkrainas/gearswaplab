<script setup lang="ts">
import { errorMessage, type Mode, type NamedGearset, type Project } from '~/api/client'
import {
  REGISTRATION_PHASES,
  describeRegistration,
  emptyTree,
  newId,
  newRegistration,
  normalizeTree,
  phaseDescriptor,
  trimTree,
  type CompositionTree,
  type GearExpression,
  type PhaseDescriptor,
  type Registration,
  type RegistrationPhase,
  type SlotMap,
} from '~/lib/tree'

/**
 * The project editor: the composition tree, the project's modes, and its
 * job-scoped gear sets, as three tabs over one project.
 *
 * Each tab is edited locally and saved on its own, because each is a
 * different resource on the API — the tree travels as one document on the
 * project, modes are written as a whole list, and gear sets are individual
 * resources. Nothing is written as you type: what is on screen is a draft
 * until it is saved, and the header says when a draft has diverged.
 */
definePageMeta({ middleware: 'auth' })

const route = useRoute()
const router = useRouter()
const api = useApi()
const auth = useAuthStore()

const projectId = computed(() => String(route.params.id))

type Tab = 'flow' | 'modes' | 'gearsets'

const TABS: { value: Tab; label: string }[] = [
  { value: 'flow', label: 'Flow' },
  { value: 'modes', label: 'Modes' },
  { value: 'gearsets', label: 'Gear sets' },
]

const tab = ref<Tab>(TABS.some((entry) => entry.value === route.query.tab)
  ? (route.query.tab as Tab)
  : 'flow')

// The tab lives in the URL so a reload, a bookmark, or a shared link comes
// back to the same place.
watch(tab, (value) => {
  router.replace({ query: { ...route.query, tab: value } })
})

const state = ref<'loading' | 'ok' | 'missing' | 'error'>('loading')
const loadError = ref('')
const project = ref<Project | null>(null)

const isOwner = computed(
  () => project.value !== null && project.value.owner_id === auth.user?.id,
)

useHead(() => ({ title: project.value ? `Editing ${project.value.name}` : 'Editor' }))

/* ----------------------------------------------------------------- flow -- */

const tree = ref<CompositionTree>(emptyTree())
/** The tree as it was last known to be stored, for change detection. */
const storedTree = ref(JSON.stringify(emptyTree()))
const flowDirty = computed(() => JSON.stringify(tree.value) !== storedTree.value)

const newPhase = ref<RegistrationPhase>('idle')
const newKey = ref('')
const newPhaseDescriptor = computed(() => phaseDescriptor(newPhase.value))

function addRegistration() {
  const keys = newPhaseDescriptor.value?.keys === 'none' ? [] : splitKeys(newKey.value)
  tree.value = {
    ...tree.value,
    registrations: [...tree.value.registrations, newRegistration(newPhase.value, keys)],
  }
  newKey.value = ''
}

/**
 * Keys are typed as one field and stored as a list: the framework registers
 * one set against many keys with its `_all` forms, and "Cure, Cure II" is how
 * anyone would write that.
 */
function splitKeys(keys: string): string[] {
  return keys
    .split(',')
    .map((key) => key.trim())
    .filter((key) => key !== '')
}

/**
 * A phase that names one thing keeps what was typed as the one key; one that
 * takes many splits on commas.
 *
 * Only the leading space is dropped, so that splitting and re-joining is the
 * same text it started as: the field is redrawn from the list on every
 * keystroke, and any tidying here would fight whoever is typing.
 */
function setRegistrationKeys(index: number, phase: RegistrationPhase, value: string) {
  const keys =
    phaseDescriptor(phase)?.keys === 'one'
      ? [value]
      : value.split(',').map((key) => key.trimStart())

  updateRegistration(index, { keys })
}

/**
 * Changing the phase changes how many keys it can hold, so the keys follow:
 * a phase that names one thing keeps the first, and one that names none keeps
 * nothing.
 */
function changeRegistrationPhase(index: number, phase: RegistrationPhase) {
  const registration = tree.value.registrations[index]
  if (!registration) {
    return
  }

  const keys = phaseDescriptor(phase)?.keys ?? 'none'
  updateRegistration(index, {
    phase,
    keys: keys === 'none' ? [] : keys === 'one' ? registration.keys.slice(0, 1) : registration.keys,
  })
}

function updateRegistration(index: number, patch: Partial<Registration>) {
  tree.value = {
    ...tree.value,
    registrations: tree.value.registrations.map((registration, i) =>
      i === index ? { ...registration, ...patch } : registration,
    ),
  }
}

function setRegistrationGear(index: number, gear: GearExpression) {
  updateRegistration(index, { gear })
}

function removeRegistration(index: number) {
  tree.value = {
    ...tree.value,
    registrations: tree.value.registrations.filter((_, i) => i !== index),
  }
}

function keyFieldFor(phase: RegistrationPhase): PhaseDescriptor | undefined {
  const descriptor = phaseDescriptor(phase)
  return descriptor?.keys === 'none' ? undefined : descriptor
}

/* ---------------------------------------------------------------- modes -- */

/**
 * Modes carry a local id: the list is edited as a whole and written back as a
 * whole, so rows need an identity of their own before the server has given
 * them one.
 */
/**
 * The two kinds are different things at runtime, not two spellings of one.
 * A boolean mode is flipped between true and false and carries no values of
 * its own; a cycle steps through the values given here, in order.
 */
type ModeKind = 'boolean' | 'cycle'

/** What a boolean mode can start at. */
const BOOLEAN_VALUES = ['true', 'false']

interface ModeDraft {
  localId: string
  name: string
  description: string
  kind: ModeKind
  values: string
  initialValue: string
  /** The key the framework binds to toggling this mode, in Windower spelling. */
  shortcut: string
  /** The gear each value wears, by value. */
  gearsetMappings: Record<string, string>
}

const modes = ref<ModeDraft[]>([])
const storedModes = ref('[]')
const modesDirty = computed(() => JSON.stringify(modes.value) !== storedModes.value)
const modesError = ref('')

/** The mode open in the editing dialog, by local id; empty when none is. */
const editingMode = ref('')
const editingModeIndex = computed(() =>
  modes.value.findIndex((mode) => mode.localId === editingMode.value),
)
const editingModeDraft = computed(() => modes.value[editingModeIndex.value])

/**
 * Modes as the block editor wants them: a name and the values to branch on.
 * A boolean mode branches on true and false, which are the framework's rather
 * than the project's, so they are supplied here.
 */
const modeOptions = computed(() =>
  modes.value
    .filter((mode) => mode.name.trim() !== '')
    .map((mode) => ({
      name: mode.name.trim(),
      values: mode.kind === 'boolean' ? BOOLEAN_VALUES : splitValues(mode.values),
    })),
)

const modeProblems = computed(() => {
  const problems: string[] = []
  const seen = new Set<string>()
  const shortcuts = new Set<string>()

  for (const mode of modes.value) {
    const name = mode.name.trim()
    if (name === '') {
      problems.push('Every mode needs a name.')
      continue
    }
    if (seen.has(name.toLowerCase())) {
      problems.push(`More than one mode is called ${name}.`)
    }
    seen.add(name.toLowerCase())

    if (mode.kind === 'cycle' && splitValues(mode.values).length === 0) {
      problems.push(`${name} cycles through nothing. Give it some values.`)
    }

    // A key binds to one command; a second mode claiming it would take the
    // first one's binding away.
    const shortcut = mode.shortcut.trim().toLowerCase()
    if (shortcut !== '') {
      if (shortcuts.has(shortcut)) {
        problems.push(`${mode.shortcut.trim()} is bound to more than one mode.`)
      }
      if (/\s/.test(shortcut)) {
        problems.push(`${name} has a shortcut that is not a single key.`)
      }
      shortcuts.add(shortcut)
    }
  }
  return [...new Set(problems)]
})

function splitValues(values: string): string[] {
  return values
    .split(',')
    .map((value) => value.trim())
    .filter((value) => value !== '')
}

function addMode() {
  const draft: ModeDraft = {
    localId: newId(),
    name: '',
    description: '',
    kind: 'boolean',
    values: '',
    initialValue: 'false',
    shortcut: '',
    gearsetMappings: {},
  }
  modes.value = [...modes.value, draft]
  editingMode.value = draft.localId
}

/** What a mode can start at, and can wear gear for: its values, or true/false. */
function startingValues(mode: ModeDraft): string[] {
  return mode.kind === 'boolean' ? BOOLEAN_VALUES : splitValues(mode.values)
}

/**
 * The gear the mode wears, as the API takes it: only values the mode can
 * actually hold, and only the ones that name a set. Editing a mode's values
 * can leave mappings behind, and gear for a value that no longer exists is
 * gear that never gets worn.
 */
function mappingsFor(mode: ModeDraft): Record<string, string> {
  const mappings: Record<string, string> = {}
  for (const value of startingValues(mode)) {
    const gearset = mode.gearsetMappings[value]?.trim()
    if (gearset) {
      mappings[value] = gearset
    }
  }
  return mappings
}

function setModeMapping(index: number, value: string, gearset: string) {
  const mode = modes.value[index]
  if (!mode) {
    return
  }
  updateMode(index, { gearsetMappings: { ...mode.gearsetMappings, [value]: gearset } })
}

function updateMode(index: number, patch: Partial<ModeDraft>) {
  modes.value = modes.value.map((mode, i) => (i === index ? { ...mode, ...patch } : mode))
}

/**
 * Editing the values can invalidate the value the mode starts at. Rather than
 * leave the field pointing at something that is no longer offered, it follows
 * the list: keep it if it survived, otherwise start at the first value.
 */
function setModeValues(index: number, values: string) {
  const mode = modes.value[index]
  if (!mode) {
    return
  }

  const available = splitValues(values)
  const initialValue = available.includes(mode.initialValue)
    ? mode.initialValue
    : (available[0] ?? '')

  updateMode(index, { values, initialValue })
}

/**
 * Changing kind changes what the mode can hold, so where it starts follows.
 * A boolean's values are the framework's, so the ones typed for a cycle are
 * kept rather than thrown away — switching back finds them still there.
 */
function changeModeKind(index: number, kind: ModeKind) {
  const mode = modes.value[index]
  if (!mode) {
    return
  }

  const available = kind === 'boolean' ? BOOLEAN_VALUES : splitValues(mode.values)
  const initialValue = available.includes(mode.initialValue)
    ? mode.initialValue
    : (available[0] ?? '')

  updateMode(index, { kind, initialValue })
}

function removeMode(index: number) {
  if (modes.value[index]?.localId === editingMode.value) {
    editingMode.value = ''
  }
  modes.value = modes.value.filter((_, i) => i !== index)
}

function modeDraftsFrom(loaded: Mode[]): ModeDraft[] {
  return loaded.map((mode) => {
    const values = mode.values ?? []
    // A kind this version does not know can only come from a database behind
    // the code. Reading it as a cycle keeps the values on screen; a boolean
    // would drop them.
    const kind: ModeKind = mode.kind === 'boolean' ? 'boolean' : 'cycle'
    const available = kind === 'boolean' ? BOOLEAN_VALUES : values

    return {
      localId: mode.id,
      name: mode.name,
      description: mode.description ?? '',
      kind,
      values: values.join(', '),
      initialValue: mode.initial_value ?? available[0] ?? '',
      shortcut: mode.shortcut ?? '',
      gearsetMappings: { ...(mode.gearset_mappings ?? {}) },
    }
  })
}

/* ------------------------------------------------------------- gearsets -- */

interface GearsetDraft {
  localId: string
  /** Present once the set exists on the server. */
  serverId?: string
  name: string
  description: string
  slots: SlotMap
}

const gearsets = ref<GearsetDraft[]>([])
const storedGearsets = ref('[]')
/**
 * Gear sets are individual resources, so a set removed here is only gone once
 * the server has been told. Their ids wait here until the tab is saved.
 */
const removedGearsetIds = ref<string[]>([])
const gearsetsDirty = computed(
  () => JSON.stringify(gearsets.value) !== storedGearsets.value || removedGearsetIds.value.length > 0,
)
const gearsetsError = ref('')

/** The set open in the editing dialog, by local id; empty when none is. */
const editingGearset = ref('')
const editingIndex = computed(() =>
  gearsets.value.findIndex((gearset) => gearset.localId === editingGearset.value),
)
const editingDraft = computed(() => gearsets.value[editingIndex.value])

const gearsetNames = computed(() =>
  gearsets.value.map((gearset) => gearset.name.trim()).filter((name) => name !== ''),
)

/**
 * What the API would refuse, said before the round trip: a set is referenced
 * from the flow by name, so it needs one, and two sets cannot share it.
 */
const gearsetProblems = computed(() => {
  const problems: string[] = []
  const seen = new Set<string>()

  for (const gearset of gearsets.value) {
    const name = gearset.name.trim()
    if (name === '') {
      problems.push('Every gear set needs a name.')
      continue
    }
    if (seen.has(name.toLowerCase())) {
      problems.push(`More than one gear set is called ${name}.`)
    }
    seen.add(name.toLowerCase())
  }
  return [...new Set(problems)]
})

function addGearset() {
  const draft: GearsetDraft = { localId: newId(), name: '', description: '', slots: {} }
  gearsets.value = [...gearsets.value, draft]
  editingGearset.value = draft.localId
}

function updateGearset(index: number, patch: Partial<GearsetDraft>) {
  gearsets.value = gearsets.value.map((gearset, i) =>
    i === index ? { ...gearset, ...patch } : gearset,
  )
}

function removeGearset(index: number) {
  const gearset = gearsets.value[index]
  if (gearset?.serverId) {
    removedGearsetIds.value = [...removedGearsetIds.value, gearset.serverId]
  }
  if (gearset?.localId === editingGearset.value) {
    editingGearset.value = ''
  }
  gearsets.value = gearsets.value.filter((_, i) => i !== index)
}

function slotCount(gearset: GearsetDraft): number {
  return Object.keys(gearset.slots).length
}

/* ----------------------------------------------------------------- load -- */

async function load() {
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
  storedTree.value = JSON.stringify(tree.value)
  state.value = 'ok'

  await Promise.all([loadModes(), loadGearsets()])
}

async function loadModes() {
  const { data, error } = await api.GET('/projects/{projectId}/modes', {
    params: { path: { projectId: projectId.value } },
  })
  if (error) {
    modesError.value = errorMessage(error, 'Could not load the modes')
    return
  }

  modesError.value = ''
  modes.value = modeDraftsFrom(data)
  storedModes.value = JSON.stringify(modes.value)
}

async function loadGearsets() {
  const { data, error } = await api.GET('/projects/{projectId}/gearsets', {
    params: { path: { projectId: projectId.value } },
  })
  if (error) {
    gearsetsError.value = errorMessage(error, 'Could not load the gear sets')
    return
  }

  gearsetsError.value = ''
  gearsets.value = gearsetDraftsFrom(data)
  storedGearsets.value = JSON.stringify(gearsets.value)
  removedGearsetIds.value = []
}

function gearsetDraftsFrom(loaded: NamedGearset[]): GearsetDraft[] {
  return loaded.map((gearset) => ({
    localId: gearset.id,
    serverId: gearset.id,
    name: gearset.name,
    description: gearset.description ?? '',
    slots: gearset.slots,
  }))
}

onMounted(load)

/* ----------------------------------------------------------------- save -- */

const saving = ref(false)
const saveError = ref('')
const savedAt = ref('')

const dirty = computed(() =>
  tab.value === 'flow' ? flowDirty.value : tab.value === 'modes' ? modesDirty.value : gearsetsDirty.value,
)

const saveLabel = computed(() =>
  tab.value === 'flow' ? 'Save flow' : tab.value === 'modes' ? 'Save modes' : 'Save gear sets',
)

const canSave = computed(() => {
  if (!isOwner.value || saving.value || !dirty.value) {
    return false
  }
  if (tab.value === 'modes') {
    return modeProblems.value.length === 0
  }
  if (tab.value === 'gearsets') {
    return gearsetProblems.value.length === 0
  }
  return true
})

async function save() {
  saving.value = true
  saveError.value = ''

  try {
    if (tab.value === 'flow') {
      await saveFlow()
    } else if (tab.value === 'modes') {
      await saveModes()
    } else {
      await saveGearsets()
    }
  } finally {
    saving.value = false
  }
}

async function saveFlow() {
  const { data, error } = await api.PATCH('/projects/{projectId}', {
    params: { path: { projectId: projectId.value } },
    body: { tree: trimTree(tree.value) as unknown as Record<string, never> },
  })
  if (error) {
    saveError.value = errorMessage(error, 'Could not save the flow')
    return
  }

  project.value = data
  // Save from what the server stored, so the next comparison is against the
  // document that actually exists rather than the one we sent.
  tree.value = normalizeTree(data.tree)
  storedTree.value = JSON.stringify(tree.value)
  markSaved()
}

async function saveModes() {
  const body = modes.value.map((mode) => ({
    name: mode.name.trim(),
    kind: mode.kind,
    // A boolean mode sends no values: true and false are the framework's.
    ...(mode.kind === 'cycle' ? { values: splitValues(mode.values) } : {}),
    ...(mode.description.trim() ? { description: mode.description.trim() } : {}),
    ...(mode.initialValue.trim() ? { initial_value: mode.initialValue.trim() } : {}),
    ...(mode.shortcut.trim() ? { shortcut: mode.shortcut.trim() } : {}),
    gearset_mappings: mappingsFor(mode),
  }))

  const { data, error } = await api.PUT('/projects/{projectId}/modes', {
    params: { path: { projectId: projectId.value } },
    body,
  })
  if (error) {
    saveError.value = errorMessage(error, 'Could not save the modes')
    return
  }

  modes.value = modeDraftsFrom(data)
  storedModes.value = JSON.stringify(modes.value)
  markSaved()
}

/**
 * Gear sets are individual resources, so this walks the list: sets removed
 * here are deleted, new ones are created, and the rest are written back.
 *
 * There is no transaction across resources to lean on, so a failure part-way
 * leaves what already succeeded saved. The list is put back together from what
 * did land plus what did not, which keeps the tab honest about what is still
 * only in the browser.
 */
async function saveGearsets() {
  for (const gearsetId of removedGearsetIds.value) {
    const { error, response } = await api.DELETE('/gearsets/{gearsetId}', {
      params: { path: { gearsetId } },
    })
    // A set someone else already deleted is gone either way, which is the
    // outcome this asked for.
    if (error && response?.status !== 404) {
      saveError.value = errorMessage(error, 'Could not remove a gear set')
      return
    }
  }
  removedGearsetIds.value = []

  const saved: GearsetDraft[] = []

  for (const gearset of gearsets.value) {
    const body = {
      name: gearset.name.trim(),
      slots: gearset.slots,
      ...(gearset.description.trim() ? { description: gearset.description.trim() } : {}),
    }

    const { data, error } = gearset.serverId
      ? await api.PATCH('/gearsets/{gearsetId}', {
          params: { path: { gearsetId: gearset.serverId } },
          body,
        })
      : await api.POST('/projects/{projectId}/gearsets', {
          params: { path: { projectId: projectId.value } },
          body,
        })

    if (error) {
      saveError.value = errorMessage(error, `Could not save ${body.name || 'the gear set'}`)
      gearsets.value = [...saved, ...gearsets.value.slice(saved.length)]
      storedGearsets.value = JSON.stringify(saved)
      return
    }

    saved.push(...gearsetDraftsFrom([data]))
  }

  gearsets.value = saved
  storedGearsets.value = JSON.stringify(saved)
  markSaved()
}

function markSaved() {
  savedAt.value = new Date().toLocaleTimeString()
}
</script>

<template>
  <section class="section">
    <div class="container">
      <p v-if="state === 'loading'" class="has-text-grey">Loading…</p>

      <div v-else-if="state === 'missing'" class="content">
        <h1 class="title is-4">No such project</h1>
        <p class="has-text-grey">It may have been deleted, or it may be private to someone else.</p>
        <NuxtLink class="button is-light" to="/account">Back to your account</NuxtLink>
      </div>

      <div v-else-if="state === 'error'" class="notification is-danger is-light" role="alert">
        {{ loadError }}
      </div>

      <div v-else-if="project">
        <div class="level mb-4">
          <div class="level-left">
            <div>
              <p class="is-size-7 has-text-grey mb-1">
                <NuxtLink :to="`/projects/${project.id}`">← {{ project.name }}</NuxtLink>
              </p>
              <h1 class="title is-4 mb-0">Editor</h1>
            </div>
          </div>

          <div class="level-right">
            <div class="is-flex is-align-items-center">
              <span v-if="dirty" class="tag is-warning is-light mr-3">Unsaved changes</span>
              <span v-else-if="savedAt" class="is-size-7 has-text-grey mr-3">
                Saved at {{ savedAt }}
              </span>

              <button
                class="button is-primary"
                :class="{ 'is-loading': saving }"
                :disabled="!canSave"
                @click="save"
              >
                {{ saveLabel }}
              </button>
            </div>
          </div>
        </div>

        <div v-if="!isOwner" class="notification is-warning is-light">
          This project belongs to someone else, so it is read-only here. Fork it to make it
          yours.
        </div>

        <div v-if="saveError" class="notification is-danger is-light" role="alert">
          {{ saveError }}
        </div>

        <div class="tabs is-boxed">
          <ul>
            <li v-for="entry in TABS" :key="entry.value" :class="{ 'is-active': tab === entry.value }">
              <a @click.prevent="tab = entry.value">{{ entry.label }}</a>
            </li>
          </ul>
        </div>

        <!-- ------------------------------------------------------- flow -- -->
        <div v-show="tab === 'flow'">
          <div class="card mb-4">
            <div class="card-content">
              <div class="field is-grouped is-align-items-flex-end">
                <div class="control">
                  <label class="label is-small" for="new-phase">Registration</label>
                  <div class="select is-small">
                    <select id="new-phase" v-model="newPhase">
                      <option v-for="phase in REGISTRATION_PHASES" :key="phase.value" :value="phase.value">
                        {{ phase.label }}
                      </option>
                    </select>
                  </div>
                </div>

                <div
                  v-if="newPhaseDescriptor && newPhaseDescriptor.keys !== 'none'"
                  class="control is-expanded"
                >
                  <label class="label is-small" for="new-key">
                    {{ newPhaseDescriptor.keyLabel }}
                    <span class="has-text-weight-normal has-text-grey">
                      {{
                        newPhaseDescriptor.keys === 'many'
                          ? '(comma separated, blank for the default)'
                          : ''
                      }}
                    </span>
                  </label>
                  <input
                    id="new-key"
                    v-model="newKey"
                    class="input is-small"
                    type="text"
                    :list="newPhaseDescriptor.suggestions ? 'phase-suggestions' : undefined"
                    :placeholder="newPhaseDescriptor.keys === 'many' ? 'e.g. Cure, Cure II' : 'e.g. warp'"
                    @keyup.enter="addRegistration"
                  >
                  <datalist v-if="newPhaseDescriptor.suggestions" id="phase-suggestions">
                    <option
                      v-for="value in newPhaseDescriptor.suggestions"
                      :key="value"
                      :value="value"
                    />
                  </datalist>
                </div>

                <div class="control">
                  <button class="button is-small is-primary is-light" @click="addRegistration">
                    Add registration
                  </button>
                </div>
              </div>
            </div>
          </div>

          <p v-if="tree.registrations.length === 0" class="has-text-grey">
            No registrations yet. Add one above: each is an event — idle, a midcast, a weapon
            skill — and the blocks under it decide what to wear for it.
          </p>

          <div
            v-for="(registration, index) in tree.registrations"
            :key="registration.id"
            class="card block-hat mb-4"
          >
            <div class="card-content">
              <div class="field is-grouped is-align-items-center mb-3">
                <div class="control">
                  <div class="select is-small">
                    <select
                      :value="registration.phase"
                      aria-label="Phase"
                      @change="
                        changeRegistrationPhase(
                          index,
                          ($event.target as HTMLSelectElement).value as RegistrationPhase,
                        )
                      "
                    >
                      <option v-for="phase in REGISTRATION_PHASES" :key="phase.value" :value="phase.value">
                        {{ phase.label }}
                      </option>
                    </select>
                  </div>
                </div>

                <div v-if="keyFieldFor(registration.phase)" class="control">
                  <input
                    class="input is-small"
                    type="text"
                    :list="
                      keyFieldFor(registration.phase)?.suggestions
                        ? 'phase-suggestions'
                        : undefined
                    "
                    :placeholder="keyFieldFor(registration.phase)?.keyLabel"
                    :aria-label="keyFieldFor(registration.phase)?.keyLabel"
                    :value="registration.keys.join(', ')"
                    @input="
                      setRegistrationKeys(
                        index,
                        registration.phase,
                        ($event.target as HTMLInputElement).value,
                      )
                    "
                  >
                </div>

                <div class="control is-expanded">
                  <input
                    class="input is-small"
                    type="text"
                    placeholder="Note (becomes a Lua comment)"
                    :value="registration.description ?? ''"
                    @input="
                      updateRegistration(index, {
                        description: ($event.target as HTMLInputElement).value || undefined,
                      })
                    "
                  >
                </div>

                <div class="control">
                  <button
                    class="button is-small is-light"
                    title="Remove this registration"
                    @click="removeRegistration(index)"
                  >
                    ✕
                  </button>
                </div>
              </div>

              <p class="is-size-7 has-text-grey mb-3">{{ describeRegistration(registration) }}</p>

              <GearExpressionBlock
                :model-value="registration.gear"
                :modes="modeOptions"
                :gearset-names="gearsetNames"
                @update:model-value="setRegistrationGear(index, $event)"
              />
            </div>
          </div>
        </div>

        <!-- ------------------------------------------------------ modes -- -->
        <div v-show="tab === 'modes'">
          <div v-if="modesError" class="notification is-danger is-light" role="alert">
            {{ modesError }}
          </div>

          <div v-if="modeProblems.length" class="notification is-danger is-light">
            <p v-for="problem in modeProblems" :key="problem">{{ problem }}</p>
          </div>

          <div class="card">
            <div class="card-content">
              <p v-if="modes.length === 0" class="has-text-grey mb-4">
                No modes yet. A mode is a value you cycle in game — an idle mode, a weapon skill
                mode — that the flow can branch on.
              </p>

              <ul v-else class="gearset-list">
                <li v-for="(mode, index) in modes" :key="mode.localId" class="gearset-item">
                  <div class="gearset-item-body">
                    <p class="has-text-weight-medium">{{ mode.name.trim() || 'Unnamed mode' }}</p>
                    <p class="is-size-7 has-text-grey">
                      <template v-if="mode.kind === 'boolean'">boolean · true, false</template>
                      <template v-else>
                        cycle · {{ splitValues(mode.values).join(', ') || 'no values' }}
                      </template>
                      <template v-if="mode.initialValue">· starts at {{ mode.initialValue }}</template>
                    </p>
                    <p v-if="mode.description" class="is-size-7 has-text-grey">
                      {{ mode.description }}
                    </p>
                  </div>

                  <div class="buttons are-small mb-0">
                    <button class="button is-light" @click="editingMode = mode.localId">Edit</button>
                    <button
                      class="button is-light"
                      :title="`Remove ${mode.name.trim() || 'this mode'}`"
                      @click="removeMode(index)"
                    >
                      ✕
                    </button>
                  </div>
                </li>
              </ul>

              <button class="button is-small is-primary is-light" @click="addMode">Add mode</button>
            </div>
          </div>

          <EditorDialog
            v-if="editingModeDraft"
            :title="editingModeDraft.name.trim() || 'New mode'"
            @close="editingMode = ''"
          >
            <div class="field">
              <label class="label is-small" for="mode-name">Name</label>
              <div class="control">
                <input
                  id="mode-name"
                  class="input is-small"
                  type="text"
                  placeholder="e.g. IdleMode"
                  :value="editingModeDraft.name"
                  @input="
                    updateMode(editingModeIndex, { name: ($event.target as HTMLInputElement).value })
                  "
                >
              </div>
              <p class="help">Blocks in the flow branch on this name.</p>
            </div>

            <div class="field">
              <label class="label is-small" for="mode-kind">Kind</label>
              <div class="control">
                <div class="select is-small is-fullwidth">
                  <select
                    id="mode-kind"
                    :value="editingModeDraft.kind"
                    @change="
                      changeModeKind(
                        editingModeIndex,
                        ($event.target as HTMLSelectElement).value as ModeKind,
                      )
                    "
                  >
                    <option value="boolean">Boolean — flipped between true and false</option>
                    <option value="cycle">Cycle — steps through values of its own</option>
                  </select>
                </div>
              </div>
              <p v-if="editingModeDraft.kind === 'boolean'" class="help">
                The framework toggles it, and conditions test it against true or false.
              </p>
            </div>

            <div v-if="editingModeDraft.kind === 'cycle'" class="field">
              <label class="label is-small" for="mode-values">Values</label>
              <div class="control">
                <input
                  id="mode-values"
                  class="input is-small"
                  type="text"
                  placeholder="Normal, DT, Refresh"
                  :value="editingModeDraft.values"
                  @input="setModeValues(editingModeIndex, ($event.target as HTMLInputElement).value)"
                >
              </div>
              <p class="help">Comma separated, in the order the mode cycles through them.</p>
            </div>

            <div class="field">
              <label class="label is-small" for="mode-initial">Starts at</label>
              <div class="control">
                <div class="select is-small is-fullwidth">
                  <select
                    id="mode-initial"
                    :value="editingModeDraft.initialValue"
                    @change="
                      updateMode(editingModeIndex, {
                        initialValue: ($event.target as HTMLSelectElement).value,
                      })
                    "
                  >
                    <option
                      v-for="value in startingValues(editingModeDraft)"
                      :key="value"
                      :value="value"
                    >
                      {{ value }}
                    </option>
                  </select>
                </div>
              </div>
            </div>

            <div class="field">
              <label class="label is-small" for="mode-shortcut">Shortcut</label>
              <div class="control">
                <input
                  id="mode-shortcut"
                  class="input is-small"
                  type="text"
                  placeholder="Optional, e.g. ^f1"
                  :value="editingModeDraft.shortcut"
                  @input="
                    updateMode(editingModeIndex, {
                      shortcut: ($event.target as HTMLInputElement).value,
                    })
                  "
                >
              </div>
              <p class="help">
                The key that toggles this mode in game, in Windower's spelling:
                <code>^f1</code> for ctrl+F1, <code>!p</code> for alt+P.
              </p>
            </div>

            <div class="field">
              <label class="label is-small">Gear per value</label>
              <div
                v-for="value in startingValues(editingModeDraft)"
                :key="value"
                class="field has-addons mb-1"
              >
                <p class="control">
                  <span class="button is-small is-static gear-slot-label">{{ value }}</span>
                </p>
                <p class="control is-expanded">
                  <input
                    class="input is-small"
                    type="text"
                    list="known-gearsets"
                    placeholder="Gear set name or path"
                    :aria-label="`Gear for ${value}`"
                    :value="editingModeDraft.gearsetMappings[value] ?? ''"
                    @input="
                      setModeMapping(
                        editingModeIndex,
                        value,
                        ($event.target as HTMLInputElement).value,
                      )
                    "
                  >
                </p>
              </div>
              <p class="help">
                Optional. A mode that carries its own gear can be switched on without repeating
                the mapping at every block that reads it.
              </p>
            </div>

            <div class="field">
              <label class="label is-small" for="mode-description">Description</label>
              <div class="control">
                <input
                  id="mode-description"
                  class="input is-small"
                  type="text"
                  placeholder="Optional"
                  :value="editingModeDraft.description"
                  @input="
                    updateMode(editingModeIndex, {
                      description: ($event.target as HTMLInputElement).value,
                    })
                  "
                >
              </div>
            </div>
          </EditorDialog>

          <!-- The gear sets a mapping can name, shared with the flow's blocks. -->
          <datalist id="known-gearsets">
            <option v-for="name in gearsetNames" :key="name" :value="name" />
          </datalist>
        </div>

        <!-- --------------------------------------------------- gearsets -- -->
        <div v-show="tab === 'gearsets'">
          <div v-if="gearsetsError" class="notification is-danger is-light" role="alert">
            {{ gearsetsError }}
          </div>

          <div v-if="gearsetProblems.length" class="notification is-danger is-light">
            <p v-for="problem in gearsetProblems" :key="problem">{{ problem }}</p>
          </div>

          <div class="card mb-3">
            <div class="card-content">
              <p v-if="gearsets.length === 0" class="has-text-grey mb-4">
                No gear sets yet. Name a set here and any block in the flow can reference it, so
                the same gear is written once.
              </p>

              <ul v-else class="gearset-list">
                <li v-for="(gearset, index) in gearsets" :key="gearset.localId" class="gearset-item">
                  <div class="gearset-item-body">
                    <p class="has-text-weight-medium">
                      {{ gearset.name.trim() || 'Unnamed gear set' }}
                    </p>
                    <p v-if="gearset.description" class="is-size-7 has-text-grey">
                      {{ gearset.description }}
                    </p>
                  </div>

                  <span class="tag is-light">
                    {{ slotCount(gearset) }} {{ slotCount(gearset) === 1 ? 'slot' : 'slots' }}
                  </span>

                  <div class="buttons are-small mb-0">
                    <button class="button is-light" @click="editingGearset = gearset.localId">
                      Edit
                    </button>
                    <button
                      class="button is-light"
                      :title="`Remove ${gearset.name.trim() || 'this gear set'}`"
                      @click="removeGearset(index)"
                    >
                      ✕
                    </button>
                  </div>
                </li>
              </ul>

              <button class="button is-small is-primary is-light" @click="addGearset">
                Add gear set
              </button>
            </div>
          </div>

          <EditorDialog
            v-if="editingDraft"
            :title="editingDraft.name.trim() || 'New gear set'"
            :slots="editingDraft.slots"
            @update:slots="updateGearset(editingIndex, { slots: $event })"
            @close="editingGearset = ''"
          >
            <template #fields>
              <div class="field">
                <label class="label is-small" for="gearset-name">Name</label>
                <div class="control">
                  <input
                    id="gearset-name"
                    class="input is-small"
                    type="text"
                    placeholder="e.g. cure"
                    :value="editingDraft.name"
                    @input="
                      updateGearset(editingIndex, { name: ($event.target as HTMLInputElement).value })
                    "
                  >
                </div>
                <p class="help">Blocks in the flow reference a set by this name.</p>
              </div>

              <div class="field">
                <label class="label is-small" for="gearset-description">Description</label>
                <div class="control">
                  <input
                    id="gearset-description"
                    class="input is-small"
                    type="text"
                    placeholder="Optional"
                    :value="editingDraft.description"
                    @input="
                      updateGearset(editingIndex, {
                        description: ($event.target as HTMLInputElement).value,
                      })
                    "
                  >
                </div>
              </div>
            </template>
          </EditorDialog>
        </div>
      </div>
    </div>
  </section>
</template>
