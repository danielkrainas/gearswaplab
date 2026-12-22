<script setup lang="ts">
import { getCurrentWindow } from '@tauri-apps/api/window'

import {
  backend,
  errorCode,
  errorMessage,
  JOBS,
  LIMITS,
  splitList,
  type Mode,
  type NamedGearset,
  type Project,
  type ProjectDocument,
} from '~/lib/backend'
import { generateLua } from '~/lib/codegen'
import { addBelow, type GearTarget, type RecipePiece, type RecipePlan } from '~/lib/recipe'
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
 * The project editor: the composition tree, the project's modes, its gear
 * sets, and the project's own details, as four tabs over one project.
 *
 * Everything is edited as a draft and saved together. On the web each tab was
 * a separate resource and saved on its own; here they live in one local file,
 * so one save writes all of them in a single transaction and records one
 * version for it. Ctrl+S saves from anywhere on the page.
 */
const route = useRoute()
const router = useRouter()
const app = useAppStore()

const projectId = computed(() => String(route.params.id))

type Tab = 'flow' | 'gearsets' | 'modes' | 'general'

const TABS: { value: Tab; label: string; icon: string }[] = [
  { value: 'flow', label: 'Flow', icon: 'flow' },
  { value: 'gearsets', label: 'Gear sets', icon: 'layers' },
  { value: 'modes', label: 'Modes', icon: 'toggle' },
  { value: 'general', label: 'Details', icon: 'sliders' },
]

const tab = ref<Tab>(TABS.some((entry) => entry.value === route.query.tab) ? (route.query.tab as Tab) : 'flow')

watch(tab, (value) => {
  router.replace({ query: { ...route.query, tab: value } })
})

const state = ref<'loading' | 'ok' | 'missing' | 'error'>('loading')
const loadError = ref('')
const project = ref<Project | null>(null)

useHead(() => ({ title: project.value ? project.value.name : 'Editor' }))

/* -------------------------------------------------------------- general -- */

/**
 * What a project is, as opposed to what it does. Tags are typed as a list
 * separated by commas — the same way a mode's values are — because a handful
 * of short labels is faster to type than to click together.
 */
interface GeneralDraft {
  name: string
  description: string
  job: string
  tags: string
  luaFileName: string
}

const general = ref<GeneralDraft>(blankGeneral())
const storedGeneral = ref(JSON.stringify(blankGeneral()))
const generalDirty = computed(() => JSON.stringify(general.value) !== storedGeneral.value)

function blankGeneral(): GeneralDraft {
  return { name: '', description: '', job: '', tags: '', luaFileName: '' }
}

function generalDraftFrom(loaded: Project): GeneralDraft {
  return {
    name: loaded.name,
    description: loaded.description ?? '',
    job: loaded.job ?? '',
    tags: loaded.tags.join(', '),
    luaFileName: loaded.lua_file_name ?? '',
  }
}

const generalTags = computed(() => splitList(general.value.tags))

const generalProblems = computed(() => {
  const problems: string[] = []
  const name = general.value.name.trim()

  if (name === '') {
    problems.push('A project needs a name.')
  }
  if (name.length > LIMITS.name) {
    problems.push(`A name is at most ${LIMITS.name} characters.`)
  }
  if (generalTags.value.length > LIMITS.tags) {
    problems.push(`A project carries at most ${LIMITS.tags} tags.`)
  }
  if (generalTags.value.some((tag) => tag.length > LIMITS.tag)) {
    problems.push(`A tag is at most ${LIMITS.tag} characters.`)
  }
  if (/[/\\:*?"<>|]/.test(general.value.luaFileName)) {
    problems.push('A file name cannot contain / \\ : * ? " < > or |.')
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
 * The two kinds are different things at runtime, not two spellings of one.
 * A boolean mode is flipped between true and false and carries no values of
 * its own; a cycle steps through the values given here, in order.
 */
type ModeKind = 'boolean' | 'cycle'

/** What a boolean mode can start at. */
const BOOLEAN_VALUES = ['true', 'false']

/**
 * Modes carry a local id: the list is edited as a whole and written back as a
 * whole, so rows need an identity of their own while they are being edited.
 */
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

/** The mode open in the editing dialog, by local id; empty when none is. */
const editingMode = ref('')
const editingModeIndex = computed(() => modes.value.findIndex((mode) => mode.localId === editingMode.value))
const editingModeDraft = computed(() => modes.value[editingModeIndex.value])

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

    if (mode.kind === 'cycle' && splitList(mode.values).length === 0) {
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
  return mode.kind === 'boolean' ? BOOLEAN_VALUES : splitList(mode.values)
}

/**
 * The gear the mode wears: only values the mode can actually hold, and only
 * the ones that name a set. Editing a mode's values can leave mappings behind,
 * and gear for a value that no longer exists is gear that never gets worn.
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

  const available = splitList(values)
  const initialValue = available.includes(mode.initialValue) ? mode.initialValue : (available[0] ?? '')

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

  const available = kind === 'boolean' ? BOOLEAN_VALUES : splitList(mode.values)
  const initialValue = available.includes(mode.initialValue) ? mode.initialValue : (available[0] ?? '')

  updateMode(index, { kind, initialValue })
}

function removeMode(index: number) {
  if (modes.value[index]?.localId === editingMode.value) {
    keepModeEdits()
  }
  modes.value = modes.value.filter((_, i) => i !== index)
}

function moveMode(index: number, by: number) {
  const target = index + by
  if (target < 0 || target >= modes.value.length) {
    return
  }
  const next = [...modes.value]
  ;[next[index], next[target]] = [next[target]!, next[index]!]
  modes.value = next
}

function modeDraftsFrom(loaded: Mode[]): ModeDraft[] {
  return loaded.map((mode) => {
    const values = mode.values ?? []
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
  /** Present once the set has been saved, so it keeps its identity. */
  storedId?: string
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
const gearsetsDirty = computed(() => JSON.stringify(gearsets.value) !== storedGearsets.value)

const gearsetFilter = ref('')
const visibleGearsets = computed(() => {
  const needle = gearsetFilter.value.trim().toLowerCase()
  return gearsets.value
    .map((gearset, index) => ({ gearset, index }))
    .filter(({ gearset }) => !needle || gearset.name.toLowerCase().includes(needle) || gearset.description.toLowerCase().includes(needle))
})

/** The set open in the editing dialog, by local id; empty when none is. */
const editingGearset = ref('')
const editingIndex = computed(() => gearsets.value.findIndex((gearset) => gearset.localId === editingGearset.value))
const editingDraft = computed(() => gearsets.value[editingIndex.value])

const gearsetNames = computed(() => gearsets.value.map((gearset) => gearset.name.trim()).filter((name) => name !== ''))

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

const editingBaseSlots = computed(() => (editingDraft.value ? baseSlots(editingDraft.value.gear) : {}))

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

function keepGearsetEdits() {
  gearsetBeforeEdit.value = null
  gearsetIsNew.value = false
  editingGearset.value = ''
}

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
  gearsets.value = gearsets.value.map((gearset, i) => (i === index ? { ...gearset, ...patch } : gearset))
}

function removeGearset(index: number) {
  if (gearsets.value[index]?.localId === editingGearset.value) {
    keepGearsetEdits()
  }
  gearsets.value = gearsets.value.filter((_, i) => i !== index)
}

/** A copy beside the original, for the "same set but…" that most sets are. */
function copyGearset(index: number) {
  const source = gearsets.value[index]
  if (!source) {
    return
  }
  const taken = new Set(gearsetNames.value.map((name) => name.toLowerCase()))
  let name = `${source.name.trim() || 'set'}_copy`
  for (let n = 2; taken.has(name.toLowerCase()); n++) {
    name = `${source.name.trim() || 'set'}_copy${n}`
  }
  const copy: GearsetDraft = {
    localId: newId(),
    name,
    description: source.description,
    gear: source.gear ? structuredClone(toRaw(source.gear)) : undefined,
  }
  gearsets.value = [...gearsets.value.slice(0, index + 1), copy, ...gearsets.value.slice(index + 1)]
}

/** How a set reads in the list: what it fills, or that it decides for itself. */
function describeGearset(gearset: GearsetDraft): string {
  const slots = baseSlots(gearset.gear)
  if (slots === null) {
    return 'conditional'
  }

  const count = Object.keys(slots).length
  const filled = `${count} ${count === 1 ? 'slot' : 'slots'}`
  return gearset.gear && gearset.gear.kind !== 'gearset' ? `${filled} · conditional` : filled
}

function gearsetDraftsFrom(loaded: NamedGearset[]): GearsetDraft[] {
  return loaded.map((gearset) => ({
    localId: gearset.id,
    storedId: gearset.id,
    name: gearset.name,
    description: gearset.description ?? '',
    gear: normalizeGear(gearset.gear),
  }))
}

/* ----------------------------------------------------------------- load -- */

function adopt(doc: ProjectDocument) {
  project.value = doc.project
  general.value = generalDraftFrom(doc.project)
  storedGeneral.value = JSON.stringify(general.value)
  tree.value = normalizeTree(doc.project.tree)
  storedTree.value = JSON.stringify(tree.value)
  modes.value = modeDraftsFrom(doc.modes)
  storedModes.value = JSON.stringify(modes.value)
  gearsets.value = gearsetDraftsFrom(doc.gearsets)
  storedGearsets.value = JSON.stringify(gearsets.value)
}

async function load() {
  state.value = 'loading'
  loadError.value = ''
  try {
    adopt(await backend.getProject(projectId.value))
    state.value = 'ok'
  } catch (error) {
    state.value = errorCode(error) === 'not_found' ? 'missing' : 'error'
    loadError.value = errorMessage(error, 'Could not load the project')
  }
}

onMounted(load)
watch(projectId, load)

/* ----------------------------------------------------------------- save -- */

const saving = ref(false)
const saveError = ref('')
const saveConflict = ref(false)
const savedAt = ref('')

const dirtyTabs = computed<Record<Tab, boolean>>(() => ({
  general: generalDirty.value,
  flow: flowDirty.value,
  modes: modesDirty.value,
  gearsets: gearsetsDirty.value,
}))

const problemsByTab = computed<Record<Tab, string[]>>(() => ({
  general: generalProblems.value,
  flow: [],
  modes: modeProblems.value,
  gearsets: gearsetProblems.value,
}))

const dirty = computed(() => Object.values(dirtyTabs.value).some(Boolean))
const problemCount = computed(() => Object.values(problemsByTab.value).reduce((n, list) => n + list.length, 0))

watch(dirty, (value) => (app.unsavedWork = value), { immediate: true })
onUnmounted(() => (app.unsavedWork = false))

/* ------------------------------------------------- changed by an agent -- */

/*
 * An agent can save this project while it is open here. With nothing unsaved
 * the page simply catches up; with work in progress it says so and leaves
 * the choice to the user, since saving now would be refused as a conflict.
 * The agent is told the same from the other side (see mcp_set_editing).
 */
const externalChange = ref<{ by: string; version: number } | null>(null)

watch(
  () => (dirty.value && project.value ? project.value.id : null),
  (id) => backend.setEditing(id).catch(() => {}),
  { immediate: true },
)
onUnmounted(() => backend.setEditing(null).catch(() => {}))

watch(
  () => app.projectChange,
  async (change) => {
    if (!change || !project.value || change.project_id !== project.value.id || change.version <= project.value.version) {
      return
    }
    if (dirty.value) {
      externalChange.value = { by: change.by ?? 'Someone', version: change.version }
      return
    }
    try {
      adopt(await backend.getProject(project.value.id))
    } catch {
      // The next save says what is wrong, if anything is.
    }
  },
)

async function takeTheirs() {
  externalChange.value = null
  await load()
}

const canSave = computed(() => dirty.value && !saving.value && problemCount.value === 0)

/**
 * Saving happens in two steps: the author says what changed, and then it is
 * written. A save moves the project to its next version, and a version with a
 * note on it is worth more later than a number on its own. Saying nothing is
 * allowed: most saves speak for themselves.
 */
const askingToSave = ref(false)
const changeReason = ref('')
const reasonInput = useTemplateRef<HTMLTextAreaElement>('reasonInput')

function askToSave() {
  if (!canSave.value) {
    if (problemCount.value > 0) {
      const first = TABS.find((entry) => problemsByTab.value[entry.value].length > 0)
      if (first) tab.value = first.value
    }
    return
  }
  changeReason.value = ''
  askingToSave.value = true
  nextTick(() => reasonInput.value?.focus())
}

const codegenModes = computed(() =>
  modes.value.map((mode) => ({
    name: mode.name.trim(),
    description: mode.description.trim() || undefined,
    kind: mode.kind,
    values: mode.kind === 'cycle' ? splitList(mode.values) : [],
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

async function save() {
  if (!project.value) {
    return
  }
  askingToSave.value = false
  saving.value = true
  saveError.value = ''
  saveConflict.value = false

  const draft = general.value
  const note = changeReason.value.trim()

  try {
    const doc = await backend.saveProject(project.value.id, {
      base_version: project.value.version,
      name: draft.name.trim(),
      description: draft.description.trim() || undefined,
      job: draft.job.trim().toUpperCase() || undefined,
      tags: generalTags.value,
      lua_file_name: draft.luaFileName.trim() || undefined,
      tree: trimTree(tree.value),
      modes: codegenModes.value.map((mode) => ({
        ...mode,
        // A boolean mode sends no values: true and false are the framework's.
        values: mode.kind === 'cycle' ? mode.values : [],
      })),
      gearsets: gearsets.value.map((gearset) => ({
        ...(gearset.storedId ? { id: gearset.storedId } : {}),
        name: gearset.name.trim(),
        description: gearset.description.trim() || undefined,
        gear: trimGear(gearset.gear) ?? { id: newId(), kind: 'gearset', slots: {} },
      })),
      ...(note ? { reason: note } : {}),
    })
    // From what was stored, so the next comparison is against the project
    // that exists rather than the drafts that were sent.
    adopt(doc)
    savedAt.value = new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
    app.refreshProjects()
  } catch (error) {
    saveConflict.value = errorCode(error) === 'conflict'
    saveError.value = errorMessage(error, 'Could not save the project')
  } finally {
    saving.value = false
  }
}

/* -------------------------------------------------------------- recipes -- */

/** The flow canvas, for putting recipe blocks where they can be seen. */
const flowCanvas = ref<{
  addFlow: (tree: CompositionTree) => boolean
  dropGear: (gear: GearExpression) => boolean
} | null>(null)

const pickingRecipe = ref(false)
/** Part of the flow someone asked to save as a recipe. */
const savingPiece = ref<RecipePiece | null>(null)

const recipeContext = computed(() => ({ gearsets: codegenGearsets.value, modes: codegenModes.value }))

/**
 * Adds a recipe to the drafts, like any other edit: nothing is stored until
 * the project is saved, and leaving without saving leaves it out.
 */
function applyRecipe(plan: RecipePlan, target: GearTarget) {
  pickingRecipe.value = false

  if (plan.newGearsets.length) {
    gearsets.value = [
      ...gearsets.value,
      ...plan.newGearsets.map((set) => ({
        localId: newId(),
        name: set.name,
        description: set.description ?? '',
        gear: normalizeGear(set.gear),
      })),
    ]
  }
  if (plan.newModes.length) {
    modes.value = [
      ...modes.value,
      ...modeDraftsFrom(
        plan.newModes.map((mode) => ({
          id: newId(),
          name: mode.name,
          description: mode.description ?? null,
          kind: mode.kind,
          values: mode.values ?? [],
          initial_value: mode.initial_value ?? null,
          shortcut: mode.shortcut ?? null,
          gearset_mappings: mode.gearset_mappings ?? {},
        })),
      ),
    ]
  }

  const brought = [...plan.newGearsets.map((set) => set.name), ...plan.newModes.map((mode) => mode.name)]
  let where = 'to the flow'

  if (plan.tree) {
    const added = plan.tree
    tab.value = 'flow'
    // Once the flow tab is drawn, so the canvas can measure what is on it.
    nextTick(() =>
      requestAnimationFrame(() => {
        if (!flowCanvas.value?.addFlow(added)) {
          tree.value = addBelow(tree.value, added)
        }
      }),
    )
  } else if (plan.gear && target.as === 'gearset') {
    gearsets.value = [
      ...gearsets.value,
      { localId: newId(), name: target.name, description: plan.recipe.description?.trim() ?? '', gear: plan.gear },
    ]
    tab.value = 'gearsets'
    where = `as the gear set ${target.name}`
  } else if (plan.gear) {
    const gear = plan.gear
    tab.value = 'flow'
    where = 'to the canvas — plug it into a socket'
    nextTick(() => requestAnimationFrame(() => flowCanvas.value?.dropGear(gear)))
  }

  app.toast(
    `Added ${plan.recipe.name} ${where}.` +
      (brought.length ? ` It brought ${brought.join(', ')}.` : '') +
      ' Save to keep it.',
    'success',
    6000,
  )
}

/* --------------------------------------------------------------- export -- */

const exporting = ref(false)

function exported(path: string) {
  if (project.value) {
    project.value = { ...project.value, last_export_path: path, last_exported_at: Date.now() }
  }
  app.refreshProjects()
}

/* -------------------------------------------------------------- preview -- */

/**
 * The Lua beside the canvas, updating as the flow is drawn. It answers "what
 * does this block do", which is a question asked while dragging rather than
 * after. It reads the drafts on screen, not what was last saved.
 */
const previewing = ref(localStorage.getItem('gsl.lua_preview_open') === '1')
watch(previewing, (open) => localStorage.setItem('gsl.lua_preview_open', open ? '1' : '0'))

/**
 * Where the split was left, so it is where it was the next time. It is a
 * preference about this screen rather than anything to do with the project.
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
  localStorage.setItem(PREVIEW_WIDTH_KEY, String(previewWidth.value))
}

onMounted(() => {
  const stored = Number(localStorage.getItem(PREVIEW_WIDTH_KEY))
  if (Number.isFinite(stored) && stored > 0) {
    previewWidth.value = Math.max(PREVIEW_MIN_WIDTH, stored)
  }
})

watch(previewing, async (open) => {
  if (!open) {
    return
  }
  await nextTick()
  previewWidth.value = widthWithin(previewWidth.value)
})

const preview = computed(() => {
  if (!project.value || !previewing.value) {
    return ''
  }
  return generateLua({
    project: {
      name: general.value.name.trim() || project.value.name,
      description: general.value.description.trim() || undefined,
      job: general.value.job.trim().toUpperCase() || undefined,
      version: project.value.version,
      framework: project.value.framework,
    },
    tree: trimTree(tree.value),
    modes: codegenModes.value,
    gearsets: codegenGearsets.value,
  })
})

/* ------------------------------------------------------------ shortcuts -- */

function onKeydown(event: KeyboardEvent) {
  const mod = event.ctrlKey || event.metaKey
  if (!mod) {
    return
  }
  const key = event.key.toLowerCase()
  if (key === 's') {
    event.preventDefault()
    if (askingToSave.value) {
      save()
    } else {
      askToSave()
    }
  } else if (key === 'e' && !exporting.value) {
    event.preventDefault()
    exporting.value = true
  } else if (key === 'l' && tab.value === 'flow') {
    event.preventDefault()
    previewing.value = !previewing.value
  } else if (['1', '2', '3', '4'].includes(key)) {
    event.preventDefault()
    tab.value = TABS[Number(key) - 1]!.value
  }
}

/* ------------------------------------------------------ leaving unsaved -- */

/**
 * Unsaved work is never thrown away without asking: not by following a link,
 * and not by closing the window.
 */
const leaving = ref<null | { to?: string; closeWindow?: boolean }>(null)
let allowLeave = false

onBeforeRouteLeave((to) => {
  if (allowLeave || !dirty.value) {
    return true
  }
  leaving.value = { to: to.fullPath }
  return false
})

async function confirmLeave() {
  const target = leaving.value
  leaving.value = null
  allowLeave = true
  if (target?.closeWindow) {
    await getCurrentWindow().destroy()
  } else if (target?.to) {
    await router.push(target.to)
  }
}

let unlistenClose: (() => void) | null = null

onMounted(async () => {
  window.addEventListener('keydown', onKeydown)
  unlistenClose = await getCurrentWindow().onCloseRequested((event) => {
    if (dirty.value && !allowLeave) {
      event.preventDefault()
      leaving.value = { closeWindow: true }
    }
  })
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
  unlistenClose?.()
})
</script>

<template>
  <div class="page editor-page">
    <div v-if="state === 'loading'" class="page-body has-text-grey">Loading…</div>

    <div v-else-if="state === 'missing'" class="page-body">
      <div class="empty-state">
        <h1 class="title is-4">No such project</h1>
        <p class="has-text-grey mb-4">It may have been deleted.</p>
        <NuxtLink class="button" to="/">Back to projects</NuxtLink>
      </div>
    </div>

    <div v-else-if="state === 'error'" class="page-body">
      <div class="notification is-danger is-light" role="alert">{{ loadError }}</div>
    </div>

    <template v-else-if="project">
      <header class="editor-bar">
        <div class="editor-bar-title">
          <NuxtLink :to="`/projects/${project.id}`" class="editor-bar-back" title="Details and history">
            <AppIcon name="back" :size="16" />
          </NuxtLink>
          <div class="editor-bar-name">
            <span class="editor-bar-job">{{ general.job.trim().toUpperCase() || '—' }}</span>
            <span class="editor-bar-text" :title="general.name">{{ general.name.trim() || project.name }}</span>
          </div>
        </div>

        <nav class="segmented" aria-label="Editor sections">
          <button
            v-for="(entry, index) in TABS"
            :key="entry.value"
            class="segmented-item"
            :class="{ 'is-active': tab === entry.value }"
            :title="`${entry.label} (Ctrl+${index + 1})`"
            @click="tab = entry.value"
          >
            <AppIcon :name="entry.icon" :size="15" />
            <span>{{ entry.label }}</span>
            <span v-if="problemsByTab[entry.value].length" class="segmented-badge is-danger">
              {{ problemsByTab[entry.value].length }}
            </span>
            <span v-else-if="dirtyTabs[entry.value]" class="segmented-dot" title="Unsaved changes" />
          </button>
        </nav>

        <div class="editor-bar-actions">
          <span v-if="dirty" class="editor-status is-dirty">Unsaved changes</span>
          <span v-else-if="savedAt" class="editor-status">Saved {{ savedAt }} · v{{ project.version }}</span>
          <span v-else class="editor-status">v{{ project.version }}</span>

          <button class="button" title="See and save the Lua (Ctrl+E)" @click="exporting = true">
            <AppIcon name="code" />
            <span>Export Lua</span>
          </button>

          <button
            class="button is-primary"
            :class="{ 'is-loading': saving }"
            :disabled="!dirty || saving"
            :title="problemCount ? 'Fix the problems first' : 'Save (Ctrl+S)'"
            @click="askToSave"
          >
            <AppIcon name="save" />
            <span>Save</span>
          </button>
        </div>
      </header>

      <div v-if="externalChange" class="editor-alert notification is-warning is-light" role="status">
        <button class="delete" @click="externalChange = null" />
        {{ externalChange.by }} saved version {{ externalChange.version }} of this project while you were editing.
        Your changes are still here, but saving them now would be refused.
        <button class="button is-small ml-3" @click="takeTheirs">Load their version</button>
      </div>

      <div v-if="saveError" class="editor-alert notification is-danger is-light" role="alert">
        <button class="delete" @click="saveError = ''" />
        {{ saveError }}
        <button v-if="saveConflict" class="button is-small ml-3" @click="load">Reload</button>
      </div>

      <!-- ------------------------------------------------------ flow -- -->
      <div v-show="tab === 'flow'" class="editor-pane is-flow">
        <div class="flow-toolbar">
          <p class="is-size-7 has-text-grey">
            Drag a <strong>registration</strong> from the palette, then stack gear under it.
            Right-click blocks to save them as a recipe.
          </p>
          <button class="button is-small ml-auto" title="Add a recipe from a catalog or a file" @click="pickingRecipe = true">
            <AppIcon name="recipe" :size="15" />
            <span>Recipes</span>
          </button>
          <button
            class="button is-small"
            :class="{ 'is-toggled': previewing }"
            :aria-pressed="previewing"
            title="Show the Lua beside the canvas (Ctrl+L)"
            @click="previewing = !previewing"
          >
            <AppIcon name="panel" :size="15" />
            <span>{{ previewing ? 'Hide Lua' : 'Show Lua' }}</span>
          </button>
        </div>

        <div ref="splitRow" class="flow-with-preview" :class="{ 'is-resizing': resizing }">
          <div class="flow-with-preview-canvas">
            <FlowCanvas
              ref="flowCanvas"
              :model-value="tree"
              recipes
              @update:model-value="tree = $event as CompositionTree"
              @recipe="savingPiece = $event"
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
            <pre class="lua-export"><code>{{ preview }}</code></pre>
          </aside>
        </div>
      </div>

      <!-- -------------------------------------------------- gearsets -- -->
      <div v-show="tab === 'gearsets'" class="editor-pane is-scroll">
        <div class="pane-inner">
          <div class="pane-head">
            <div>
              <h2 class="title is-5 mb-1">Gear sets</h2>
              <p class="has-text-grey is-size-7">
                Name a set once and any block in the flow can wear it by name.
              </p>
            </div>
            <div class="pane-head-actions">
              <div v-if="gearsets.length > 6" class="control has-icons-left">
                <input v-model="gearsetFilter" class="input is-small" type="search" placeholder="Filter sets">
                <span class="icon is-left is-small"><AppIcon name="search" :size="14" /></span>
              </div>
              <button class="button is-primary is-small" @click="addGearset">
                <AppIcon name="plus" :size="15" />
                <span>Add gear set</span>
              </button>
            </div>
          </div>

          <div v-if="gearsetProblems.length" class="notification is-danger is-light">
            <p v-for="problem in gearsetProblems" :key="problem">{{ problem }}</p>
          </div>

          <div v-if="gearsets.length === 0" class="pane-empty">
            <AppIcon name="layers" :size="32" />
            <p>No gear sets yet.</p>
            <p class="is-size-7">
              Paste the output of <code>//gs export</code> into a new set's Lua tab to fill it from
              what you are wearing.
            </p>
          </div>

          <ul v-else class="row-list">
            <li v-for="{ gearset, index } in visibleGearsets" :key="gearset.localId" class="row-item">
              <button class="row-item-main" @click="editGearset(gearset.localId)">
                <span class="row-item-title">{{ gearset.name.trim() || 'Unnamed gear set' }}</span>
                <span v-if="gearset.description" class="row-item-sub">{{ gearset.description }}</span>
              </button>
              <span class="tag is-light">{{ describeGearset(gearset) }}</span>
              <div class="row-item-actions">
                <button class="button is-small is-ghost" title="Edit" @click="editGearset(gearset.localId)">
                  <AppIcon name="edit" :size="15" />
                </button>
                <button class="button is-small is-ghost" title="Duplicate" @click="copyGearset(index)">
                  <AppIcon name="copy" :size="15" />
                </button>
                <button
                  class="button is-small is-ghost has-text-danger"
                  :title="`Remove ${gearset.name.trim() || 'this gear set'}`"
                  @click="removeGearset(index)"
                >
                  <AppIcon name="trash" :size="15" />
                </button>
              </div>
            </li>
          </ul>
        </div>

        <EditorDialog
          v-if="editingDraft"
          :title="editingDraft.name.trim() || 'New gear set'"
          roomy
          @done="keepGearsetEdits"
          @cancel="discardGearsetEdits"
        >
          <div class="columns is-variable is-3 mb-0">
            <div class="column is-4">
              <div class="field">
                <label class="label is-small" for="gearset-name">Name</label>
                <div class="control">
                  <input
                    id="gearset-name"
                    class="input is-small"
                    type="text"
                    placeholder="e.g. cure"
                    :value="editingDraft.name"
                    @input="updateGearset(editingIndex, { name: ($event.target as HTMLInputElement).value })"
                  >
                </div>
                <p class="help">Blocks in the flow reference a set by this name.</p>
              </div>
            </div>
            <div class="column">
              <div class="field">
                <label class="label is-small" for="gearset-description">Description</label>
                <div class="control">
                  <input
                    id="gearset-description"
                    class="input is-small"
                    type="text"
                    placeholder="Optional"
                    :value="editingDraft.description"
                    @input="updateGearset(editingIndex, { description: ($event.target as HTMLInputElement).value })"
                  >
                </div>
              </div>
            </div>
          </div>

          <!--
            A toggle rather than another row of tabs: the slot editor has tabs
            of its own for how to type a set in, and two rows of them both
            starting with "Slots" reads as one thing twice.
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
              This set decides its own gear on the other tab, so there is no one slot list to show. A
              set built on a base has its slots here.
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

      <!-- ----------------------------------------------------- modes -- -->
      <div v-show="tab === 'modes'" class="editor-pane is-scroll">
        <div class="pane-inner">
          <div class="pane-head">
            <div>
              <h2 class="title is-5 mb-1">Modes</h2>
              <p class="has-text-grey is-size-7">
                Values you cycle in game — an idle mode, a weapon skill mode — that the flow can branch on.
              </p>
            </div>
            <div class="pane-head-actions">
              <button class="button is-primary is-small" @click="addMode">
                <AppIcon name="plus" :size="15" />
                <span>Add mode</span>
              </button>
            </div>
          </div>

          <div v-if="modeProblems.length" class="notification is-danger is-light">
            <p v-for="problem in modeProblems" :key="problem">{{ problem }}</p>
          </div>

          <div v-if="modes.length === 0" class="pane-empty">
            <AppIcon name="toggle" :size="32" />
            <p>No modes yet.</p>
          </div>

          <ul v-else class="row-list">
            <li v-for="(mode, index) in modes" :key="mode.localId" class="row-item">
              <button class="row-item-main" @click="editMode(mode.localId)">
                <span class="row-item-title">
                  {{ mode.name.trim() || 'Unnamed mode' }}
                  <kbd v-if="mode.shortcut.trim()" class="ml-2">{{ mode.shortcut.trim() }}</kbd>
                </span>
                <span class="row-item-sub">
                  <template v-if="mode.kind === 'boolean'">boolean · true, false</template>
                  <template v-else>cycle · {{ splitList(mode.values).join(', ') || 'no values' }}</template>
                  <template v-if="mode.initialValue"> · starts at {{ mode.initialValue }}</template>
                </span>
              </button>
              <div class="row-item-actions">
                <button class="button is-small is-ghost" title="Move up" :disabled="index === 0" @click="moveMode(index, -1)">↑</button>
                <button
                  class="button is-small is-ghost"
                  title="Move down"
                  :disabled="index === modes.length - 1"
                  @click="moveMode(index, 1)"
                >
                  ↓
                </button>
                <button class="button is-small is-ghost" title="Edit" @click="editMode(mode.localId)">
                  <AppIcon name="edit" :size="15" />
                </button>
                <button
                  class="button is-small is-ghost has-text-danger"
                  :title="`Remove ${mode.name.trim() || 'this mode'}`"
                  @click="removeMode(index)"
                >
                  <AppIcon name="trash" :size="15" />
                </button>
              </div>
            </li>
          </ul>
        </div>

        <EditorDialog
          v-if="editingModeDraft"
          :title="editingModeDraft.name.trim() || 'New mode'"
          @done="keepModeEdits"
          @cancel="discardModeEdits"
        >
          <div class="columns is-variable is-3 mb-0">
            <div class="column">
              <div class="field">
                <label class="label is-small" for="mode-name">Name</label>
                <div class="control">
                  <input
                    id="mode-name"
                    class="input is-small"
                    type="text"
                    placeholder="e.g. IdleMode"
                    :value="editingModeDraft.name"
                    @input="updateMode(editingModeIndex, { name: ($event.target as HTMLInputElement).value })"
                  >
                </div>
                <p class="help">Blocks in the flow branch on this name.</p>
              </div>
            </div>
            <div class="column">
              <div class="field">
                <label class="label is-small" for="mode-kind">Kind</label>
                <div class="control">
                  <div class="select is-small is-fullwidth">
                    <select
                      id="mode-kind"
                      :value="editingModeDraft.kind"
                      @change="changeModeKind(editingModeIndex, ($event.target as HTMLSelectElement).value as ModeKind)"
                    >
                      <option value="boolean">Boolean — true or false</option>
                      <option value="cycle">Cycle — values of its own</option>
                    </select>
                  </div>
                </div>
              </div>
            </div>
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

          <div class="columns is-variable is-3 mb-0">
            <div class="column">
              <div class="field">
                <label class="label is-small" for="mode-initial">Starts at</label>
                <div class="control">
                  <div class="select is-small is-fullwidth">
                    <select
                      id="mode-initial"
                      :value="editingModeDraft.initialValue"
                      @change="updateMode(editingModeIndex, { initialValue: ($event.target as HTMLSelectElement).value })"
                    >
                      <option v-for="value in startingValues(editingModeDraft)" :key="value" :value="value">
                        {{ value }}
                      </option>
                    </select>
                  </div>
                </div>
              </div>
            </div>
            <div class="column">
              <div class="field">
                <label class="label is-small" for="mode-shortcut">Shortcut</label>
                <div class="control">
                  <input
                    id="mode-shortcut"
                    class="input is-small"
                    type="text"
                    placeholder="Optional, e.g. ^f1"
                    :value="editingModeDraft.shortcut"
                    @input="updateMode(editingModeIndex, { shortcut: ($event.target as HTMLInputElement).value })"
                  >
                </div>
                <p class="help">
                  Windower spelling: <code>^f1</code> is ctrl+F1, <code>!p</code> is alt+P.
                </p>
              </div>
            </div>
          </div>

          <div class="field">
            <label class="label is-small">Gear per value</label>
            <div v-for="value in startingValues(editingModeDraft)" :key="value" class="field has-addons mb-1">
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
                  @input="setModeMapping(editingModeIndex, value, ($event.target as HTMLInputElement).value)"
                >
              </p>
            </div>
            <p class="help">
              Optional. A mode that carries its own gear can be switched on without repeating the
              mapping at every block that reads it.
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
                @input="updateMode(editingModeIndex, { description: ($event.target as HTMLInputElement).value })"
              >
            </div>
          </div>
        </EditorDialog>

        <!-- The gear sets a mapping can name. -->
        <datalist id="known-gearsets">
          <option v-for="name in gearsetNames" :key="name" :value="name" />
        </datalist>
      </div>

      <!-- --------------------------------------------------- general -- -->
      <div v-show="tab === 'general'" class="editor-pane is-scroll">
        <div class="pane-inner is-narrow">
          <h2 class="title is-5 mb-4">Details</h2>

          <div v-if="generalProblems.length" class="notification is-danger is-light">
            <p v-for="problem in generalProblems" :key="problem">{{ problem }}</p>
          </div>

          <div class="field">
            <label class="label is-small" for="project-name">Name</label>
            <div class="control">
              <input id="project-name" v-model="general.name" class="input" type="text" :maxlength="LIMITS.name">
            </div>
          </div>

          <div class="field">
            <label class="label is-small" for="project-description">Description</label>
            <div class="control">
              <textarea
                id="project-description"
                v-model="general.description"
                class="textarea"
                rows="2"
                placeholder="Optional. Written into the file as a comment."
              />
            </div>
          </div>

          <div class="columns is-variable is-3 mb-0">
            <div class="column is-3">
              <div class="field">
                <label class="label is-small" for="project-job">Job</label>
                <div class="control">
                  <input
                    id="project-job"
                    v-model="general.job"
                    class="input"
                    type="text"
                    list="known-jobs"
                    placeholder="WHM"
                    maxlength="8"
                  >
                  <datalist id="known-jobs">
                    <option v-for="entry in JOBS" :key="entry" :value="entry" />
                  </datalist>
                </div>
              </div>
            </div>
            <div class="column">
              <div class="field">
                <label class="label is-small" for="project-file">File name</label>
                <div class="control">
                  <input
                    id="project-file"
                    v-model="general.luaFileName"
                    class="input"
                    type="text"
                    :maxlength="LIMITS.fileName"
                    placeholder="e.g. Snugglez_WHM.lua"
                  >
                </div>
                <p class="help">What the export is called. Blank uses the project name.</p>
              </div>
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
              >
            </div>
            <p class="help">For finding it again. Separated by commas; up to {{ LIMITS.tags }}.</p>
            <div v-if="generalTags.length" class="tags mt-2">
              <span v-for="tag in generalTags" :key="tag" class="tag is-light">{{ tag }}</span>
            </div>
          </div>

          <div class="field">
            <label class="label is-small">Generates for</label>
            <p>{{ project.framework.id }} {{ project.framework.version }}</p>
          </div>
        </div>
      </div>

      <LuaExport
        v-if="exporting"
        :project="project"
        :tree="tree"
        :modes="codegenModes"
        :gearsets="codegenGearsets"
        :file-name="general.luaFileName"
        @exported="exported"
        @close="exporting = false"
      />

      <EditorDialog
        v-if="askingToSave"
        :title="`Save ${general.name.trim() || project.name}`"
        confirm-label="Save"
        @done="save"
        @cancel="askingToSave = false"
      >
        <p class="is-size-7 has-text-grey mb-3">
          This becomes version {{ project.version + 1 }}. A note here is what the history will say
          about it later; a save that speaks for itself needs none.
        </p>

        <div class="field">
          <label class="label is-small" for="change-reason">What changed</label>
          <div class="control">
            <textarea
              id="change-reason"
              ref="reasonInput"
              v-model="changeReason"
              class="textarea is-small"
              rows="3"
              :maxlength="LIMITS.reason"
              placeholder="Optional"
              @keydown.enter.exact.prevent="save"
            />
          </div>
          <p class="help">Enter saves; Shift+Enter starts a new line.</p>
        </div>
      </EditorDialog>

      <ConfirmDialog
        v-if="leaving"
        title="Leave without saving?"
        :confirm-label="leaving.closeWindow ? 'Close without saving' : 'Discard changes'"
        danger
        @confirm="confirmLeave"
        @cancel="leaving = null"
      >
        Your changes to {{ general.name.trim() || project.name }} have not been saved.
      </ConfirmDialog>

      <RecipePicker
        v-if="pickingRecipe"
        :gearsets="gearsetNames"
        :modes="modes.map((mode) => ({ name: mode.name.trim(), shortcut: mode.shortcut.trim() }))"
        :job="general.job"
        @apply="applyRecipe"
        @close="pickingRecipe = false"
      />

      <SaveRecipeDialog
        v-if="savingPiece"
        :piece="savingPiece"
        :context="recipeContext"
        :framework="project.framework"
        :job="general.job.trim().toUpperCase()"
        @close="savingPiece = null"
      />
    </template>
  </div>
</template>
