<script setup lang="ts">
import { formatLuaSlots, parseLuaSlots } from '~/lib/lua'
import { GEAR_SLOTS, type SlotMap } from '~/lib/tree'

/**
 * The two-tab gear editor: a friendly slot list, and the raw Lua table so the
 * output of `//gs export` can be pasted straight in.
 *
 * The two tabs are views of the same set, not two sets. The Lua tab holds its
 * own draft text while it is being edited — reformatting on every keystroke
 * would fight whoever is typing — and hands it over only when it parses.
 *
 * The slot list shows the slots the set fills, not all sixteen. Most sets
 * touch a handful, and a column of empty boxes buries the ones that matter.
 */
const props = defineProps<{ modelValue: SlotMap }>()
const emit = defineEmits<{ 'update:modelValue': [SlotMap] }>()

const tab = ref<'visual' | 'lua'>('visual')
const draft = ref('')
const luaError = ref('')

/**
 * Slots that have been added but hold nothing yet, and slots whose name has
 * been emptied. They have no place in the set — an item without a name is not
 * an item — so they live here until they are filled, and the row stays put
 * meanwhile instead of vanishing mid-edit.
 */
const pending = ref<string[]>([])

/** Which slot the add control will add. */
const slotToAdd = ref('')

/** The rows on show: what the set fills, plus what is waiting to be filled. */
const visibleSlots = computed(() => {
  const shown = new Set([...Object.keys(props.modelValue), ...pending.value])
  const known = GEAR_SLOTS.filter((slot) => shown.has(slot))
  // A pasted set can carry slot names this editor does not list; they are
  // still the set's, so they show after the ones it knows, in a stable order.
  const extra = [...shown]
    .filter((slot) => !GEAR_SLOTS.includes(slot as (typeof GEAR_SLOTS)[number]))
    .sort()

  return [...known, ...extra]
})

/** Slots not on show yet, which is what the add control can offer. */
const addableSlots = computed(() => GEAR_SLOTS.filter((slot) => !visibleSlots.value.includes(slot)))

const filledCount = computed(() => Object.keys(props.modelValue).length)

// Keep the add control pointing at something addable, so it is one click when
// the next slot down the list is the wanted one.
watchEffect(() => {
  if (!addableSlots.value.includes(slotToAdd.value as (typeof GEAR_SLOTS)[number])) {
    slotToAdd.value = addableSlots.value[0] ?? ''
  }
})

function label(slot: string): string {
  return slot.replace(/_/g, ' ')
}

function itemName(slot: string): string {
  return props.modelValue[slot]?.name ?? ''
}

function augmentsFor(slot: string): string[] {
  return props.modelValue[slot]?.augments ?? []
}

/**
 * Renaming keeps everything else about the item — augments, bag, priority —
 * because those came from somewhere and the visual tab is not where they are
 * edited. Emptying the name empties the slot without taking the row away.
 *
 * The name is stored as typed. Trimming here would eat the space in "Volte
 * Cap" as it is being typed; whitespace is tidied when the set is saved.
 */
function setItemName(slot: string, name: string) {
  const next: SlotMap = { ...props.modelValue }

  if (name.trim() === '') {
    delete next[slot]
    if (!pending.value.includes(slot)) {
      pending.value = [...pending.value, slot]
    }
  } else {
    next[slot] = { ...next[slot], name }
  }
  emit('update:modelValue', next)
}

function addSlot() {
  const slot = slotToAdd.value
  if (slot === '' || visibleSlots.value.includes(slot)) {
    return
  }
  pending.value = [...pending.value, slot]
}

function removeSlot(slot: string) {
  pending.value = pending.value.filter((entry) => entry !== slot)

  if (props.modelValue[slot]) {
    const next: SlotMap = { ...props.modelValue }
    delete next[slot]
    emit('update:modelValue', next)
  }
}

function clearAll() {
  pending.value = []
  emit('update:modelValue', {})
}

function showLua() {
  draft.value = formatLuaSlots(props.modelValue, GEAR_SLOTS)
  luaError.value = ''
  tab.value = 'lua'
}

function applyLua() {
  try {
    // The pasted table is the whole set, so half-typed rows go with the old one.
    emit('update:modelValue', parseLuaSlots(draft.value))
    pending.value = []
    luaError.value = ''
    tab.value = 'visual'
  } catch (error) {
    luaError.value = error instanceof Error ? error.message : 'Could not read that table'
  }
}
</script>

<template>
  <div class="gear-editor">
    <div class="tabs is-small is-boxed mb-2">
      <ul>
        <li :class="{ 'is-active': tab === 'visual' }">
          <a @click.prevent="tab = 'visual'">Slots</a>
        </li>
        <li :class="{ 'is-active': tab === 'lua' }">
          <a @click.prevent="showLua">Lua table</a>
        </li>
      </ul>
    </div>

    <div v-if="tab === 'visual'">
      <p v-if="visibleSlots.length === 0" class="is-size-7 has-text-grey mb-2">
        No slots yet. Add the ones this set fills, or paste a set on the Lua tab.
      </p>

      <div v-for="slot in visibleSlots" :key="slot" class="field has-addons mb-1">
        <p class="control">
          <span class="button is-small is-static gear-slot-label">{{ label(slot) }}</span>
        </p>
        <p class="control is-expanded">
          <input
            class="input is-small"
            type="text"
            :value="itemName(slot)"
            :aria-label="label(slot)"
            placeholder="Item name"
            @input="setItemName(slot, ($event.target as HTMLInputElement).value)"
          >
        </p>
        <p v-if="augmentsFor(slot).length" class="control">
          <span
            class="button is-small is-static"
            :title="augmentsFor(slot).join(', ')"
          >
            {{ augmentsFor(slot).length }} aug
          </span>
        </p>
        <p class="control">
          <button
            class="button is-small"
            :title="`Remove ${label(slot)}`"
            @click="removeSlot(slot)"
          >
            ✕
          </button>
        </p>
      </div>

      <div class="is-flex is-justify-content-space-between is-align-items-center mt-3">
        <div class="field has-addons mb-0">
          <p class="control">
            <span class="select is-small">
              <select v-model="slotToAdd" aria-label="Slot to add" :disabled="addableSlots.length === 0">
                <option v-for="slot in addableSlots" :key="slot" :value="slot">
                  {{ label(slot) }}
                </option>
              </select>
            </span>
          </p>
          <p class="control">
            <button
              class="button is-small is-primary is-light"
              title="Add this slot"
              :disabled="slotToAdd === ''"
              @click="addSlot"
            >
              +
            </button>
          </p>
        </div>

        <div class="is-flex is-align-items-center">
          <span class="is-size-7 has-text-grey mr-2">
            {{ filledCount }} {{ filledCount === 1 ? 'slot' : 'slots' }} filled
          </span>
          <button v-if="filledCount" class="button is-small is-light" @click="clearAll">
            Clear
          </button>
        </div>
      </div>

      <p class="is-size-7 has-text-grey mt-2">Augments are edited on the Lua tab.</p>
    </div>

    <div v-else>
      <div class="field">
        <div class="control">
          <textarea
            v-model="draft"
            class="textarea is-small is-family-code"
            rows="10"
            spellcheck="false"
            aria-label="Gear as a Lua table"
          />
        </div>
      </div>

      <p v-if="luaError" class="help is-danger" role="alert">{{ luaError }}</p>
      <p v-else class="help">
        Paste the output of <code>//gs export</code>; the assignment in front of the table is
        ignored.
      </p>

      <div class="buttons are-small mt-2">
        <button class="button is-primary is-light" @click="applyLua">Apply to slots</button>
        <button class="button is-light" @click="tab = 'visual'">Cancel</button>
      </div>
    </div>
  </div>
</template>
