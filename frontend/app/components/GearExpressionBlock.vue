<script setup lang="ts">
import {
  EXPRESSION_KINDS,
  GEAR_SLOTS,
  PREDICATE_KINDS,
  newBranch,
  newExpression,
  newPredicate,
  type GearExpression,
  type GearExpressionKind,
  type ModeBranch,
  type Predicate,
  type PredicateKind,
} from '~/lib/tree'

/**
 * One gear expression block, and — through itself — everything nested under
 * it. A block owns nothing: it renders the node it is given and emits the
 * node it should become, so the whole tree stays one value the page can save,
 * compare against what was loaded, and eventually undo.
 */
const props = defineProps<{
  modelValue: GearExpression
  /** Modes defined on the project, for the blocks that branch on one. */
  modes: { name: string; values: string[] }[]
  /** Named gearsets that can be referenced by name. */
  gearsetNames: string[]
  /** Whether this block can be taken out of its parent. */
  removable?: boolean
  /** Label for what this block is to its parent, e.g. "then" or "Normal". */
  role?: string
}>()

const emit = defineEmits<{ 'update:modelValue': [GearExpression]; remove: [] }>()

const node = computed(() => props.modelValue)

/** Whether this block's gear is open in the editing dialog. */
const editingGear = ref(false)

/**
 * What an inline set is, at a glance. The block shows this rather than the
 * whole slot list: a tree is read for its shape, and sixteen inputs inside
 * every leaf is not a shape anyone can read.
 */
const gearSummary = computed(() => {
  if (node.value.kind !== 'gearset') {
    return ''
  }

  const filled = Object.keys(node.value.slots)
  if (filled.length === 0) {
    return 'No gear yet'
  }

  const ordered = [
    ...GEAR_SLOTS.filter((slot) => filled.includes(slot)),
    ...filled.filter((slot) => !GEAR_SLOTS.includes(slot as (typeof GEAR_SLOTS)[number])).sort(),
  ]
  const shown = ordered.slice(0, 5).map((slot) => slot.replace(/_/g, ' ')).join(', ')
  const count = `${filled.length} ${filled.length === 1 ? 'slot' : 'slots'}`

  return ordered.length > 5 ? `${count} — ${shown}, …` : `${count} — ${shown}`
})

/** The dialog is titled by the block's note when it has one. */
const gearTitle = computed(() => node.value.description?.trim() || 'Gear set')

/** Values of the mode a mode switch branches on, when that mode is known. */
const branchValues = computed(() => {
  if (node.value.kind !== 'mode_switch') {
    return []
  }
  const name = node.value.mode
  return props.modes.find((mode) => mode.name === name)?.values ?? []
})

const predicateModeValues = computed(() => {
  if (node.value.kind !== 'when' || node.value.predicate.kind !== 'mode_is') {
    return []
  }
  const name = node.value.predicate.mode
  return props.modes.find((mode) => mode.name === name)?.values ?? []
})

function patch(partial: Record<string, unknown>) {
  emit('update:modelValue', { ...node.value, ...partial } as GearExpression)
}

/**
 * Changing what a block is keeps its identity and its note: the block is
 * still the same one in the tree, being asked to do something else.
 */
function changeKind(kind: GearExpressionKind) {
  if (kind === node.value.kind) {
    return
  }
  emit('update:modelValue', {
    ...newExpression(kind),
    id: node.value.id,
    description: node.value.description,
  })
}

/** Stored as typed; whitespace is tidied when the tree is saved. */
function setDescription(value: string) {
  patch({ description: value === '' ? undefined : value })
}

function updateBranch(index: number, gear: GearExpression) {
  if (node.value.kind !== 'mode_switch') {
    return
  }
  const branches = node.value.branches.map((branch, i) => (i === index ? { ...branch, gear } : branch))
  patch({ branches })
}

function setBranchValue(index: number, value: string) {
  if (node.value.kind !== 'mode_switch') {
    return
  }
  const branches = node.value.branches.map((branch, i) =>
    i === index ? { ...branch, value } : branch,
  )
  patch({ branches })
}

function addBranch() {
  if (node.value.kind !== 'mode_switch') {
    return
  }
  patch({ branches: [...node.value.branches, newBranch()] })
}

function removeBranch(index: number) {
  if (node.value.kind !== 'mode_switch') {
    return
  }
  const branches = node.value.branches.filter((_, i) => i !== index)
  patch({ branches: branches.length ? branches : [newBranch()] })
}

function branchKey(branch: ModeBranch): string {
  return branch.id
}

function updateItem(index: number, gear: GearExpression) {
  if (node.value.kind !== 'combine') {
    return
  }
  patch({ items: node.value.items.map((item, i) => (i === index ? gear : item)) })
}

function addItem() {
  if (node.value.kind !== 'combine') {
    return
  }
  patch({ items: [...node.value.items, newExpression('gearset')] })
}

function removeItem(index: number) {
  if (node.value.kind !== 'combine') {
    return
  }
  const items = node.value.items.filter((_, i) => i !== index)
  patch({ items: items.length ? items : [newExpression('gearset')] })
}

function changePredicateKind(kind: PredicateKind) {
  patch({ predicate: newPredicate(kind) })
}

function patchPredicate(partial: Record<string, unknown>) {
  if (node.value.kind !== 'when') {
    return
  }
  patch({ predicate: { ...node.value.predicate, ...partial } as Predicate })
}
</script>

<template>
  <div class="block-node" :class="`is-${node.kind}`">
    <div class="block-node-head">
      <span v-if="role" class="tag is-light mr-2">{{ role }}</span>

      <div class="select is-small">
        <select
          :value="node.kind"
          aria-label="Block type"
          @change="changeKind(($event.target as HTMLSelectElement).value as GearExpressionKind)"
        >
          <option v-for="kind in EXPRESSION_KINDS" :key="kind.value" :value="kind.value">
            {{ kind.label }}
          </option>
        </select>
      </div>

      <input
        class="input is-small block-node-note"
        type="text"
        placeholder="Note (becomes a Lua comment)"
        :value="node.description ?? ''"
        @input="setDescription(($event.target as HTMLInputElement).value)"
      >

      <button
        v-if="removable"
        class="button is-small is-light"
        title="Remove this block"
        @click="emit('remove')"
      >
        ✕
      </button>
    </div>

    <div class="block-node-body">
      <!--
        The summary and its dialog are one branch of this chain, not two: a
        second element between the branches would break the v-else that
        follows.
      -->
      <div v-if="node.kind === 'gearset'">
        <div class="is-flex is-align-items-center is-justify-content-space-between">
          <p class="is-size-7 has-text-grey">{{ gearSummary }}</p>
          <button class="button is-small is-light" @click="editingGear = true">Edit gear</button>
        </div>

        <EditorDialog v-if="editingGear" :title="gearTitle" @close="editingGear = false">
          <GearSlotEditor
            :model-value="node.slots"
            @update:model-value="patch({ slots: $event })"
          />
        </EditorDialog>
      </div>

      <div v-else-if="node.kind === 'named_gearset'" class="field is-grouped">
        <div class="control is-expanded">
          <input
            class="input is-small"
            type="text"
            list="known-gearsets"
            placeholder="Gear set name"
            :value="node.name"
            @input="patch({ name: ($event.target as HTMLInputElement).value })"
          >
          <datalist id="known-gearsets">
            <option v-for="name in gearsetNames" :key="name" :value="name" />
          </datalist>
        </div>
        <div class="control">
          <div class="select is-small">
            <select
              :value="node.scope"
              aria-label="Where the set is defined"
              @change="patch({ scope: ($event.target as HTMLSelectElement).value })"
            >
              <option value="project">This project</option>
              <option value="library">Account library</option>
            </select>
          </div>
        </div>
      </div>

      <div v-else-if="node.kind === 'mode_switch'">
        <div class="field is-horizontal">
          <div class="field-label is-small">
            <label class="label">Mode</label>
          </div>
          <div class="field-body">
            <div class="control">
              <input
                class="input is-small"
                type="text"
                list="known-modes"
                placeholder="Mode name"
                :value="node.mode"
                @input="patch({ mode: ($event.target as HTMLInputElement).value })"
              >
              <datalist id="known-modes">
                <option v-for="mode in modes" :key="mode.name" :value="mode.name" />
              </datalist>
            </div>
          </div>
        </div>

        <div v-for="(branch, index) in node.branches" :key="branchKey(branch)" class="block-branch">
          <div class="field has-addons mb-2">
            <div class="control is-expanded">
              <input
                class="input is-small"
                type="text"
                list="known-mode-values"
                placeholder="Mode value"
                :value="branch.value"
                @input="setBranchValue(index, ($event.target as HTMLInputElement).value)"
              >
              <datalist id="known-mode-values">
                <option v-for="value in branchValues" :key="value" :value="value" />
              </datalist>
            </div>
            <div class="control">
              <button class="button is-small is-light" @click="removeBranch(index)">✕</button>
            </div>
          </div>

          <GearExpressionBlock
            :model-value="branch.gear"
            :modes="modes"
            :gearset-names="gearsetNames"
            @update:model-value="updateBranch(index, $event)"
          />
        </div>

        <button class="button is-small is-light" @click="addBranch">Add branch</button>
      </div>

      <div v-else-if="node.kind === 'when'">
        <div class="field is-grouped mb-3">
          <div class="control">
            <div class="select is-small">
              <select
                :value="node.predicate.kind"
                aria-label="Condition"
                @change="
                  changePredicateKind(($event.target as HTMLSelectElement).value as PredicateKind)
                "
              >
                <option v-for="kind in PREDICATE_KINDS" :key="kind.value" :value="kind.value">
                  {{ kind.label }}
                </option>
              </select>
            </div>
          </div>

          <template v-if="node.predicate.kind === 'mode_is'">
            <div class="control">
              <input
                class="input is-small"
                type="text"
                list="known-modes"
                placeholder="Mode"
                :value="node.predicate.mode"
                @input="patchPredicate({ mode: ($event.target as HTMLInputElement).value })"
              >
            </div>
            <div class="control">
              <input
                class="input is-small"
                type="text"
                list="known-predicate-values"
                placeholder="Value"
                :value="node.predicate.value"
                @input="patchPredicate({ value: ($event.target as HTMLInputElement).value })"
              >
              <datalist id="known-predicate-values">
                <option v-for="value in predicateModeValues" :key="value" :value="value" />
              </datalist>
            </div>
          </template>

          <div v-else-if="node.predicate.kind === 'buff_active'" class="control is-expanded">
            <input
              class="input is-small"
              type="text"
              placeholder="Buff, e.g. Aftermath"
              :value="node.predicate.buff"
              @input="patchPredicate({ buff: ($event.target as HTMLInputElement).value })"
            >
          </div>

          <div v-else class="control is-expanded">
            <input
              class="input is-small"
              type="text"
              placeholder="Status, e.g. Engaged"
              :value="node.predicate.status"
              @input="patchPredicate({ status: ($event.target as HTMLInputElement).value })"
            >
          </div>
        </div>

        <GearExpressionBlock
          :model-value="node.then"
          :modes="modes"
          :gearset-names="gearsetNames"
          role="then"
          @update:model-value="patch({ then: $event })"
        />

        <GearExpressionBlock
          v-if="node.otherwise"
          class="mt-3"
          :model-value="node.otherwise"
          :modes="modes"
          :gearset-names="gearsetNames"
          role="otherwise"
          removable
          @update:model-value="patch({ otherwise: $event })"
          @remove="patch({ otherwise: undefined })"
        />
        <button
          v-else
          class="button is-small is-light mt-3"
          @click="patch({ otherwise: newExpression('gearset') })"
        >
          Add otherwise
        </button>
      </div>

      <div v-else-if="node.kind === 'combine'">
        <GearExpressionBlock
          v-for="(item, index) in node.items"
          :key="item.id"
          class="mb-3"
          :model-value="item"
          :modes="modes"
          :gearset-names="gearsetNames"
          :role="index === 0 ? 'base' : `layer ${index}`"
          removable
          @update:model-value="updateItem(index, $event)"
          @remove="removeItem(index)"
        />
        <button class="button is-small is-light" @click="addItem">Add layer</button>
      </div>

      <p v-else class="is-size-7 has-text-grey">
        Nothing is equipped for this case, deliberately.
      </p>
    </div>
  </div>
</template>
