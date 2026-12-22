<script setup lang="ts">
/**
 * A key to bind, captured by pressing it rather than typed in Windower's
 * spelling. The value is still that spelling (`^f9` is Ctrl+F9), since it is
 * what the generated file binds; the field shows it the way a player says it.
 */
import { SHORTCUT_MODIFIERS as MODIFIERS, speakShortcut } from '~/lib/shortcut'

const props = defineProps<{ modelValue: string; id?: string }>()
const emit = defineEmits<{ 'update:modelValue': [string] }>()

const listening = ref(false)
const refused = ref('')

/** The keys a bind can name: letters, digits and the function keys. */
function keyName(event: KeyboardEvent): string | null {
  if (/^F([1-9]|1[0-2])$/.test(event.key)) {
    return event.key.toLowerCase()
  }
  const code = event.code
  if (/^Key[A-Z]$/.test(code)) return code.slice(3).toLowerCase()
  if (/^Digit[0-9]$/.test(code)) return code.slice(5)
  return null
}

function onKeydown(event: KeyboardEvent) {
  // Tab still moves on, and Escape still closes the dialog.
  if (event.key === 'Tab' || event.key === 'Escape') return
  event.preventDefault()
  event.stopPropagation()
  if (event.key === 'Backspace' || event.key === 'Delete') {
    refused.value = ''
    emit('update:modelValue', '')
    return
  }
  if (['Control', 'Alt', 'Meta', 'Shift', 'OS'].includes(event.key)) return
  const key = keyName(event)
  if (!key) {
    refused.value = 'Use a letter, a number or F1–F12, with Ctrl, Alt, Win or Shift if you like.'
    return
  }
  refused.value = ''
  const marks = MODIFIERS.filter(([flag]) => event[flag]).map(([, mark]) => mark).join('')
  emit('update:modelValue', marks + key)
}

const spoken = computed(() => speakShortcut(props.modelValue))
</script>

<template>
  <div>
    <div class="field has-addons mb-0">
      <div class="control is-expanded">
        <input
          :id="id"
          class="input is-small shortcut-input"
          :class="{ 'is-focused': listening }"
          type="text"
          readonly
          :value="listening && !spoken ? 'Press a key…' : spoken"
          :placeholder="listening ? 'Press a key…' : 'None: click, then press a key'"
          @focus="listening = true"
          @blur="listening = false; refused = ''"
          @keydown="onKeydown"
        >
      </div>
      <div v-if="modelValue" class="control">
        <button type="button" class="button is-small" title="No shortcut" @click="emit('update:modelValue', '')">Clear</button>
      </div>
    </div>
    <p v-if="refused" class="help is-danger">{{ refused }}</p>
  </div>
</template>
