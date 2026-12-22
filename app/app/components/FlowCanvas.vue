<script setup lang="ts">
import type * as BlocklyType from 'blockly'

import { canvasNames, describeCode, describeSlots } from '~/lib/blockly/blocks'
import type { BrokenReference, KnownMode } from '~/lib/references'
import {
  flowStrays,
  type BlockState,
  gearToWorkspace,
  treeToWorkspace,
  workspaceToGear,
  workspaceToTree,
} from '~/lib/blockly/convert'
import type { RecipePiece } from '~/lib/recipe'
import { type CompositionTree, type GearExpression, type SlotMap } from '~/lib/tree'

/** What a canvas can hold: a whole flow, or the gear one set is. */
type CanvasKind = 'flow' | 'gear'
type CanvasDocument = CompositionTree | GearExpression | undefined

/**
 * The flow, as blocks you drag.
 *
 * Blockly owns the canvas; this component owns the conversion at its edges.
 * The tree goes in when the workspace is built and comes back out whenever
 * something settles, so the page above still holds one value it can compare,
 * save, and reload — the canvas is a way of editing the document, not a
 * second copy of it.
 *
 * Blockly is a browser library and a large one, so it is loaded when this
 * component mounts rather than with the page.
 */
/**
 * Two documents are drawn with the same blocks, because they are the same
 * language: a flow, which is registrations and what each one wears, and a
 * gear set, which is only the wearing. Which one this canvas holds decides
 * what goes in the toolbox, what a loose block means, and how what is drawn
 * is read back — and nothing else.
 */
const props = withDefaults(
  defineProps<{
    modelValue: CanvasDocument
    kind?: CanvasKind
    /** A read-only canvas, for someone who does not own the project. */
    readonly?: boolean
    /** Offer "Save as recipe…" on the right-click menus. */
    recipes?: boolean
    /** The project's sets and modes, for the blocks that pick one. */
    names?: { gearsets: string[]; modes: KnownMode[] }
    /** Blocks naming something that isn't there, to mark on the canvas. */
    issues?: BrokenReference[]
  }>(),
  { kind: 'flow' },
)

const emit = defineEmits<{
  'update:modelValue': [CanvasDocument]
  /** Someone asked to save part of the flow as a recipe. */
  recipe: [RecipePiece]
}>()

const editingFlow = computed(() => props.kind === 'flow')

/**
 * Whether to say how to start. Only worth saying to someone who can act on
 * it, and only while there is nothing on the canvas to read instead.
 */
const showHint = computed(() => {
  if (props.readonly) {
    return false
  }
  return editingFlow.value
    ? (props.modelValue as CompositionTree).registrations.length === 0
    : props.modelValue === undefined
})

const host = ref<HTMLDivElement | null>(null)

let Blockly: typeof BlocklyType | null = null
let workspace: BlocklyType.WorkspaceSvg | null = null
/** True while the workspace is being written to, so echoes are not emitted. */
let loading = false
let observer: ResizeObserver | null = null

/** The gear set block open in the dialog, if any. */
const editingBlockId = ref('')
const editingSlots = ref<SlotMap>({})
/** The block's gear as the dialog found it, for a dialog that gets dismissed. */
let slotsBeforeEdit: SlotMap = {}

/** The code block open in the dialog, if any, and the same story for it. */
const editingCodeId = ref('')
const editingCode = ref('')
let codeBeforeEdit = ''

type GearsetBlock = BlocklyType.Block & { slots: SlotMap }
type CodeBlock = BlocklyType.Block & { source: string }

function editGear(blockId: string) {
  // A canvas someone is only reading has no dialogs to open: the pencil is
  // still drawn on the block, and clicking it does nothing.
  if (props.readonly) {
    return
  }

  const block = workspace?.getBlockById(blockId) as GearsetBlock | null
  if (!block) {
    return
  }
  slotsBeforeEdit = { ...block.slots }
  editingSlots.value = { ...block.slots }
  editingBlockId.value = blockId
}

const slotEditor = ref<{ commit(): boolean } | null>(null)

/** Done: the block keeps what was typed into it, a pasted table included. */
function keepGear() {
  if (slotEditor.value && !slotEditor.value.commit()) {
    return
  }
  editingBlockId.value = ''
}

/** Dismissed: the block wears what it wore before the dialog opened. */
function discardGear() {
  // Only if something changed: putting back what is already there would still
  // read the canvas back out, and could mark the flow unsaved for nothing.
  if (JSON.stringify(editingSlots.value) !== JSON.stringify(slotsBeforeEdit)) {
    applyGear(slotsBeforeEdit)
  }
  editingBlockId.value = ''
}

/**
 * Writes the gear back to the block it came from and refreshes the line the
 * block shows, then carries it into the tree.
 */
function applyGear(slots: SlotMap) {
  const block = workspace?.getBlockById(editingBlockId.value) as GearsetBlock | null
  if (!block) {
    return
  }

  editingSlots.value = slots
  block.slots = slots
  block.getField('SUMMARY')?.setValue(describeSlots(slots))
  emitTree()
}

/**
 * Opens the Lua a block is carrying.
 *
 * Only on a canvas being edited, like the gear dialog: Blockly does not hand a
 * field click to a read-only workspace at all, so on the project page the
 * pencil is drawn and does nothing, and a reader reads the code by exporting
 * the file.
 */
function editCode(blockId: string) {
  if (props.readonly) {
    return
  }

  const block = workspace?.getBlockById(blockId) as CodeBlock | null
  if (!block) {
    return
  }
  codeBeforeEdit = block.source
  editingCode.value = block.source
  editingCodeId.value = blockId
}

/** Done: the block keeps what was typed into it. */
function keepCode() {
  editingCodeId.value = ''
}

/** Dismissed: the block carries the Lua it carried before the dialog opened. */
function discardCode() {
  // As with gear: only put it back if it was changed.
  if (editingCode.value !== codeBeforeEdit) {
    applyCode(codeBeforeEdit)
  }
  editingCodeId.value = ''
}

/** Writes the Lua back to its block, and the line the block shows with it. */
function applyCode(source: string) {
  const block = workspace?.getBlockById(editingCodeId.value) as CodeBlock | null
  if (!block) {
    return
  }

  editingCode.value = source
  block.source = source
  block.getField('SUMMARY')?.setValue(describeCode(source))
  emitTree()
}

/**
 * Blocks sitting on the canvas outside any registration (or, on a gear set's
 * canvas, outside its one stack). They do nothing in the file, which is worth
 * saying out loud rather than discovering in game. A flow keeps them with the
 * project; a gear set has nowhere to, so it says they will go.
 */
const strayIds = ref<string[]>([])
const strays = computed(() => strayIds.value.length)

/** Brings the first loose block into view and selects it. */
function showStray() {
  const block = workspace?.getBlockById(strayIds.value[0] ?? '')
  if (workspace && block) {
    workspace.centerOnBlock(block.id)
    block.select()
  }
}

/** Reads the workspace back out as whichever document it holds. */
function emitTree() {
  if (!Blockly || !workspace || loading) {
    return
  }

  const state = Blockly.serialization.workspaces.save(workspace)
  const blocks = state.blocks?.blocks ?? []

  // What counts as loose differs: in a flow it is anything that is neither a
  // registration's stack nor Lua the file carries, and in a gear set it is
  // anything not part of the one stack that is the set.
  strayIds.value = straysIn(state)

  emit('update:modelValue', editingFlow.value ? workspaceToTree(state) : workspaceToGear(state))
}

/**
 * Only settled changes are worth reading back: a drag in progress, a click, or
 * the viewport scrolling says nothing about the document.
 */
function onWorkspaceChange(event: BlocklyType.Events.Abstract) {
  if (loading || event.isUiEvent || workspace?.isDragging()) {
    return
  }
  if (Blockly && event.type === Blockly.Events.BLOCK_CHANGE) {
    fillBranches(event as BlocklyType.Events.BlockChange)
  }
  if (Blockly && event.type === Blockly.Events.BLOCK_CREATE) {
    noteTooltips()
  }
  // Tidy up lines everything up against the palette; leave it a margin.
  if (Blockly && event.type === Blockly.Events.BLOCK_MOVE && (event as BlocklyType.Events.BlockMove).reason?.includes('cleanup')) {
    requestAnimationFrame(clearLeftEdge)
  }
  emitTree()
}

/**
 * Picking a mode on a "depending on mode" block lays out a slot for each of
 * its choices, so nobody has to drag in a branch per choice and type each one
 * to match. Only while the branches are still blank: anything already filled
 * in is someone's work and is left alone.
 */
function fillBranches(event: BlocklyType.Events.BlockChange) {
  if (!Blockly || !workspace || event.element !== 'field' || event.name !== 'MODE') {
    return
  }
  const block = workspace.getBlockById(event.blockId ?? '')
  if (block?.type !== 'gsl_mode_switch') {
    return
  }
  const values = props.names?.modes.find((mode) => mode.name === event.newValue)?.values ?? []
  const input = block.getInput('BRANCHES')?.connection
  const branches: BlocklyType.Block[] = []
  for (let branch = input?.targetBlock(); branch; branch = branch.getNextBlock()) {
    branches.push(branch)
  }
  const blank = branches.every((branch) => !branch.getFieldValue('VALUE') && !branch.getInputTargetBlock('GEAR'))
  if (!input || values.length === 0 || !blank) {
    return
  }

  Blockly.Events.setGroup(event.group || true)
  try {
    branches.forEach((branch) => branch.dispose(true))
    let below: BlocklyType.Connection | null = input
    for (const value of values) {
      const branch = workspace.newBlock('gsl_mode_branch')
      branch.setFieldValue(value, 'VALUE')
      branch.initSvg()
      branch.render()
      below?.connect(branch.previousConnection!)
      below = branch.nextConnection
    }
  } finally {
    Blockly.Events.setGroup(false)
  }
}

/**
 * A note on a block (a comment, in Blockly's words) is shown in its tooltip
 * too, so the notes a template carries are read by hovering, not only by
 * finding the small icon that opens them.
 */
const NOTED = Symbol('noted')
function noteTooltips() {
  for (const block of workspace?.getAllBlocks(false) ?? []) {
    const marked = block as BlocklyType.Block & { [NOTED]?: boolean }
    if (marked[NOTED]) continue
    marked[NOTED] = true
    const own = block.tooltip
    block.setTooltip(() => {
      const base = typeof own === 'function' ? own() : own
      const note = block.getCommentText()
      return note ? `${note}\n\n${base}` : base
    })
  }
}

/** What each block was last told, so a warning is only redrawn when it changes. */
const warned = new Map<string, string>()

/** Puts a warning on each block whose name points at nothing, and takes it off the rest. */
function markIssues() {
  if (!workspace) return
  const byBlock = new Map<string, string[]>()
  for (const issue of props.issues ?? []) {
    byBlock.set(issue.id, [...(byBlock.get(issue.id) ?? []), issue.message])
  }
  for (const block of workspace.getAllBlocks(false)) {
    const messages = byBlock.get(block.id)
    const next = messages?.join('\n') ?? ''
    if ((warned.get(block.id) ?? '') !== next) {
      block.setWarningText(next || null)
      if (next) warned.set(block.id, next)
      else warned.delete(block.id)
    }
  }
}

/** Fills the workspace from a document, without reporting it straight back. */
function load(document: CanvasDocument) {
  if (!Blockly || !workspace) {
    return
  }

  // Blockly fires its events after load returns, when `loading` is already
  // false, so the flag alone let the load echo back as an edit. The canvas
  // writes what it loaded in its own form (key order, ids it derives), so a
  // document that came from anywhere but the canvas, such as an import, a
  // template or an agent, then showed as unsaved the moment it opened.
  // Loading with events off reports nothing: the page already holds it.
  loading = true
  Blockly.Events.disable()
  try {
    Blockly.serialization.workspaces.load(
      props.kind === 'flow'
        ? treeToWorkspace(document as CompositionTree)
        : gearToWorkspace(document as GearExpression | undefined),
      workspace,
    )
  } finally {
    Blockly.Events.enable()
    loading = false
  }
  noteTooltips()
  warned.clear()
  markIssues()
  strayIds.value = straysIn(Blockly.serialization.workspaces.save(workspace))
}

/** What counts as loose: see strayIds. */
function straysIn(state: ReturnType<typeof BlocklyType.serialization.workspaces.save>): string[] {
  const blocks = (state.blocks?.blocks ?? []) as BlockState[]
  return editingFlow.value ? flowStrays(state) : blocks.slice(1).map((block) => block.id ?? '')
}

onMounted(async () => {
  const [blockly, { defineBlocks, setCanvasEditors, TOOLBOX, GEAR_TOOLBOX }, { RENDERER, registerRenderer }, { offerRecipes }] =
    await Promise.all([
      import('blockly'),
      import('~/lib/blockly/blocks'),
      import('~/lib/blockly/renderer'),
      import('~/lib/blockly/recipes'),
    ])

  Blockly = blockly
  defineBlocks(blockly)
  registerRenderer(blockly)

  const dark = prefersDark()
  workspace = blockly.inject(host.value!, {
    // The app follows the system's light or dark setting, so the canvas
    // does too rather than being a white sheet in a dark window.
    theme: dark ? darkTheme(blockly) : blockly.Themes.Classic,
    // Nothing to drag in when the canvas is there to be read, so the toolbox
    // would be a column of blocks that go nowhere. A gear set has no
    // registrations to offer either: it is what a registration wears.
    ...(props.readonly ? {} : { toolbox: editingFlow.value ? TOOLBOX : GEAR_TOOLBOX }),
    // Zelos with our notches: a renderer that draws every connection from
    // what it accepts, which is what makes a condition a hexagon, the hole it
    // goes in hexagonal, and a mode switch's branches something you can see
    // are not gear. The rest of its look — chunky, Scratch-like — is the one
    // the design asked for anyway.
    renderer: RENDERER,
    readOnly: props.readonly,
    // The zoom buttons, trashcan and cursors come from the app's own copy of
    // Blockly's pictures (see nuxt.config.ts). Its click sounds are left
    // off: a desktop editor that clicks at you is more surprising than
    // helpful.
    media: '/blockly-media/',
    sounds: false,
    trashcan: true,
    // Editing starts large enough to read block text comfortably; the
    // read-only overview starts smaller, to show more of the flow at once.
    zoom: { controls: true, wheel: true, startScale: props.readonly ? 0.75 : 0.9, minScale: 0.3, maxScale: 2 },
    grid: { spacing: 24, length: 3, colour: dark ? '#30313b' : '#e6e6ef', snap: true },
    move: { scrollbars: true, drag: true, wheel: true },
  })

  setCanvasEditors(workspace, { editGear, editCode })
  plainMenus(blockly)
  load(props.modelValue)
  workspace.addChangeListener(onWorkspaceChange)
  if (props.recipes && !props.readonly && editingFlow.value) {
    offerRecipes(blockly, workspace, (piece) => emit('recipe', piece))
  }

  // Blockly measures its host when it is injected. This one is on a tab, so
  // it can be injected with no size at all and gain one later.
  let width = 0
  observer = new ResizeObserver(([entry]) => {
    if (!workspace) {
      return
    }
    blockly.svgResize(workspace)
    // When the canvas gets narrower (the Lua preview opening, say), keep the
    // first stack in view rather than leaving it scrolled off behind the
    // palette. Only on a change of width, so scrolling around is left alone.
    const now = entry?.contentRect.width ?? 0
    if (width && now && now < width) {
      keepFirstInView()
    }
    // Shown again after being on a hidden tab: Blockly sets the view back
    // against the blocks' left edge, under the palette's shadow.
    if (!width && now) {
      clearLeftEdge()
    }
    width = now
  })
  observer.observe(host.value!)
  host.value!.addEventListener('keydown', guardKeys, true)
  // Whichever of the two the menu opens on; both are heard before Blockly's.
  host.value!.addEventListener('contextmenu', keepMenuInside, true)
  host.value!.addEventListener('pointerup', keepMenuInside, true)
})

/**
 * Keys meant for a dialog never reach the canvas under it. Blockly answers
 * single letters on a selected block (x pulls it out of its stack, d makes a
 * copy), so a keystroke that landed on the canvas while a dialog was open
 * changed the flow behind it. Listened for before Blockly hears it, and the
 * keyboard is handed to the dialog.
 */
function guardKeys(event: KeyboardEvent) {
  const open = document.querySelectorAll('.modal.is-active')
  const top = open[open.length - 1]
  // Escape still goes through: it is how the dialog closes.
  if (top && host.value && !top.contains(host.value) && event.key !== 'Escape') {
    event.stopPropagation()
    event.preventDefault()
    top.querySelector<HTMLElement>('.modal-card-body textarea, .modal-card-body input')?.focus()
  }
}

/** How far in from the palette the leftmost blocks sit, at the least. */
const LEFT_MARGIN = 32

/**
 * When the leftmost blocks are right at the palette's edge, or just behind
 * it, scrolls them a margin clear of it, so a block's left side ("wear") isn't
 * cut off. Blocks someone scrolled well out of view are left where they are.
 */
function clearLeftEdge() {
  if (!workspace) return
  const content = workspace.getBlocksBoundingBox()
  const view = workspace.getMetricsManager().getViewMetrics(true)
  const margin = LEFT_MARGIN / workspace.scale
  if (content.left >= view.left + margin || content.left < view.left - 3 * margin) return
  const top = view.top + view.height / 2
  workspace.scrollBoundsIntoView(new Blockly!.utils.Rect(top, top + 1, content.left, content.left + 1), LEFT_MARGIN)
}

/**
 * Blockly draws its right-click menu inside the canvas, which cuts off
 * anything past its edges, but places it as if it had the whole window: near
 * the right or bottom edge the menu ran past the canvas and lost its
 * shortcut column. Once it is drawn, it is moved back inside.
 */
function keepMenuInside() {
  // Two frames: Blockly opens it after the event that asked for it.
  requestAnimationFrame(() => requestAnimationFrame(() => {
    const div = host.value?.querySelector<HTMLElement>('.blocklyWidgetDiv')
    const menu = div?.querySelector<HTMLElement>('.blocklyContextMenu')
    if (!div || !menu || !host.value) return
    const bounds = host.value.getBoundingClientRect()
    const box = menu.getBoundingClientRect()
    const right = box.right - (bounds.right - 4)
    const bottom = box.bottom - (bounds.bottom - 4)
    if (right > 0) div.style.left = `${Math.max(0, parseFloat(div.style.left || '0') - right)}px`
    if (bottom > 0) div.style.top = `${Math.max(0, parseFloat(div.style.top || '0') - bottom)}px`
  }))
}

/** Scrolls just enough to show the top-left stack, if it is out of view. */
function keepFirstInView() {
  const first = workspace
    ?.getTopBlocks(true)
    .reduce<BlocklyType.BlockSvg | null>((best, block) => {
      const at = block.getRelativeToSurfaceXY()
      const top = best?.getRelativeToSurfaceXY()
      return !top || at.y < top.y || (at.y === top.y && at.x < top.x) ? block : best
    }, null)
  if (workspace && first) {
    workspace.scrollBoundsIntoView(first.getBoundingRectangle(), 24)
  }
}

/**
 * The right-click menus in plain words, without the two entries that only
 * make sense to someone who knows Blockly: inline inputs, and disabling a
 * block (which the file would silently leave out).
 */
function plainMenus(blockly: typeof BlocklyType) {
  const registry = blockly.ContextMenuRegistry.registry
  for (const id of ['blockInline', 'blockDisable', 'blockHelp']) {
    if (registry.getItem(id)) registry.unregister(id)
  }
  Object.assign(blockly.Msg, {
    DUPLICATE_BLOCK: 'Duplicate',
    ADD_COMMENT: 'Add a note',
    REMOVE_COMMENT: 'Remove the note',
    COLLAPSE_BLOCK: 'Fold up',
    EXPAND_BLOCK: 'Unfold',
    DELETE_BLOCK: 'Delete',
    DELETE_X_BLOCKS: 'Delete %1 blocks',
    CLEAN_UP: 'Tidy up',
    COLLAPSE_ALL: 'Fold everything up',
    EXPAND_ALL: 'Unfold everything',
    DELETE_ALL_BLOCKS: 'Delete all %1 blocks?',
  })
}

/** Whether the window is drawn dark: an explicit choice, else the system's. */
function prefersDark(): boolean {
  const chosen = document.documentElement.dataset.theme
  if (chosen) {
    return chosen === 'dark'
  }
  return window.matchMedia('(prefers-color-scheme: dark)').matches
}

/** The canvas furniture in dark colours; the blocks keep their own. */
function darkTheme(blockly: typeof BlocklyType): BlocklyType.Theme {
  const name = 'gearswaplab-dark'
  return (
    (blockly.registry.getObject(blockly.registry.Type.THEME, name) as BlocklyType.Theme | null) ??
    blockly.Theme.defineTheme(name, {
      name,
      base: blockly.Themes.Classic,
      componentStyles: {
        workspaceBackgroundColour: '#17181d',
        toolboxBackgroundColour: '#1f2027',
        toolboxForegroundColour: '#d6d7df',
        flyoutBackgroundColour: '#25262e',
        flyoutForegroundColour: '#d6d7df',
        flyoutOpacity: 0.96,
        scrollbarColour: '#5a5b66',
        scrollbarOpacity: 0.6,
        insertionMarkerColour: '#ffffff',
        insertionMarkerOpacity: 0.3,
        cursorColour: '#d0d0d0',
      },
    })
  )
}

/** How far below what is already there a recipe's blocks go. */
const RECIPE_GAP = 48

/**
 * Adds blocks to the canvas as one change, so one undo takes them all away,
 * and shows the first. Blocks go straight onto the workspace rather than
 * through the document: rebuilding the canvas from the tree would drop any
 * loose block someone was in the middle of placing.
 */
function addBlocks(blocks: BlockState[], at: (block: BlockState) => { x: number; y: number }): boolean {
  if (!Blockly || !workspace || blocks.length === 0) {
    return false
  }
  Blockly.Events.setGroup(true)
  let first: BlocklyType.Block | undefined
  try {
    for (const state of blocks) {
      const block = Blockly.serialization.blocks.append(
        { ...state, ...at(state) } as BlocklyType.serialization.blocks.State,
        workspace,
        { recordUndo: true },
      )
      first ??= block
    }
  } finally {
    Blockly.Events.setGroup(false)
  }
  if (first) {
    workspace.centerOnBlock(first.id)
  }
  return true
}

/**
 * Adds a recipe's stacks below everything on the canvas, keeping the layout
 * they had among themselves. Below is measured from the blocks as drawn,
 * since only the canvas knows how tall a stack turned out.
 */
function addFlow(tree: CompositionTree): boolean {
  const blocks = treeToWorkspace(tree).blocks?.blocks ?? []
  if (!workspace || blocks.length === 0) {
    return false
  }
  const drawn = workspace.getTopBlocks(false).map((block) => block.getBoundingRectangle().bottom)
  const top = drawn.length ? Math.max(...drawn) + RECIPE_GAP : 40
  const left = Math.min(...blocks.map((block) => block.x ?? 0))
  const high = Math.min(...blocks.map((block) => block.y ?? 0))
  return addBlocks(blocks, (block) => ({ x: 40 + (block.x ?? 0) - left, y: top + (block.y ?? 0) - high }))
}

/**
 * Puts a gear fragment on the canvas, loose, where the view is: gear means
 * nothing until it is plugged into a socket, and the person adding it is the
 * one who knows which.
 */
function dropGear(gear: GearExpression): boolean {
  const state = gearToWorkspace(gear).blocks?.blocks[0]
  if (!workspace || !state) {
    return false
  }
  const view = workspace.getMetricsManager().getViewMetrics(true)
  return addBlocks([state], () => ({ x: view.left + view.width / 4, y: view.top + RECIPE_GAP }))
}

defineExpose({ addFlow, dropGear })

watch(
  () => props.names,
  (names) => {
    canvasNames.gearsets = names?.gearsets ?? []
    canvasNames.modes = names?.modes ?? []
  },
  { immediate: true, deep: true },
)

watch(() => props.issues, markIssues, { deep: true })

onBeforeUnmount(() => {
  host.value?.removeEventListener('keydown', guardKeys, true)
  host.value?.removeEventListener('contextmenu', keepMenuInside, true)
  host.value?.removeEventListener('pointerup', keepMenuInside, true)
  observer?.disconnect()
  observer = null
  workspace?.dispose()
  workspace = null
})

/**
 * A tree that arrives from outside — a save answering with what was stored, or
 * a reload — is written back to the canvas. A tree that merely came from the
 * canvas is not: rebuilding the workspace under someone's cursor would throw
 * away their selection and where they had scrolled to.
 */
watch(
  () => props.modelValue,
  (document) => {
    if (!Blockly || !workspace) {
      return
    }
    const state = Blockly.serialization.workspaces.save(workspace)
    const current = editingFlow.value ? workspaceToTree(state) : workspaceToGear(state)
    if (JSON.stringify(current) !== JSON.stringify(document)) {
      load(document)
    }
  },
)
</script>

<template>
  <div class="flow-canvas">
    <div ref="host" class="flow-canvas-host" />

    <!-- Only worth saying to someone who can act on it; a canvas with nothing
         on it is not shown to a reader in the first place. -->
    <p v-if="showHint" class="flow-canvas-hint">
      <template v-if="editingFlow">
        Open <strong>When (events)</strong> on the left and drag an event, such as Idle, onto the
        canvas. Then drag gear from <strong>Gear</strong> into its "wear" slot. Gear stacked
        below other gear is layered over it.
      </template>
      <template v-else>
        Drag a <strong>gear set</strong> in from the left to start. Stack more under it to lay
        them over each other, and hang a condition off one to say when it applies.
      </template>
    </p>

    <div v-if="strays > 0 && !readonly" class="flow-canvas-strays notification is-warning is-light">
      <span v-if="editingFlow">
        {{ strays }} {{ strays === 1 ? 'block isn\'t' : 'blocks aren\'t' }} attached to an event, so
        {{ strays === 1 ? 'it does' : 'they do' }} nothing in game. {{ strays === 1 ? 'It is' : 'They are' }}
        kept with the project until you attach or delete {{ strays === 1 ? 'it' : 'them' }}.
      </span>
      <span v-else>
        {{ strays }} {{ strays === 1 ? 'block isn\'t' : 'blocks aren\'t' }} part of the set: only the
        first stack counts, so {{ strays === 1 ? 'it' : 'they' }} will not be saved.
      </span>
      <button class="button is-small is-warning ml-2" @click="showStray">Show me</button>
    </div>

    <EditorDialog v-if="editingBlockId" title="Gear set" confirm-label="Keep changes" @done="keepGear" @cancel="discardGear">
      <GearSlotEditor ref="slotEditor" :model-value="editingSlots" @update:model-value="applyGear" />
    </EditorDialog>

    <EditorDialog v-if="editingCodeId" title="Lua" confirm-label="Keep changes" @done="keepCode" @cancel="discardCode">
      <CodeEditor :model-value="editingCode" @update:model-value="applyCode" />
    </EditorDialog>
  </div>
</template>
