<script setup lang="ts">
import type * as BlocklyType from 'blockly'

import { describeSlots } from '~/lib/blockly/blocks'
import { treeToWorkspace, workspaceToTree } from '~/lib/blockly/convert'
import type { CompositionTree, SlotMap } from '~/lib/tree'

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
const props = defineProps<{
  modelValue: CompositionTree
  /** A read-only canvas, for someone who does not own the project. */
  readonly?: boolean
}>()

const emit = defineEmits<{ 'update:modelValue': [CompositionTree] }>()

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

type GearsetBlock = BlocklyType.Block & { slots: SlotMap }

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
 * Blocks sitting on the canvas outside any registration. The flow is what the
 * registrations hold, so these are not part of the document and would go
 * quietly on the next reload — worth saying out loud rather than discovering.
 */
const strays = ref(0)

/** Reads the workspace back out as a tree. */
function emitTree() {
  if (!Blockly || !workspace || loading) {
    return
  }

  const state = Blockly.serialization.workspaces.save(workspace)
  strays.value = (state.blocks?.blocks ?? []).filter(
    (block: { type: string }) => block.type !== 'gsl_registration',
  ).length

  emit('update:modelValue', workspaceToTree(state))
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

/** Fills the workspace from a tree, without reporting it straight back. */
function load(tree: CompositionTree) {
  if (!Blockly || !workspace) {
    return
  }

  loading = true
  try {
    Blockly.serialization.workspaces.load(treeToWorkspace(tree), workspace)
  } finally {
    loading = false
  }
}

onMounted(async () => {
  const [blockly, { defineBlocks, TOOLBOX }] = await Promise.all([
    import('blockly'),
    import('~/lib/blockly/blocks'),
  ])

  Blockly = blockly
  defineBlocks(blockly, editGear)

  workspace = blockly.inject(host.value!, {
    // Nothing to drag in when the canvas is there to be read, so the toolbox
    // would be a column of blocks that go nowhere.
    ...(props.readonly ? {} : { toolbox: TOOLBOX }),
    // Zelos is the renderer that draws a connection's shape from what it
    // accepts, which is what makes a condition a hexagon and the hole it goes
    // in hexagonal. The rest of its look — chunky, Scratch-like — is the one
    // the design asked for anyway.
    renderer: 'zelos',
    readOnly: props.readonly,
    trashcan: true,
    zoom: { controls: true, wheel: true, startScale: 0.75, minScale: 0.3, maxScale: 2 },
    grid: { spacing: 24, length: 3, colour: '#e6e6ef', snap: true },
    move: { scrollbars: true, drag: true, wheel: true },
  })

  load(props.modelValue)
  workspace.addChangeListener(onWorkspaceChange)

  // Blockly measures its host when it is injected. This one is on a tab, so
  // it can be injected with no size at all and gain one later.
  observer = new ResizeObserver(() => workspace && blockly.svgResize(workspace))
  observer.observe(host.value!)
})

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
  (tree) => {
    if (!Blockly || !workspace) {
      return
    }
    const current = workspaceToTree(Blockly.serialization.workspaces.save(workspace))
    if (JSON.stringify(current) !== JSON.stringify(tree)) {
      load(tree)
    }
  },
)
</script>

<template>
  <div class="flow-canvas">
    <div ref="host" class="flow-canvas-host" />

    <!-- Only worth saying to someone who can act on it; a canvas with nothing
         on it is not shown to a reader in the first place. -->
    <p v-if="!readonly && modelValue.registrations.length === 0" class="flow-canvas-hint">
      Drag a <strong>Registration</strong> in from the left to start: it is the event you are
      dressing for. Stack gear blocks under it, and stacked blocks layer over each other.
    </p>

    <p v-if="strays > 0 && !readonly" class="help is-warning-dark mt-2">
      {{ strays }} {{ strays === 1 ? 'block is' : 'blocks are' }} not under a registration, so
      {{ strays === 1 ? 'it is' : 'they are' }} not part of the flow and will not be saved.
    </p>

    <EditorDialog v-if="editingBlockId" title="Gear set" @done="keepGear" @cancel="discardGear">
      <GearSlotEditor :model-value="editingSlots" @update:model-value="applyGear" />
    </EditorDialog>
  </div>
</template>
