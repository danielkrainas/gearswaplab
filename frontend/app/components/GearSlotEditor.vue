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
 */
const props = defineProps<{ modelValue: SlotMap }>()
const emit = defineEmits<{ 'update:modelValue': [SlotMap] }>()

const tab = ref<'visual' | 'lua'>('visual')
const draft = ref('')
const luaError = ref('')

/** Slots this editor knows about, plus any others the set already carries. */
const slots = computed(() => {
  const extra = Object.keys(props.modelValue).filter(
    (slot) => !GEAR_SLOTS.includes(slot as (typeof GEAR_SLOTS)[number]),
  )
  return [...GEAR_SLOTS, ...extra.sort()]
})

const filledCount = computed(() => Object.keys(props.modelValue).length)

function itemName(slot: string): string {
  return props.modelValue[slot]?.name ?? ''
}

function augmentsFor(slot: string): string[] {
  return props.modelValue[slot]?.augments ?? []
}

/**
 * Renaming keeps everything else about the item — augments, bag, priority —
 * because those came from somewhere and the visual tab is not where they are
 * edited. Emptying the name removes the slot.
 *
 * The name is stored as typed. Trimming here would eat the space in "Volte
 * Cap" as it is being typed; whitespace is tidied when the tree is saved.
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
  draft.value = formatLuaSlots(props.modelValue, GEAR_SLOTS)
  luaError.value = ''
  tab.value = 'lua'
}

function applyLua() {
  try {
    emit('update:modelValue', parseLuaSlots(draft.value))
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
      <div class="columns is-multiline is-mobile is-variable is-1">
        <div v-for="slot in slots" :key="slot" class="column is-6">
          <div class="field">
            <label class="label is-small mb-1" :for="`${slot}-input`">
              {{ slot.replace('_', ' ') }}
              <span v-if="augmentsFor(slot).length" class="tag is-info is-light ml-1">
                {{ augmentsFor(slot).length }} aug
              </span>
            </label>
            <div class="control">
              <input
                :id="`${slot}-input`"
                class="input is-small"
                type="text"
                :value="itemName(slot)"
                placeholder="—"
                @input="setItemName(slot, ($event.target as HTMLInputElement).value)"
              >
            </div>
          </div>
        </div>
      </div>

      <div class="is-flex is-justify-content-space-between is-align-items-center mt-2">
        <p class="is-size-7 has-text-grey">
          {{ filledCount }} {{ filledCount === 1 ? 'slot' : 'slots' }} filled. Augments are
          edited on the Lua tab.
        </p>
        <button v-if="filledCount" class="button is-small is-light" @click="clearAll">
          Clear
        </button>
      </div>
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
