<script setup lang="ts">
/**
 * Editing one thing over the top of everything else.
 *
 * A gear set or a mode is a handful of fields that only matter while you are
 * filling them in, and opening them in place pushed the rest of the page
 * around. Here the thing is the only thing on screen while it is being
 * edited, and the page is still where it was when the dialog closes.
 *
 * Edits land as they are made, the way they do everywhere else in the editor:
 * closing is closing, not discarding, and nothing reaches the server until
 * the page is saved.
 */
defineProps<{ title: string }>()

const emit = defineEmits<{ close: [] }>()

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

    <div class="modal-card editor-dialog" role="dialog" aria-modal="true" :aria-label="title">
      <header class="modal-card-head">
        <p class="modal-card-title is-size-5">{{ title }}</p>
        <button class="delete" aria-label="Close" @click="emit('close')" />
      </header>

      <section class="modal-card-body">
        <slot />
      </section>

      <footer class="modal-card-foot is-justify-content-flex-end">
        <button class="button is-primary" @click="emit('close')">Done</button>
      </footer>
    </div>
  </div>
</template>
