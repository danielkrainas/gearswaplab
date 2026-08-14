<script setup lang="ts">
import type { SlotMap } from '~/lib/tree'

/**
 * Editing gear over the top of everything else.
 *
 * A set is a dozen fields that only matter while you are filling it in, and
 * opening it in place pushed the rest of the page around. Here the gear is
 * the only thing on screen while it is being edited, and the page is still
 * where it was when the dialog closes.
 *
 * Whatever else belongs to the thing being edited — a named set's name, say —
 * goes in the `fields` slot; an inline set in the flow has none.
 *
 * Edits land as they are made, the way they do everywhere else in the editor:
 * closing is closing, not discarding, and nothing reaches the server until
 * the page is saved.
 */
defineProps<{
  title: string
  slots: SlotMap
}>()

const emit = defineEmits<{
  'update:slots': [SlotMap]
  close: []
}>()

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    emit('close')
  }
}

// The dialog covers the page, so the page behind it should not scroll, and
// Escape should close it wherever the focus happens to be.
onMounted(() => {
  window.addEventListener('keydown', onKeydown)
  document.documentElement.classList.add('is-clipped')
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
  document.documentElement.classList.remove('is-clipped')
})
</script>

<template>
  <div class="modal is-active">
    <div class="modal-background" @click="emit('close')" />

    <div class="modal-card gear-dialog" role="dialog" aria-modal="true" :aria-label="title">
      <header class="modal-card-head">
        <p class="modal-card-title is-size-5">{{ title }}</p>
        <button class="delete" aria-label="Close" @click="emit('close')" />
      </header>

      <section class="modal-card-body">
        <slot name="fields" />
        <GearSlotEditor :model-value="slots" @update:model-value="emit('update:slots', $event)" />
      </section>

      <footer class="modal-card-foot is-justify-content-flex-end">
        <button class="button is-primary" @click="emit('close')">Done</button>
      </footer>
    </div>
  </div>
</template>
