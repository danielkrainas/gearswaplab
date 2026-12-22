<script setup lang="ts">
/**
 * Editing one thing over the top of everything else.
 *
 * A gear set or a mode is a handful of fields that only matter while you are
 * filling them in, and opening them in place pushed the rest of the page
 * around. Here the thing is the only thing on screen while it is being
 * edited, and the page is still where it was when the dialog closes.
 *
 * The dialog is an edit you either keep or drop. Done keeps it; the close
 * button, Escape, and a click on the background all mean "never mind", and
 * leave the thing being edited as it was — a dialog someone dismissed should
 * not have changed anything, least of all have added something.
 *
 * Putting it back is the caller's job, since only the caller knows what it
 * was: this only says which of the two happened. Both are buttons, so "never
 * mind" is as easy to find as keeping it.
 *
 * A dialog with nothing to keep (a picker, the export) has one plain Close.
 */
withDefaults(
  defineProps<{
    title: string
    confirmLabel?: string
    /** For a dialog holding something to work in rather than a form to fill. */
    roomy?: boolean
  }>(),
  { confirmLabel: 'Done', roomy: false },
)

const emit = defineEmits<{ done: []; cancel: [] }>()

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    emit('cancel')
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
    <div class="modal-background" @click="emit('cancel')" />

    <div
      class="modal-card editor-dialog"
      :class="{ 'is-roomy': roomy }"
      role="dialog"
      aria-modal="true"
      :aria-label="title"
    >
      <header class="modal-card-head">
        <p class="modal-card-title is-size-5">{{ title }}</p>
        <button class="delete" aria-label="Cancel" @click="emit('cancel')" />
      </header>

      <section class="modal-card-body">
        <slot />
      </section>

      <footer class="modal-card-foot is-justify-content-flex-end">
        <button v-if="confirmLabel === 'Close'" class="button" @click="emit('done')">Close</button>
        <template v-else>
          <button class="button" @click="emit('cancel')">Cancel</button>
          <button class="button is-primary" @click="emit('done')">{{ confirmLabel }}</button>
        </template>
      </footer>
    </div>
  </div>
</template>
