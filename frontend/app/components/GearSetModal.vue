<script setup lang="ts">
import type { SlotMap } from '~/lib/tree'

/**
 * Editing one gear set, over the top of everything else.
 *
 * A set is a dozen fields that only matter while you are filling it in, and
 * expanding it in place pushed the rest of the list off the screen. Here the
 * set is the only thing on screen while it is being edited, and the list is
 * still where it was when it closes.
 *
 * Edits land as they are made, the way they do everywhere else in the editor:
 * closing is closing, not discarding, and nothing reaches the server until
 * the tab is saved.
 */
const props = defineProps<{
  name: string
  description: string
  slots: SlotMap
}>()

const emit = defineEmits<{
  'update:name': [string]
  'update:description': [string]
  'update:slots': [SlotMap]
  close: []
}>()

const title = computed(() => props.name.trim() || 'New gear set')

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

    <div class="modal-card gear-modal" role="dialog" aria-modal="true" aria-label="Edit gear set">
      <header class="modal-card-head">
        <p class="modal-card-title is-size-5">{{ title }}</p>
        <button class="delete" aria-label="Close" @click="emit('close')" />
      </header>

      <section class="modal-card-body">
        <div class="field">
          <label class="label is-small" for="gearset-name">Name</label>
          <div class="control">
            <input
              id="gearset-name"
              class="input is-small"
              type="text"
              placeholder="e.g. cure"
              :value="name"
              @input="emit('update:name', ($event.target as HTMLInputElement).value)"
            >
          </div>
          <p class="help">Blocks in the flow reference a set by this name.</p>
        </div>

        <div class="field">
          <label class="label is-small" for="gearset-description">Description</label>
          <div class="control">
            <input
              id="gearset-description"
              class="input is-small"
              type="text"
              placeholder="Optional"
              :value="description"
              @input="emit('update:description', ($event.target as HTMLInputElement).value)"
            >
          </div>
        </div>

        <GearSlotEditor :model-value="slots" @update:model-value="emit('update:slots', $event)" />
      </section>

      <footer class="modal-card-foot is-justify-content-flex-end">
        <button class="button is-primary" @click="emit('close')">Done</button>
      </footer>
    </div>
  </div>
</template>
