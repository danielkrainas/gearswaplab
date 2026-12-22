<script setup lang="ts">
/**
 * A yes-or-no before something that cannot be taken back. The safe answer is
 * the one Escape, the background and the close button all give.
 */
withDefaults(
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

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))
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
          <button class="button" @click="emit('cancel')">Cancel</button>
          <button
            class="button"
            :class="[danger ? (altLabel ? 'is-danger is-light' : 'is-danger') : 'is-primary', { 'is-loading': busy }]"
            @click="emit('confirm')"
          >
            {{ confirmLabel }}
          </button>
          <button v-if="altLabel" class="button is-primary" @click="emit('alt')">{{ altLabel }}</button>
        </div>
      </footer>
    </div>
  </div>
</template>
