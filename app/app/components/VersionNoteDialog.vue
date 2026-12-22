<script setup lang="ts">
import { backend, errorMessage, LIMITS } from '~/lib/backend'

/**
 * A note on a version that was just saved, offered by the "Saved … as version
 * N" toast. It lives with the app rather than the editor, because the toast
 * can outlast the page that saved (Save and leave, for one).
 */
const app = useAppStore()
const text = ref('')
const input = useTemplateRef<HTMLTextAreaElement>('input')

// Empty and ready to type in each time it opens.
watch(
  () => app.noting,
  (open) => {
    if (open) {
      text.value = ''
      nextTick(() => input.value?.focus())
    }
  },
)

async function add() {
  const target = app.noting
  app.noting = null
  if (!target || !text.value.trim()) return
  try {
    await backend.setVersionNote(target.projectId, target.version, text.value.trim())
    app.historyChanged++
    app.toast(`Noted on ${target.projectName ? `${target.projectName}, ` : ''}version ${target.version}.`)
  } catch (error) {
    app.toast(errorMessage(error, 'Could not add the note'), 'danger')
  }
}
</script>

<template>
  <EditorDialog
    v-if="app.noting"
    :title="app.noting.projectName ? `A note on ${app.noting.projectName}, version ${app.noting.version}` : `A note on version ${app.noting.version}`"
    confirm-label="Add note"
    @done="add"
    @cancel="app.noting = null"
  >
    <p class="is-size-7 has-text-grey mb-3">What the project's history will say about this save later.</p>
    <div class="field">
      <label class="label is-small" for="change-reason">What changed</label>
      <div class="control">
        <textarea
          id="change-reason"
          ref="input"
          v-model="text"
          class="textarea is-small"
          rows="3"
          :maxlength="LIMITS.reason"
          placeholder="e.g. Faster cures, new idle set"
          @keydown.enter.exact.prevent="add"
        />
      </div>
      <p class="help">Enter adds it; Shift+Enter starts a new line.</p>
    </div>
  </EditorDialog>
</template>
