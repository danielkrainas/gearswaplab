<script setup lang="ts">
import {
  EXPRESSION_KINDS,
  GEAR_SLOTS,
  newBranch,
  newExpression,
  newOption,
  newPredicate,
  type GearExpression,
  type GearExpressionKind,
  type GearsetScope,
  type ModeBranch,
  type Predicate,
  type SelectorOption,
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

/* The choosing blocks: options with a priority and an optional condition. */

function updateOption(index: number, partial: Partial<SelectorOption>) {
  if (node.value.kind !== 'choose_first' && node.value.kind !== 'choose_all') {
    return
  }
  patch({
    options: node.value.options.map((option, i) =>
      i === index ? { ...option, ...partial } : option,
    ),
  })
}

function addOption() {
  if (node.value.kind !== 'choose_first' && node.value.kind !== 'choose_all') {
    return
  }
  patch({ options: [...node.value.options, newOption()] })
}

function removeOption(index: number) {
  if (node.value.kind !== 'choose_first' && node.value.kind !== 'choose_all') {
    return
  }
  const options = node.value.options.filter((_, i) => i !== index)
  patch({ options: options.length ? options : [newOption()] })
}

/** An option with no condition always applies; adding one narrows it. */
function setOptionCondition(index: number, when: Predicate | undefined) {
  updateOption(index, { when })
}

function optionKey(option: SelectorOption): string {
  return option.id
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

      <div v-else-if="node.kind === 'named_gearset'">
        <div class="field is-grouped mb-1">
          <div class="control is-expanded">
            <input
              class="input is-small"
              type="text"
              :list="node.scope === 'path' ? undefined : 'known-gearsets'"
              :placeholder="node.scope === 'path' ? 'Path, e.g. weapons.th' : 'Gear set name'"
              aria-label="Gear set"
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
                @change="
                  patch({ scope: ($event.target as HTMLSelectElement).value as GearsetScope })
                "
              >
                <option value="project">This project</option>
                <option value="library">Account library</option>
                <option value="path">Path in sets</option>
              </select>
            </div>
          </div>
        </div>
        <p v-if="node.scope === 'path'" class="is-size-7 has-text-grey">
          A dotted path to any registered set, such as <code>weapons.th</code> or
          <code>util.warp</code>.
        </p>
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
        <PredicateEditor
          class="mb-3"
          :model-value="node.predicate"
          :modes="modes"
          @update:model-value="patch({ predicate: $event })"
        />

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

      <div v-else-if="node.kind === 'choose_first' || node.kind === 'choose_all'">
        <p class="is-size-7 has-text-grey mb-2">
          {{
            node.kind === 'choose_first'
              ? 'The first option that produces gear wins. Options are considered by priority, highest first.'
              : 'Every option that produces gear is layered on, in priority order.'
          }}
        </p>

        <div v-for="(option, index) in node.options" :key="optionKey(option)" class="block-branch">
          <div class="field is-grouped is-align-items-center mb-2">
            <div class="control">
              <span class="button is-small is-static">priority</span>
            </div>
            <div class="control">
              <input
                class="input is-small block-priority"
                type="number"
                aria-label="Priority"
                :value="option.priority"
                @input="
                  updateOption(index, {
                    priority: Number(($event.target as HTMLInputElement).value),
                  })
                "
              >
            </div>
            <div class="control">
              <button
                v-if="!option.when"
                class="button is-small is-light"
                @click="setOptionCondition(index, newPredicate('spell_name'))"
              >
                Add condition
              </button>
              <button
                v-else
                class="button is-small is-light"
                title="This option applies whenever it is reached"
                @click="setOptionCondition(index, undefined)"
              >
                Drop condition
              </button>
            </div>
            <div class="control">
              <button
                class="button is-small is-light"
                title="Remove this option"
                @click="removeOption(index)"
              >
                ✕
              </button>
            </div>
          </div>

          <PredicateEditor
            v-if="option.when"
            class="mb-2"
            :model-value="option.when"
            :modes="modes"
            @update:model-value="setOptionCondition(index, $event)"
          />

          <GearExpressionBlock
            :model-value="option.gear"
            :modes="modes"
            :gearset-names="gearsetNames"
            @update:model-value="updateOption(index, { gear: $event })"
          />
        </div>

        <button class="button is-small is-light" @click="addOption">Add option</button>
      </div>

      <p v-else class="is-size-7 has-text-grey">
        Nothing is equipped for this case, deliberately.
      </p>
    </div>
  </div>
</template>
