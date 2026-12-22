<script setup lang="ts">
import type * as BlocklyType from 'blockly'

import { describeCode, describeSlots } from '~/lib/blockly/blocks'
import {
  countFlowStrays,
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

/** Done: the block keeps what was typed into it. */
function keepGear() {
  editingBlockId.value = ''
}

/** Dismissed: the block wears what it wore before the dialog opened. */
function discardGear() {
  applyGear(slotsBeforeEdit)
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
  applyCode(codeBeforeEdit)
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
 * Blocks sitting on the canvas outside any registration. The flow is what the
 * registrations hold, so these are not part of the document and would go
 * quietly on the next reload — worth saying out loud rather than discovering.
 */
const strays = ref(0)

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
  strays.value = editingFlow.value
    ? countFlowStrays(state)
    : Math.max(0, blocks.length - 1)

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
  emitTree()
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
}

onMounted(async () => {
  const [blockly, { defineBlocks, TOOLBOX, GEAR_TOOLBOX }, { RENDERER, registerRenderer }, { offerRecipes }] =
    await Promise.all([
      import('blockly'),
      import('~/lib/blockly/blocks'),
      import('~/lib/blockly/renderer'),
      import('~/lib/blockly/recipes'),
    ])

  Blockly = blockly
  defineBlocks(blockly, editGear, editCode)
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
    trashcan: true,
    zoom: { controls: true, wheel: true, startScale: 0.75, minScale: 0.3, maxScale: 2 },
    grid: { spacing: 24, length: 3, colour: dark ? '#30313b' : '#e6e6ef', snap: true },
    move: { scrollbars: true, drag: true, wheel: true },
  })

  load(props.modelValue)
  workspace.addChangeListener(onWorkspaceChange)
  if (props.recipes && !props.readonly && editingFlow.value) {
    offerRecipes(blockly, workspace, (piece) => emit('recipe', piece))
  }

  // Blockly measures its host when it is injected. This one is on a tab, so
  // it can be injected with no size at all and gain one later.
  observer = new ResizeObserver(() => workspace && blockly.svgResize(workspace))
  observer.observe(host.value!)
})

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

onBeforeUnmount(() => {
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
        Drag a <strong>Registration</strong> in from the left to start: it is the event you are
        dressing for. Stack gear blocks under it, and stacked blocks layer over each other.
      </template>
      <template v-else>
        Drag a <strong>gear set</strong> in from the left to start. Stack more under it to lay
        them over each other, and hang a condition off one to say when it applies.
      </template>
    </p>

    <p v-if="strays > 0 && !readonly" class="help is-warning-dark mt-2">
      <template v-if="editingFlow">
        {{ strays }} {{ strays === 1 ? 'block is' : 'blocks are' }} not under a registration, so
        {{ strays === 1 ? 'it is' : 'they are' }} not part of the flow and will not be saved.
      </template>
      <template v-else>
        {{ strays }} {{ strays === 1 ? 'block is' : 'blocks are' }} not part of the set — it is
        the one stack that counts — so {{ strays === 1 ? 'it' : 'they' }} will not be saved.
      </template>
    </p>

    <EditorDialog v-if="editingBlockId" title="Gear set" @done="keepGear" @cancel="discardGear">
      <GearSlotEditor :model-value="editingSlots" @update:model-value="applyGear" />
    </EditorDialog>

    <EditorDialog v-if="editingCodeId" title="Lua" @done="keepCode" @cancel="discardCode">
      <CodeEditor :model-value="editingCode" @update:model-value="applyCode" />
    </EditorDialog>
  </div>
</template>
