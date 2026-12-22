<script setup lang="ts">
import { backend, errorMessage, JOBS, splitList, type FrameworkRef } from '~/lib/backend'
import { buildRecipe, dependencies, suggestName, type RecipeContext, type RecipePiece } from '~/lib/recipe'

/**
 * Saving part of a flow as a recipe file.
 *
 * What gets saved is what is on the canvas now, saved or not, and with it the
 * gear sets and modes the blocks reach — which the dialog lists, so nobody
 * hands out their whole wardrobe by surprise. Leaving them out saves the
 * blocks alone, naming sets the person adding it is expected to have.
 */
const props = defineProps<{
  piece: RecipePiece
  context: RecipeContext
  framework: FrameworkRef
  /** The project's job, as a starting point. */
  job: string
}>()

const emit = defineEmits<{ close: [] }>()
const app = useAppStore()

const AUTHOR_KEY = 'gsl.recipe_author'

const name = ref(suggestName(props.piece))
const description = ref('')
const author = ref(localStorage.getItem(AUTHOR_KEY) ?? '')
const job = ref(props.job)
const tags = ref('')
const withDependencies = ref(true)
const saving = ref(false)
const error = ref('')

const deps = computed(() => dependencies(props.piece, props.context))

const holds = computed(() => {
  if (props.piece.kind === 'gear') {
    return 'One piece of gear, to plug into a socket or keep as a gear set.'
  }
  const registrations = props.piece.tree.registrations.length
  const code = props.piece.tree.code?.length ?? 0
  const parts = []
  if (registrations) parts.push(`${registrations} ${registrations === 1 ? 'registration' : 'registrations'}`)
  if (code) parts.push(`${code} file-level Lua ${code === 1 ? 'block' : 'blocks'}`)
  return `${parts.join(' and ')}, with everything stacked on ${registrations + code === 1 ? 'it' : 'them'}.`
})

async function save() {
  if (saving.value) return
  if (!name.value.trim()) {
    error.value = 'Give the recipe a name.'
    return
  }
  saving.value = true
  error.value = ''
  try {
    const recipe = buildRecipe({
      details: {
        name: name.value,
        description: description.value,
        author: author.value,
        job: job.value,
        tags: splitList(tags.value),
      },
      framework: props.framework,
      piece: props.piece,
      context: props.context,
      withDependencies: withDependencies.value,
    })
    const path = await backend.saveRecipeFile(recipe)
    // A dismissed save dialog leaves this one open, with what was typed.
    if (path) {
      localStorage.setItem(AUTHOR_KEY, author.value.trim())
      app.toast(`Saved the recipe to ${path}.`)
      emit('close')
    }
  } catch (cause) {
    error.value = errorMessage(cause, 'Could not save the recipe')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <EditorDialog title="Save as recipe" confirm-label="Save recipe…" @done="save" @cancel="emit('close')">
    <form novalidate @submit.prevent="save">
      <p class="has-text-grey is-size-7 mb-4">
        A recipe is a piece of flow in a file of its own, for you or anyone else to drop into another
        project. {{ holds }}
      </p>

      <div v-if="error" class="notification is-danger is-light" role="alert">{{ error }}</div>

      <div class="field">
        <label class="label is-small" for="recipe-name">Name</label>
        <div class="control">
          <input id="recipe-name" v-model="name" class="input" type="text" maxlength="120">
        </div>
      </div>

      <div class="field">
        <label class="label is-small" for="recipe-description">Description</label>
        <div class="control">
          <textarea
            id="recipe-description"
            v-model="description"
            class="textarea"
            rows="2"
            placeholder="Optional. What it does, and anything someone should know before using it."
          />
        </div>
      </div>

      <div class="columns is-variable is-3 mb-0">
        <div class="column">
          <div class="field">
            <label class="label is-small" for="recipe-author">Author</label>
            <div class="control">
              <input id="recipe-author" v-model="author" class="input" type="text" maxlength="120" placeholder="Optional">
            </div>
          </div>
        </div>
        <div class="column is-3">
          <div class="field">
            <label class="label is-small" for="recipe-job">Job</label>
            <div class="control">
              <input id="recipe-job" v-model="job" class="input" type="text" list="recipe-jobs" maxlength="8" placeholder="Any">
              <datalist id="recipe-jobs">
                <option v-for="entry in JOBS" :key="entry" :value="entry" />
              </datalist>
            </div>
          </div>
        </div>
      </div>

      <div class="field">
        <label class="label is-small" for="recipe-tags">Tags</label>
        <div class="control">
          <input id="recipe-tags" v-model="tags" class="input" type="text" placeholder="Optional, separated by commas">
        </div>
      </div>

      <div v-if="deps.gearsets.length || deps.modes.length" class="field recipe-deps">
        <label class="checkbox">
          <input v-model="withDependencies" type="checkbox">
          Include the gear sets and modes it uses
        </label>
        <p class="help">
          <template v-if="deps.gearsets.length">
            Gear sets: <strong>{{ deps.gearsets.map((set) => set.name).join(', ') }}</strong>.
          </template>
          <template v-if="deps.modes.length">
            Modes: <strong>{{ deps.modes.map((mode) => mode.name).join(', ') }}</strong>.
          </template>
          <template v-if="withDependencies">
            Whoever adds the recipe gets any of these they don't already have, gear included.
          </template>
          <template v-else>
            Only the blocks are saved; they'll name sets and modes the other project has to have.
          </template>
        </p>
      </div>

      <button type="submit" class="is-hidden" />
    </form>
  </EditorDialog>
</template>
