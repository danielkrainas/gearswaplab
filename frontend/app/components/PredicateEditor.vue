<script setup lang="ts">
import {
  COMPARISON_OPS,
  PREDICATE_KINDS,
  PREDICATE_SECTIONS,
  isPredicateGroup,
  newId,
  newPredicate,
  predicateDescriptor,
  type ComparisonOp,
  type FlagPredicate,
  type ListPredicate,
  type ModePredicate,
  type Predicate,
  type PredicateGroup,
  type PredicateKind,
  type StatPredicate,
  type TextPredicate,
} from '~/lib/tree'

/**
 * One condition, and — through itself — everything nested under it.
 *
 * A condition is a tree because the framework's is: tests default to all
 * having to hold, `any` switches that around, and groups nest. The picker
 * offers `All of…` and `Any of…` alongside the tests themselves, so turning
 * one condition into two is choosing a kind rather than finding a new control.
 */
const props = defineProps<{
  modelValue: Predicate
  /** Modes defined on the project, for the condition that branches on one. */
  modes: { name: string; values: string[] }[]
  /** Whether this condition can be taken out of its group. */
  removable?: boolean
}>()

const emit = defineEmits<{ 'update:modelValue': [Predicate]; remove: [] }>()

const node = computed(() => props.modelValue)
const descriptor = computed(() => predicateDescriptor(node.value.kind))

/** The picker, grouped so twenty conditions stay findable. */
const sections = computed(() =>
  PREDICATE_SECTIONS.map((section) => ({
    label: section,
    kinds: PREDICATE_KINDS.filter((entry) => entry.section === section),
  })),
)

const group = computed(() => (isPredicateGroup(node.value) ? (node.value as PredicateGroup) : null))
const text = computed(() => node.value as TextPredicate)
const list = computed(() => node.value as ListPredicate)
const flag = computed(() => node.value as FlagPredicate)
const stat = computed(() => node.value as StatPredicate)
const mode = computed(() => node.value as ModePredicate)

const isText = computed(() => 'value' in node.value && typeof node.value.value === 'string')
const isList = computed(() => 'values' in node.value)
const isFlag = computed(() => 'value' in node.value && typeof node.value.value === 'boolean')
const isStat = computed(() => 'op' in node.value)
const isMode = computed(() => node.value.kind === 'mode_is')

/** A list is edited as text; commas are how anyone would type one anyway. */
const listText = computed(() => list.value.values.join(', '))

/** The values of the mode this condition names, when it is one we know. */
const modeValues = computed(() => {
  if (!isMode.value) {
    return []
  }
  const name = mode.value.mode
  return props.modes.find((entry) => entry.name === name)?.values ?? []
})

function patch(partial: Record<string, unknown>) {
  emit('update:modelValue', { ...node.value, ...partial } as Predicate)
}

/** Changing what a condition asks keeps its place in the tree, not its fields. */
function changeKind(kind: PredicateKind) {
  if (kind === node.value.kind) {
    return
  }
  emit('update:modelValue', { ...newPredicate(kind), id: node.value.id })
}

function setList(value: string) {
  patch({ values: value.split(',').map((entry) => entry.trimStart()) })
}

function updateTest(index: number, test: Predicate) {
  if (!group.value) {
    return
  }
  patch({ tests: group.value.tests.map((entry, i) => (i === index ? test : entry)) })
}

function addTest() {
  if (!group.value) {
    return
  }
  patch({ tests: [...group.value.tests, newPredicate('spell_name')] })
}

function removeTest(index: number) {
  if (!group.value) {
    return
  }
  const tests = group.value.tests.filter((_, i) => i !== index)
  // A group of nothing is true of everything, which is never what was meant.
  patch({ tests: tests.length ? tests : [newPredicate('spell_name')] })
}

/** Keys for the group's rows; a condition carries its own id. */
function testKey(test: Predicate): string {
  return test.id || newId()
}
</script>

<template>
  <div class="predicate" :class="{ 'is-group': group }">
    <div class="predicate-head">
      <div class="select is-small">
        <select
          :value="node.kind"
          aria-label="Condition"
          @change="changeKind(($event.target as HTMLSelectElement).value as PredicateKind)"
        >
          <optgroup v-for="section in sections" :key="section.label" :label="section.label">
            <option v-for="entry in section.kinds" :key="entry.value" :value="entry.value">
              {{ entry.label }}
            </option>
          </optgroup>
        </select>
      </div>

      <!-- One name: a spell, a buff, an element, a phase. -->
      <input
        v-if="isText"
        class="input is-small predicate-value"
        type="text"
        :list="descriptor?.suggestions ? `suggestions-${node.kind}` : undefined"
        :placeholder="descriptor?.hint ?? 'Name'"
        :aria-label="descriptor?.label"
        :value="text.value"
        @input="patch({ value: ($event.target as HTMLInputElement).value })"
      >

      <!-- A list of names, any of which matches. -->
      <input
        v-else-if="isList"
        class="input is-small predicate-value"
        type="text"
        :placeholder="`${descriptor?.hint ?? 'Name'}, and others, comma separated`"
        :aria-label="descriptor?.label"
        :value="listText"
        @input="setList(($event.target as HTMLInputElement).value)"
      >

      <!-- True or false about the world. -->
      <div v-else-if="isFlag" class="select is-small">
        <select
          :aria-label="descriptor?.label"
          :value="flag.value ? 'yes' : 'no'"
          @change="patch({ value: ($event.target as HTMLSelectElement).value === 'yes' })"
        >
          <option value="yes">yes</option>
          <option value="no">no</option>
        </select>
      </div>

      <!-- A percentage, or TP, against a comparison. -->
      <template v-else-if="isStat">
        <div class="select is-small">
          <select
            aria-label="Comparison"
            :value="stat.op"
            @change="patch({ op: ($event.target as HTMLSelectElement).value as ComparisonOp })"
          >
            <option v-for="op in COMPARISON_OPS" :key="op.value" :value="op.value">
              {{ op.label }}
            </option>
          </select>
        </div>
        <input
          class="input is-small predicate-number"
          type="number"
          :aria-label="descriptor?.label"
          :value="stat.value"
          @input="patch({ value: Number(($event.target as HTMLInputElement).value) })"
        >
      </template>

      <!-- A mode, and the value it holds. -->
      <template v-else-if="isMode">
        <input
          class="input is-small predicate-value"
          type="text"
          list="known-modes"
          placeholder="Mode"
          aria-label="Mode"
          :value="mode.mode"
          @input="patch({ mode: ($event.target as HTMLInputElement).value })"
        >
        <input
          class="input is-small predicate-value"
          type="text"
          list="known-mode-is-values"
          placeholder="Value"
          aria-label="Value"
          :value="mode.value"
          @input="patch({ value: ($event.target as HTMLInputElement).value })"
        >
        <datalist id="known-mode-is-values">
          <option v-for="value in modeValues" :key="value" :value="value" />
        </datalist>
      </template>

      <button
        v-if="removable"
        class="button is-small is-light"
        title="Remove this condition"
        @click="emit('remove')"
      >
        ✕
      </button>

      <datalist v-if="descriptor?.suggestions" :id="`suggestions-${node.kind}`">
        <option v-for="value in descriptor.suggestions" :key="value" :value="value" />
      </datalist>
    </div>

    <div v-if="group" class="predicate-tests">
      <PredicateEditor
        v-for="(test, index) in group.tests"
        :key="testKey(test)"
        class="mb-2"
        :model-value="test"
        :modes="modes"
        removable
        @update:model-value="updateTest(index, $event)"
        @remove="removeTest(index)"
      />

      <button class="button is-small is-light" @click="addTest">Add condition</button>
    </div>
  </div>
</template>
