<script setup lang="ts">
/**
 * A yes-or-no before something that cannot be taken back. The safe answer is
 * the one Escape, the background and the close button all give.
 *
 * The dialog takes the keyboard when it opens, so Enter answers it: with the
 * main choice, or with Cancel when the choice is one that destroys something.
 * Focus goes back where it was when the dialog closes.
 */
const props = withDefaults(
  defineProps<{
    title: string
    confirmLabel?: string
    danger?: boolean
    busy?: boolean
    /** A third way out, offered as the main choice (e.g. "Save and leave"). */
    altLabel?: string
  }>(),
  { confirmLabel: 'Confirm', danger: false, busy: false },
)

const emit = defineEmits<{ confirm: []; cancel: []; alt: [] }>()

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    emit('cancel')
  }
}

const cancelButton = ref<HTMLButtonElement | null>(null)
const confirmButton = ref<HTMLButtonElement | null>(null)
const altButton = ref<HTMLButtonElement | null>(null)
let returnFocus: HTMLElement | null = null

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
  returnFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
  const first = props.altLabel ? altButton.value : props.danger ? cancelButton.value : confirmButton.value
  first?.focus()
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
  // Only if the dialog still had it: whatever took it since keeps it.
  if (!document.activeElement || document.activeElement === document.body) {
    returnFocus?.focus()
  }
})
</script>

<template>
  <div class="modal is-active">
    <div class="modal-background" @click="emit('cancel')" />
    <div class="modal-card confirm-dialog" role="alertdialog" aria-modal="true" :aria-label="title">
      <section class="modal-card-body">
        <p class="title is-5 mb-3">{{ title }}</p>
        <div class="has-text-grey"><slot /></div>
      </section>
      <footer class="modal-card-foot is-justify-content-flex-end">
        <div class="buttons">
          <button ref="cancelButton" class="button" @click="emit('cancel')">Cancel</button>
          <button
            ref="confirmButton"
            class="button"
            :class="[danger ? (altLabel ? 'is-danger is-light' : 'is-danger') : 'is-primary', { 'is-loading': busy }]"
            @click="emit('confirm')"
          >
            {{ confirmLabel }}
          </button>
          <button v-if="altLabel" ref="altButton" class="button is-primary" @click="emit('alt')">{{ altLabel }}</button>
        </div>
      </footer>
    </div>
  </div>
</template>
