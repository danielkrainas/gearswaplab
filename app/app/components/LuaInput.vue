<script setup lang="ts">
import { highlightLua } from '~/lib/lua-highlight'

/**
 * A text area for Lua, coloured as it is typed.
 *
 * The typing happens in an ordinary text area, so selection, undo, paste and
 * the caret all behave as they do everywhere else. Its text is made
 * transparent, and the same text, coloured, is drawn underneath in the very
 * same place: same font, same padding, scrolled together. Lines don't wrap,
 * so the two can never fall out of step on a long line.
 */
const props = withDefaults(
  defineProps<{
    modelValue: string
    rows?: number
    placeholder?: string
    label?: string
    small?: boolean
    /** Tab indents instead of moving to the next control. */
    tabIndents?: boolean
    autofocus?: boolean
  }>(),
  { rows: 10, placeholder: '', label: undefined, small: false, tabIndents: false, autofocus: false },
)
const emit = defineEmits<{ 'update:modelValue': [string] }>()

const area = ref<HTMLTextAreaElement | null>(null)
const layer = ref<HTMLElement | null>(null)

/** A trailing newline needs something after it, or the last line isn't drawn. */
const html = computed(() => `${highlightLua(props.modelValue)}\n `)

/** The text area's own metrics, copied onto the layer so the two line up. */
const MIRRORED = [
  'fontFamily', 'fontSize', 'fontWeight', 'lineHeight', 'letterSpacing', 'tabSize',
  'paddingTop', 'paddingRight', 'paddingBottom', 'paddingLeft',
  'borderTopWidth', 'borderRightWidth', 'borderBottomWidth', 'borderLeftWidth',
] as const

function mirror() {
  if (!area.value || !layer.value) return
  const style = getComputedStyle(area.value)
  for (const property of MIRRORED) {
    layer.value.style[property] = style[property]
  }
  syncScroll()
}

function syncScroll() {
  if (!area.value || !layer.value) return
  layer.value.scrollTop = area.value.scrollTop
  layer.value.scrollLeft = area.value.scrollLeft
}

function onInput(event: Event) {
  emit('update:modelValue', (event.target as HTMLTextAreaElement).value)
  nextTick(syncScroll)
}

/**
 * Tab indents rather than moving on, where that is asked for. Escape still
 * leaves: the dialogs these sit in close on it.
 */
function onTab(event: KeyboardEvent) {
  if (!props.tabIndents) return
  const field = event.target as HTMLTextAreaElement
  event.preventDefault()
  const { selectionStart, selectionEnd, value } = field
  emit('update:modelValue', `${value.slice(0, selectionStart)}  ${value.slice(selectionEnd)}`)
  // Vue writes the value back on the next tick, and the caret goes with it.
  nextTick(() => {
    field.selectionStart = field.selectionEnd = selectionStart + 2
    syncScroll()
  })
}

let resizing: ResizeObserver | null = null

onMounted(() => {
  mirror()
  // Fonts load late and the area can be resized by hand: keep the layer in step.
  resizing = new ResizeObserver(mirror)
  if (area.value) resizing.observe(area.value)
  document.fonts?.ready.then(mirror)
  if (props.autofocus) area.value?.focus()
})

onUnmounted(() => resizing?.disconnect())

defineExpose({ focus: () => area.value?.focus() })
</script>

<template>
  <div class="lua-input lua-code" :class="{ 'is-small': small }">
    <!-- eslint-disable-next-line vue/no-v-html -- escaped token by token in highlightLua -->
    <pre ref="layer" class="lua-input-layer" aria-hidden="true"><code v-html="html" /></pre>
    <textarea
      ref="area"
      class="textarea lua-input-area is-family-code"
      :class="{ 'is-small': small }"
      :rows="rows"
      :placeholder="placeholder"
      :aria-label="label"
      :value="modelValue"
      spellcheck="false"
      autocapitalize="off"
      autocomplete="off"
      wrap="off"
      @input="onInput"
      @scroll="syncScroll"
      @keydown.tab="onTab"
    />
  </div>
</template>
