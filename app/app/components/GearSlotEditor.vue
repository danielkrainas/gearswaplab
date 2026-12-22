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
 * The slot list shows all sixteen slots, in the order the equipment screen
 * lists them, so filling a set is typing into the boxes that matter and
 * leaving the rest blank: a blank slot is simply not part of the set.
 */
const props = defineProps<{ modelValue: SlotMap }>()
const emit = defineEmits<{ 'update:modelValue': [SlotMap] }>()

const tab = ref<'visual' | 'lua'>('visual')
const draft = ref('')
const luaError = ref('')

/** Every slot, plus any a pasted set names that this editor doesn't list. */
const allSlots = computed(() => {
  const extra = Object.keys(props.modelValue)
    .filter((slot) => !GEAR_SLOTS.includes(slot as (typeof GEAR_SLOTS)[number]))
    .sort()
  return [...GEAR_SLOTS, ...extra]
})

const filledCount = computed(() => Object.keys(props.modelValue).length)

/** "left_ear" as the equipment screen says it: "Left ear". */
function label(slot: string): string {
  const words = slot.replace(/_/g, ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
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
  } else {
    next[slot] = { ...next[slot], name }
  }
  emit('update:modelValue', next)
}

function clearAll() {
  emit('update:modelValue', {})
}

function showLua() {
  if (tab.value === 'lua') {
    return
  }
  draft.value = formatLuaSlots(props.modelValue, GEAR_SLOTS)
  luaError.value = ''
  tab.value = 'lua'
}

function applyLua(): boolean {
  try {
    // The pasted table is the whole set, so half-typed rows go with the old one.
    emit('update:modelValue', parseLuaSlots(draft.value))
    luaError.value = ''
    tab.value = 'visual'
    return true
  } catch (error) {
    luaError.value = error instanceof Error ? error.message : 'Could not read that table'
    return false
  }
}

/** Whether the Lua tab holds text that hasn't been handed over yet. */
function luaPending(): boolean {
  return tab.value === 'lua' && draft.value !== formatLuaSlots(props.modelValue, GEAR_SLOTS)
}

/** Back to the slot list, taking what was typed on the Lua tab with it. */
function showSlots() {
  if (!luaPending() || applyLua()) {
    tab.value = 'visual'
  }
}

/**
 * Hands over a table still sitting on the Lua tab, for a dialog about to keep
 * the set: someone who pasted an export and pressed Keep changes meant to keep
 * it. False when it doesn't read as a table, with the reason shown, so the
 * dialog can stay open rather than quietly keep the old gear.
 */
function commit(): boolean {
  return !luaPending() || applyLua()
}

defineExpose({ commit })
</script>

<template>
  <div class="gear-editor">
    <div class="tabs is-small is-boxed mb-2">
      <ul>
        <li :class="{ 'is-active': tab === 'visual' }">
          <a @click.prevent="showSlots">Slots</a>
        </li>
        <li :class="{ 'is-active': tab === 'lua' }">
          <a @click.prevent="showLua">Lua table</a>
        </li>
      </ul>
    </div>

    <div v-if="tab === 'visual'">
      <div class="gear-slot-grid">
        <div v-for="slot in allSlots" :key="slot" class="field has-addons mb-0">
          <p class="control">
            <label class="button is-small is-static gear-slot-label" :for="`slot-${slot}`">{{ label(slot) }}</label>
          </p>
          <p class="control is-expanded">
            <input
              :id="`slot-${slot}`"
              class="input is-small"
              type="text"
              :value="itemName(slot)"
              placeholder="—"
              @input="setItemName(slot, ($event.target as HTMLInputElement).value)"
            >
          </p>
          <p v-if="augmentsFor(slot).length" class="control">
            <span class="button is-small is-static" :title="augmentsFor(slot).join(', ')">
              {{ augmentsFor(slot).length }} aug
            </span>
          </p>
        </div>
      </div>

      <div class="is-flex is-justify-content-space-between is-align-items-center mt-3">
        <p class="is-size-7 has-text-grey">
          Already wearing this set in game? Type <code>//gs export</code>, then paste the file's
          contents on the <a href="#" @click.prevent="showLua">Lua table</a> tab. Augments come with it.
        </p>
        <div class="is-flex is-align-items-center is-flex-shrink-0 ml-3">
          <span class="is-size-7 has-text-grey mr-2">
            {{ filledCount }} of {{ GEAR_SLOTS.length }} filled
          </span>
          <button v-if="filledCount" class="button is-small is-light" @click="clearAll">
            Clear
          </button>
        </div>
      </div>
    </div>

    <div v-else>
      <div class="field">
        <div class="control">
          <LuaInput v-model="draft" :rows="10" small label="Gear as a Lua table" />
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
