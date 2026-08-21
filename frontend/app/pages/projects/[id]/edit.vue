<script setup lang="ts">
import { errorMessage, type Mode, type NamedGearset, type Project } from '~/api/client'
import { generateLua } from '~/lib/codegen'
import {
  emptyTree,
  newId,
  normalizeGear,
  normalizeTree,
  trimGear,
  trimTree,
  type CompositionTree,
  type GearExpression,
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

type Tab = 'general' | 'flow' | 'modes' | 'gearsets'

const TABS: { value: Tab; label: string }[] = [
  { value: 'general', label: 'General' },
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
  () => project.value !== null && project.value.owner.id === auth.user?.id,
)

useHead(() => ({ title: project.value ? `Editing ${project.value.name}` : 'Editor' }))

/* -------------------------------------------------------------- general -- */

/**
 * What a project is, as opposed to what it does: its name, what it is about,
 * and who can see it. Held as a draft the same way the other tabs are, so the
 * page knows whether there is anything to save and can put back what was
 * stored if the save fails.
 *
 * Tags are typed as a list separated by commas — the same way a mode's values
 * are — because a handful of short labels is faster to type than it is to
 * click together one at a time.
 */
interface GeneralDraft {
  name: string
  description: string
  job: string
  tags: string
  visibility: 'private' | 'public'
}

/** The jobs a GearSwap file is usually written for, offered as suggestions. */
const JOBS = [
  'WAR', 'MNK', 'WHM', 'BLM', 'RDM', 'THF', 'PLD', 'DRK', 'BST', 'BRD', 'RNG',
  'SAM', 'NIN', 'DRG', 'SMN', 'BLU', 'COR', 'PUP', 'DNC', 'SCH', 'GEO', 'RUN',
]

/** What the API accepts, so the form stops where the server would. */
const MAX_NAME_LENGTH = 120
const MAX_TAGS = 10
const MAX_TAG_LENGTH = 32

const general = ref<GeneralDraft>(blankGeneral())
const storedGeneral = ref(JSON.stringify(blankGeneral()))
const generalDirty = computed(() => JSON.stringify(general.value) !== storedGeneral.value)

function blankGeneral(): GeneralDraft {
  return { name: '', description: '', job: '', tags: '', visibility: 'private' }
}

function generalDraftFrom(loaded: Project): GeneralDraft {
  return {
    name: loaded.name,
    description: loaded.description ?? '',
    job: loaded.job ?? '',
    tags: loaded.tags.join(', '),
    visibility: loaded.visibility,
  }
}

const generalTags = computed(() => splitValues(general.value.tags))

/** What the API would refuse, said before the round trip. */
const generalProblems = computed(() => {
  const problems: string[] = []
  const name = general.value.name.trim()

  if (name === '') {
    problems.push('A project needs a name.')
  }
  if (name.length > MAX_NAME_LENGTH) {
    problems.push(`A name is at most ${MAX_NAME_LENGTH} characters.`)
  }
  if (generalTags.value.length > MAX_TAGS) {
    problems.push(`A project carries at most ${MAX_TAGS} tags.`)
  }
  if (generalTags.value.some((tag) => tag.length > MAX_TAG_LENGTH)) {
    problems.push(`A tag is at most ${MAX_TAG_LENGTH} characters.`)
  }
  return problems
})

/* ----------------------------------------------------------------- flow -- */

const tree = ref<CompositionTree>(emptyTree())
/** The tree as it was last known to be stored, for change detection. */
const storedTree = ref(JSON.stringify(emptyTree()))
const flowDirty = computed(() => JSON.stringify(tree.value) !== storedTree.value)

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

/**
 * What the thing being edited looked like when its dialog opened.
 *
 * The dialogs edit the list as they are typed into, which is what makes them
 * feel like part of the page rather than a form. Dismissing one has to undo
 * that, so what was there is kept until the dialog is done with: put back on
 * a cancel, thrown away on a Done. A dialog opened on something that did not
 * exist a moment before has nothing to put back, and cancelling takes the
 * whole thing away again.
 */
const modeBeforeEdit = ref<ModeDraft | null>(null)
const modeIsNew = ref(false)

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
  modeBeforeEdit.value = null
  modeIsNew.value = true
  editingMode.value = draft.localId
}

function editMode(localId: string) {
  const mode = modes.value.find((entry) => entry.localId === localId)
  modeBeforeEdit.value = mode ? structuredClone(toRaw(mode)) : null
  modeIsNew.value = false
  editingMode.value = localId
}

/** Done: what is in the list is what was wanted. */
function keepModeEdits() {
  modeBeforeEdit.value = null
  modeIsNew.value = false
  editingMode.value = ''
}

/** Dismissed: the mode goes back to what it was, or away if it was new. */
function discardModeEdits() {
  const index = editingModeIndex.value
  const before = modeBeforeEdit.value

  if (index >= 0) {
    modes.value = modeIsNew.value
      ? modes.value.filter((_, i) => i !== index)
      : modes.value.map((mode, i) => (i === index && before ? before : mode))
  }
  keepModeEdits()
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
    // Nothing to put back once it is gone, so the dialog closes for good.
    keepModeEdits()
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
  /**
   * What the set is. A plain set is the slots wrapped in the node that means
   * "these slots", which is what the slot list edits; a set that carries its
   * own conditions or lays other sets over itself holds those instead, and is
   * edited as blocks.
   */
  gear?: GearExpression
}

/**
 * The slots a set is built on, when it has a base to speak of: a plain set is
 * its own base, and a stack is based on the set at the bottom of it. Anything
 * else — a set that starts with a condition or a mode switch — has no one slot
 * map to show, and the slot list says so rather than inventing one.
 */
function baseSlots(gear: GearExpression | undefined): SlotMap | null {
  if (!gear) {
    return {}
  }
  if (gear.kind === 'gearset') {
    return gear.slots
  }
  if (gear.kind === 'combine') {
    const first = gear.items[0]
    return first && first.kind === 'gearset' ? first.slots : null
  }
  return null
}

/** Writes new slots back into the set's base, leaving everything else alone. */
function withBaseSlots(gear: GearExpression | undefined, slots: SlotMap): GearExpression {
  if (!gear || gear.kind === 'gearset') {
    return { id: gear?.id ?? newId(), kind: 'gearset', description: gear?.description, slots }
  }
  if (gear.kind === 'combine') {
    const [first, ...rest] = gear.items
    if (first && first.kind === 'gearset') {
      return { ...gear, items: [{ ...first, slots }, ...rest] }
    }
  }
  return gear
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

/**
 * Which view of the set is open. A set is one document; the slot list edits
 * the gear it is built on and the canvas edits the whole of it, so they are
 * two ways of looking at the same thing rather than two things.
 */
const gearsetTab = ref<'slots' | 'gear'>('slots')

const editingBaseSlots = computed(() =>
  editingDraft.value ? baseSlots(editingDraft.value.gear) : {},
)

function setEditingBaseSlots(slots: SlotMap) {
  const draft = editingDraft.value
  if (!draft) {
    return
  }
  updateGearset(editingIndex.value, { gear: withBaseSlots(draft.gear, slots) })
}

/** The same keeping and putting back the modes dialog does; see modeBeforeEdit. */
const gearsetBeforeEdit = ref<GearsetDraft | null>(null)
const gearsetIsNew = ref(false)

function addGearset() {
  gearsetTab.value = 'slots'
  const draft: GearsetDraft = {
    localId: newId(),
    name: '',
    description: '',
    gear: { id: newId(), kind: 'gearset', slots: {} },
  }
  gearsets.value = [...gearsets.value, draft]
  gearsetBeforeEdit.value = null
  gearsetIsNew.value = true
  editingGearset.value = draft.localId
}

function editGearset(localId: string) {
  gearsetTab.value = 'slots'
  const gearset = gearsets.value.find((entry) => entry.localId === localId)
  gearsetBeforeEdit.value = gearset ? structuredClone(toRaw(gearset)) : null
  gearsetIsNew.value = false
  editingGearset.value = localId
}

/** Done: what is in the list is what was wanted. */
function keepGearsetEdits() {
  gearsetBeforeEdit.value = null
  gearsetIsNew.value = false
  editingGearset.value = ''
}

/** Dismissed: the set goes back to what it was, or away if it was new. */
function discardGearsetEdits() {
  const index = editingIndex.value
  const before = gearsetBeforeEdit.value

  if (index >= 0) {
    gearsets.value = gearsetIsNew.value
      ? gearsets.value.filter((_, i) => i !== index)
      : gearsets.value.map((gearset, i) => (i === index && before ? before : gearset))
  }
  keepGearsetEdits()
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
    // Nothing to put back once it is gone, so the dialog closes for good.
    keepGearsetEdits()
  }
  gearsets.value = gearsets.value.filter((_, i) => i !== index)
}

/** How a set reads in the list: what it fills, or that it decides for itself. */
function describeGearset(gearset: GearsetDraft): string {
  const slots = baseSlots(gearset.gear)
  if (slots === null) {
    return 'conditional'
  }

  const count = Object.keys(slots).length
  const filled = `${count} ${count === 1 ? 'slot' : 'slots'}`
  // A set with more to it than its base says so, since the count alone would
  // read as the whole of it.
  return gearset.gear && gearset.gear.kind !== 'gearset' ? `${filled} · conditional` : filled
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
  general.value = generalDraftFrom(data)
  storedGeneral.value = JSON.stringify(general.value)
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
    gear: normalizeGear(gearset.gear),
  }))
}

onMounted(load)

/* ----------------------------------------------------------------- save -- */

const saving = ref(false)
const saveError = ref('')
const savedAt = ref('')

const dirty = computed(() => {
  switch (tab.value) {
    case 'general':
      return generalDirty.value
    case 'modes':
      return modesDirty.value
    case 'gearsets':
      return gearsetsDirty.value
    default:
      return flowDirty.value
  }
})

const saveLabel = computed(() => {
  switch (tab.value) {
    case 'general':
      return 'Save details'
    case 'modes':
      return 'Save modes'
    case 'gearsets':
      return 'Save gear sets'
    default:
      return 'Save flow'
  }
})

const canSave = computed(() => {
  if (!isOwner.value || saving.value || !dirty.value) {
    return false
  }
  if (tab.value === 'general') {
    return generalProblems.value.length === 0
  }
  if (tab.value === 'modes') {
    return modeProblems.value.length === 0
  }
  if (tab.value === 'gearsets') {
    return gearsetProblems.value.length === 0
  }
  return true
})

/**
 * Saving happens in two steps: the author says what changed, and then it is
 * written.
 *
 * A save moves the project to its next version, and a version with a note on
 * it is worth more later than a number on its own — so the button opens the
 * dialog, and the dialog does the saving. Saying nothing is allowed: most
 * saves speak for themselves.
 */
const askingToSave = ref(false)
const changeReason = ref('')

/**
 * The generated file, from what is on screen rather than from what was last
 * saved: seeing what an edit does to the Lua is most of what a preview is for.
 */
const exporting = ref(false)

/**
 * The Lua beside the canvas, updating as the flow is drawn.
 *
 * The dialog answers "what would I be downloading"; the pane answers "what
 * does this block do", which is a question asked while dragging rather than
 * after. Both read the same generated file, from the drafts on screen rather
 * than from what the server last heard about.
 */
const previewing = ref(false)

const codegenModes = computed(() =>
  modes.value.map((mode) => ({
    name: mode.name.trim(),
    description: mode.description.trim() || undefined,
    kind: mode.kind,
    values: mode.kind === 'cycle' ? splitValues(mode.values) : [],
    initial_value: mode.initialValue.trim() || undefined,
    shortcut: mode.shortcut.trim() || undefined,
    gearset_mappings: mappingsFor(mode),
  })),
)

const codegenGearsets = computed(() =>
  gearsets.value.map((gearset) => ({
    name: gearset.name.trim(),
    description: gearset.description.trim() || undefined,
    gear: gearset.gear,
  })),
)

/**
 * How wide the preview is, in pixels, and the drag that changes it.
 *
 * A preview is read alongside the thing it describes, and how much room each
 * of them deserves depends on what is being worked on — a long registration
 * wants the canvas, a long generated file wants the pane. So the edge between
 * them is a handle: drag it, or move it with the arrow keys when it has focus.
 *
 * The width lasts as long as the page does. The canvas takes whatever is left
 * and resizes itself, since Blockly watches its host for exactly this.
 */
/**
 * Where the split was left, so it is where it was the next time. It is a
 * preference about this screen rather than anything to do with the project, so
 * it lives in the browser and travels with neither.
 */
const PREVIEW_WIDTH_KEY = 'gsl.lua_preview_width'
const PREVIEW_DEFAULT_WIDTH = 416
const PREVIEW_MIN_WIDTH = 288
/** What the canvas keeps for itself, however far the handle is dragged. */
const CANVAS_MIN_WIDTH = 384
/** How far one press of an arrow key moves the edge. */
const PREVIEW_KEY_STEP = 32

const previewWidth = ref(PREVIEW_DEFAULT_WIDTH)
const splitRow = useTemplateRef<HTMLElement>('splitRow')
const resizing = ref(false)

let dragStartX = 0
let dragStartWidth = 0

function widthWithin(wanted: number): number {
  const row = splitRow.value
  if (!row) {
    return Math.max(wanted, PREVIEW_MIN_WIDTH)
  }

  // What the handle and the gaps either side of it take is measured rather
  // than assumed, so the canvas keeps the width it is promised whatever the
  // stylesheet says those are. The handle and the gap are measured directly
  // rather than by subtracting the two panes, which would read whatever width
  // the layout happens to be showing mid-change.
  const handle = row.querySelector<HTMLElement>('.flow-split-handle')
  const gap = Number.parseFloat(getComputedStyle(row).columnGap) || 0
  const gutter = (handle?.offsetWidth ?? 0) + gap * 2

  const most = Math.max(PREVIEW_MIN_WIDTH, row.clientWidth - CANVAS_MIN_WIDTH - gutter)
  return Math.min(Math.max(wanted, PREVIEW_MIN_WIDTH), most)
}

function startResize(event: PointerEvent) {
  resizing.value = true
  dragStartX = event.clientX
  dragStartWidth = previewWidth.value
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
}

function resize(event: PointerEvent) {
  if (!resizing.value) {
    return
  }
  // The handle is to the left of the pane, so dragging left widens it.
  previewWidth.value = widthWithin(dragStartWidth - (event.clientX - dragStartX))
}

function endResize(event: PointerEvent) {
  resizing.value = false
  ;(event.currentTarget as HTMLElement).releasePointerCapture(event.pointerId)
  rememberPreviewWidth()
}

function nudgePreview(by: number) {
  previewWidth.value = widthWithin(previewWidth.value + by)
  rememberPreviewWidth()
}

function rememberPreviewWidth() {
  if (import.meta.client) {
    localStorage.setItem(PREVIEW_WIDTH_KEY, String(previewWidth.value))
  }
}

onMounted(() => {
  const stored = Number(localStorage.getItem(PREVIEW_WIDTH_KEY))
  if (Number.isFinite(stored) && stored > 0) {
    // Only the floor is applied here: the pane is not on screen yet, so there
    // is nothing to measure the ceiling against.
    previewWidth.value = Math.max(PREVIEW_MIN_WIDTH, stored)
  }
})

// A window narrower than the one the width was saved from cannot honour it,
// so the split is brought back inside the room there is when the pane opens.
watch(previewing, async (open) => {
  if (!open) {
    return
  }
  await nextTick()
  previewWidth.value = widthWithin(previewWidth.value)
})

const preview = computed(() => {
  if (!project.value) {
    return ''
  }
  return generateLua({
    project: {
      name: project.value.name,
      description: project.value.description,
      job: project.value.job,
      version: project.value.version,
      framework: project.value.framework,
    },
    tree: trimTree(tree.value),
    modes: codegenModes.value,
    gearsets: codegenGearsets.value,
  })
})

/** What the API accepts, so the box stops where the server would. */
const MAX_CHANGE_REASON = 500

function askToSave() {
  if (!canSave.value) {
    return
  }
  changeReason.value = ''
  askingToSave.value = true
}

async function save() {
  askingToSave.value = false
  saving.value = true
  saveError.value = ''

  try {
    const written =
      tab.value === 'general'
        ? await saveGeneral()
        : tab.value === 'flow'
          ? await saveFlow()
          : tab.value === 'modes'
            ? await saveModes()
            : await saveGearsets()

    // The version is recorded once everything the save touched has landed:
    // a save is one thing that happened, whichever tab it was made from, and
    // a version that counted a failed write would be a lie about the project.
    if (written) {
      await recordVersion()
    }
  } finally {
    saving.value = false
  }
}

/** Moves the project to its next version, with what the author said about it. */
async function recordVersion() {
  const note = changeReason.value.trim()
  const { data, error } = await api.POST('/projects/{projectId}/versions', {
    params: { path: { projectId: projectId.value } },
    body: note ? { reason: note } : {},
  })
  if (error || !data) {
    // What was being edited is saved; only the note about it is not, which is
    // worth saying rather than leaving the page looking as if nothing landed.
    saveError.value = errorMessage(error, 'Saved, but the version was not recorded')
    return
  }

  if (project.value) {
    project.value = { ...project.value, version: data.version }
  }
}

/**
 * Writes the project's details. Everything on the tab goes at once, including
 * the fields nobody touched: they are what the form is showing, so sending
 * them says what the project is rather than what changed about it.
 */
async function saveGeneral(): Promise<boolean> {
  const draft = general.value
  const { data, error } = await api.PATCH('/projects/{projectId}', {
    params: { path: { projectId: projectId.value } },
    body: {
      name: draft.name.trim(),
      description: draft.description.trim(),
      job: draft.job.trim().toUpperCase(),
      tags: generalTags.value,
      visibility: draft.visibility,
    },
  })
  if (error) {
    saveError.value = errorMessage(error, 'Could not save the details')
    return false
  }

  project.value = data
  // From what the server stored, so the next comparison is against the project
  // that exists rather than the form that was sent.
  general.value = generalDraftFrom(data)
  storedGeneral.value = JSON.stringify(general.value)
  markSaved()
  return true
}

async function saveFlow(): Promise<boolean> {
  const { data, error } = await api.PATCH('/projects/{projectId}', {
    params: { path: { projectId: projectId.value } },
    body: { tree: trimTree(tree.value) as unknown as Record<string, never> },
  })
  if (error) {
    saveError.value = errorMessage(error, 'Could not save the flow')
    return false
  }

  project.value = data
  // Save from what the server stored, so the next comparison is against the
  // document that actually exists rather than the one we sent.
  tree.value = normalizeTree(data.tree)
  storedTree.value = JSON.stringify(tree.value)
  markSaved()
  return true
}

async function saveModes(): Promise<boolean> {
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
    return false
  }

  modes.value = modeDraftsFrom(data)
  storedModes.value = JSON.stringify(modes.value)
  markSaved()
  return true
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
async function saveGearsets(): Promise<boolean> {
  for (const gearsetId of removedGearsetIds.value) {
    const { error, response } = await api.DELETE('/gearsets/{gearsetId}', {
      params: { path: { gearsetId } },
    })
    // A set someone else already deleted is gone either way, which is the
    // outcome this asked for.
    if (error && response?.status !== 404) {
      saveError.value = errorMessage(error, 'Could not remove a gear set')
      return false
    }
  }
  removedGearsetIds.value = []

  const saved: GearsetDraft[] = []

  for (const gearset of gearsets.value) {
    const body = {
      name: gearset.name.trim(),
      gear: (trimGear(gearset.gear) ?? { id: newId(), kind: 'gearset', slots: {} }) as unknown as
        Record<string, never>,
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
      return false
    }

    saved.push(...gearsetDraftsFrom([data]))
  }

  gearsets.value = saved
  storedGearsets.value = JSON.stringify(saved)
  markSaved()
  return true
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

              <button class="button is-light mr-3" title="See this project as a GearSwap file" @click="exporting = true">
                Export Lua
              </button>

              <button
                class="button is-primary"
                :class="{ 'is-loading': saving }"
                :disabled="!canSave"
                @click="askToSave"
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

        <div class="is-flex is-align-items-flex-end is-justify-content-space-between">
          <div class="tabs is-boxed mb-0 is-flex-grow-1">
            <ul>
              <li v-for="entry in TABS" :key="entry.value" :class="{ 'is-active': tab === entry.value }">
                <a @click.prevent="tab = entry.value">{{ entry.label }}</a>
              </li>
            </ul>
          </div>

          <button
            v-if="tab === 'flow'"
            class="button is-small is-light mb-3 ml-3"
            :aria-pressed="previewing"
            @click="previewing = !previewing"
          >
            {{ previewing ? 'Hide Lua' : 'Show Lua' }}
          </button>
        </div>

        <!-- ---------------------------------------------------- general -- -->
        <div v-show="tab === 'general'">
          <div v-if="generalProblems.length" class="notification is-danger is-light">
            <p v-for="problem in generalProblems" :key="problem">{{ problem }}</p>
          </div>

          <div class="card">
            <div class="card-content">
              <div class="field">
                <label class="label is-small" for="project-name">Name</label>
                <div class="control">
                  <input
                    id="project-name"
                    v-model="general.name"
                    class="input"
                    type="text"
                    :maxlength="MAX_NAME_LENGTH"
                    :disabled="!isOwner"
                  >
                </div>
              </div>

              <div class="field">
                <label class="label is-small" for="project-description">Description</label>
                <div class="control">
                  <input
                    id="project-description"
                    v-model="general.description"
                    class="input"
                    type="text"
                    placeholder="Optional"
                    :disabled="!isOwner"
                  >
                </div>
              </div>

              <div class="field">
                <label class="label is-small" for="project-tags">Tags</label>
                <div class="control">
                  <input
                    id="project-tags"
                    v-model="general.tags"
                    class="input"
                    type="text"
                    placeholder="endgame, cure, low buffer"
                    :disabled="!isOwner"
                  >
                </div>
                <p class="help">
                  What this is about, for people looking for it. Separated by commas; up to
                  {{ MAX_TAGS }}.
                </p>
                <div v-if="generalTags.length" class="tags mt-2">
                  <span v-for="tag in generalTags" :key="tag" class="tag is-light">{{ tag }}</span>
                </div>
              </div>

              <div class="field is-grouped">
                <div class="control">
                  <label class="label is-small" for="project-job">Job</label>
                  <input
                    id="project-job"
                    v-model="general.job"
                    class="input"
                    type="text"
                    list="known-jobs"
                    placeholder="Optional"
                    maxlength="8"
                    :disabled="!isOwner"
                  >
                  <datalist id="known-jobs">
                    <option v-for="entry in JOBS" :key="entry" :value="entry" />
                  </datalist>
                </div>

                <div class="control">
                  <label class="label is-small" for="project-visibility">Visibility</label>
                  <div class="select">
                    <select id="project-visibility" v-model="general.visibility" :disabled="!isOwner">
                      <option value="private">Private — only you can see it</option>
                      <option value="public">Public — anyone can read and fork it</option>
                    </select>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- ------------------------------------------------------- flow -- -->
        <div v-show="tab === 'flow'" class="flow-tab">
          <div ref="splitRow" class="flow-with-preview" :class="{ 'is-resizing': resizing }">
            <div class="flow-with-preview-canvas">
              <FlowCanvas
                :model-value="tree"
                :readonly="!isOwner"
                @update:model-value="tree = $event as CompositionTree"
              />
            </div>

            <div
              v-if="previewing"
              class="flow-split-handle"
              role="separator"
              aria-orientation="vertical"
              aria-label="Resize the Lua preview"
              tabindex="0"
              @pointerdown.prevent="startResize"
              @pointermove="resize"
              @pointerup="endResize"
              @pointercancel="endResize"
              @keydown.left.prevent="nudgePreview(PREVIEW_KEY_STEP)"
              @keydown.right.prevent="nudgePreview(-PREVIEW_KEY_STEP)"
            />

            <aside
              v-if="previewing"
              class="flow-preview"
              :style="{ flexBasis: `${previewWidth}px`, maxWidth: `${previewWidth}px` }"
            >
              <p class="is-size-7 has-text-grey mb-2">
                Lua, as the flow stands. Unsaved edits included.
              </p>
              <pre class="lua-export"><code>{{ preview }}</code></pre>
            </aside>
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
                    <button class="button is-light" @click="editMode(mode.localId)">Edit</button>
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
            @done="keepModeEdits"
            @cancel="discardModeEdits"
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
                    {{ describeGearset(gearset) }}
                  </span>

                  <div class="buttons are-small mb-0">
                    <button class="button is-light" @click="editGearset(gearset.localId)">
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
            roomy
            @done="keepGearsetEdits"
            @cancel="discardGearsetEdits"
          >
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

            <!--
              What the set is, in two views of the one document: the slot list
              for the gear it is built on, and the canvas for the conditions
              and overlays it carries. The dialog takes plain content, so both
              are placed here rather than being something it knows about.
            -->
            <!--
              A toggle rather than another row of tabs: the slot editor has
              tabs of its own for how to type a set in, and two rows of them
              both starting with "Slots" reads as one thing twice.
            -->
            <div class="tabs is-toggle is-small is-centered mb-4">
              <ul>
                <li :class="{ 'is-active': gearsetTab === 'slots' }">
                  <a @click.prevent="gearsetTab = 'slots'">Slots</a>
                </li>
                <li :class="{ 'is-active': gearsetTab === 'gear' }">
                  <a @click.prevent="gearsetTab = 'gear'">Conditions and overlays</a>
                </li>
              </ul>
            </div>

            <div v-show="gearsetTab === 'slots'">
              <GearSlotEditor
                v-if="editingBaseSlots !== null"
                :model-value="editingBaseSlots"
                @update:model-value="setEditingBaseSlots($event)"
              />
              <p v-else class="has-text-grey">
                This set decides its own gear on the other tab, so there is no one slot list to
                show. A set built on a base has its slots here.
              </p>
            </div>

            <div v-show="gearsetTab === 'gear'" class="gearset-canvas">
              <FlowCanvas
                kind="gear"
                :model-value="editingDraft.gear"
                @update:model-value="updateGearset(editingIndex, { gear: $event as GearExpression })"
              />
            </div>
          </EditorDialog>
        </div>

        <LuaExport
          v-if="exporting"
          :project="project"
          :tree="tree"
          :modes="codegenModes"
          :gearsets="codegenGearsets"
          @close="exporting = false"
        />

        <EditorDialog
          v-if="askingToSave"
          :title="`Save ${project.name}`"
          confirm-label="Save"
          @done="save"
          @cancel="askingToSave = false"
        >
          <p class="is-size-7 has-text-grey mb-3">
            This becomes version {{ project.version + 1 }}. A note here is what the history will
            say about it later; a save that speaks for itself needs none.
          </p>

          <div class="field">
            <label class="label is-small" for="change-reason">What changed</label>
            <div class="control">
              <textarea
                id="change-reason"
                v-model="changeReason"
                class="textarea is-small"
                rows="3"
                :maxlength="MAX_CHANGE_REASON"
                placeholder="Optional"
              />
            </div>
          </div>
        </EditorDialog>
      </div>
    </div>
  </section>
</template>
