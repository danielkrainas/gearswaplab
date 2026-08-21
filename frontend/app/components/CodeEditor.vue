<script setup lang="ts">
/**
 * A text area for Lua.
 *
 * There is nothing clever here on purpose: the Lab does not read this code, so
 * it does not colour it, complete it, or check it. What it does do is make it
 * comfortable to type — monospace, tabs that indent instead of leaving the
 * field, and room to see what you are writing.
 */
const props = defineProps<{ modelValue: string }>()
const emit = defineEmits<{ 'update:modelValue': [string] }>()

const area = ref<HTMLTextAreaElement | null>(null)

onMounted(() => area.value?.focus())

function onInput(event: Event) {
  emit('update:modelValue', (event.target as HTMLTextAreaElement).value)
}

/**
 * Tab indents rather than moving on. A text area that swallows Tab is a trap
 * for anyone reaching for the next control, so Escape first, then Tab, still
 * leaves — the dialog closes on Escape anyway.
 */
function onTab(event: KeyboardEvent) {
  const field = event.target as HTMLTextAreaElement
  event.preventDefault()

  const { selectionStart, selectionEnd, value } = field
  const next = `${value.slice(0, selectionStart)}  ${value.slice(selectionEnd)}`
  emit('update:modelValue', next)

  // Vue writes the value back on the next tick, and the caret goes with it.
  nextTick(() => {
    field.selectionStart = field.selectionEnd = selectionStart + 2
  })
}
</script>

<template>
  <div>
    <textarea
      ref="area"
      class="textarea code-editor"
      spellcheck="false"
      autocapitalize="off"
      autocomplete="off"
      rows="16"
      placeholder="-- Lua, written into the file as it stands."
      :value="props.modelValue"
      @input="onInput"
      @keydown.tab="onTab"
    />
    <p class="help">
      Written into the generated file exactly as it is here. Nothing in it is
      read or checked by the Lab.
    </p>
  </div>
</template>
