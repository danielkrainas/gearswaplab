<script setup lang="ts">
import { backend, errorMessage, type CatalogItem, type RecipeFile } from '~/lib/backend'
import { planRecipe, type GearTarget, type RecipePlan } from '~/lib/recipe'
import type { Registration } from '~/lib/tree'

/**
 * Adding a recipe to the project being edited: from one of the user's
 * catalogs, or from a file. Picking one shows what it will do — the blocks
 * it adds, the gear sets and modes it brings, and the ones the project keeps
 * its own of — before anything changes.
 */
const props = defineProps<{
  /** What the project has, so the plan can say what is new. */
  gearsets: string[]
  modes: { name: string; shortcut: string }[]
  job: string
  /** The project's events, to spot a recipe registering one again. */
  registrations?: Registration[]
}>()

const emit = defineEmits<{
  close: []
  apply: [plan: RecipePlan, target: GearTarget]
}>()

const app = useAppStore()

const query = ref('')
const fetching = ref('')
const error = ref('')
const plan = ref<RecipePlan | null>(null)
/** Where the plan came from, for the heading. */
const from = ref('')
const gearAs = ref<'canvas' | 'gearset'>('canvas')
const gearsetName = ref('')
/** For events both have: put the recipe's in place of the project's. */
const replaceClashes = ref(true)

onMounted(() => {
  if (!app.catalogsLoaded) app.loadCatalogs()
})

interface Entry {
  key: string
  catalogId: string
  catalog: string
  item: CatalogItem
}

const entries = computed<Entry[]>(() => {
  const needle = query.value.trim().toLowerCase()
  const job = props.job.trim().toUpperCase()
  const all = app.catalogs.flatMap((catalog) =>
    catalog.items
      .filter((item) => item.kind === 'recipe')
      .map((item) => ({ key: `${catalog.id}:${item.index}`, catalogId: catalog.id, catalog: catalog.name, item })),
  )
  const matching = needle
    ? all.filter(({ item, catalog }) =>
        [item.name, item.description, item.author, item.job, catalog, ...item.tags]
          .some((text) => text?.toLowerCase().includes(needle)),
      )
    : all
  // Recipes for this job first, then ones for any job, then other jobs',
  // and last the ones that can't be reached.
  // My recipes ahead of everything, since they were saved to be found again.
  const mine = new Set(app.catalogs.filter((catalog) => catalog.mine).map((catalog) => catalog.id))
  const rank = (entry: Entry) =>
    entry.item.problem ? 4 : mine.has(entry.catalogId) ? 0 : entry.item.job === job && job ? 1 : entry.item.job ? 3 : 2
  return [...matching].sort((a, b) => rank(a) - rank(b))
})

function adopt(file: RecipeFile, source: string) {
  plan.value = planRecipe(file.recipe, {
    gearsets: props.gearsets,
    modes: props.modes,
    registrations: props.registrations,
  })
  replaceClashes.value = true
  from.value = source
  gearAs.value = 'canvas'
  gearsetName.value = uniqueSetName(file.recipe.name)
}

/** The recipe's name as a gear set name the project doesn't use yet. */
function uniqueSetName(base: string): string {
  const taken = new Set(props.gearsets.map((name) => name.toLowerCase()))
  const clean = base.trim().toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_|_$/g, '') || 'recipe'
  let name = clean
  for (let n = 2; taken.has(name); n++) name = `${clean}_${n}`
  return name
}

async function pick(entry: Entry) {
  fetching.value = entry.key
  error.value = ''
  try {
    adopt(await backend.catalogRecipe(entry.catalogId, entry.item.index), entry.catalog)
  } catch (cause) {
    error.value = errorMessage(cause, `Could not get ${entry.item.name}`)
  } finally {
    fetching.value = ''
  }
}

async function fromFile() {
  fetching.value = 'file'
  error.value = ''
  try {
    const file = await backend.openRecipeFile()
    if (file) adopt(file, 'a file')
  } catch (cause) {
    error.value = errorMessage(cause, 'Could not read that recipe')
  } finally {
    fetching.value = ''
  }
}

const gearsetNameProblem = computed(() => {
  if (!plan.value || plan.value.recipe.kind !== 'gear' || gearAs.value !== 'gearset') return ''
  const name = gearsetName.value.trim()
  if (!name) return 'Give the gear set a name.'
  const taken = [...props.gearsets, ...plan.value.newGearsets.map((set) => set.name)]
  if (taken.some((other) => other.toLowerCase() === name.toLowerCase())) return `There is already a gear set called ${name}.`
  return ''
})

const blocksLine = computed(() => {
  const p = plan.value
  if (!p) return ''
  if (p.gear) return 'One piece of gear.'
  const registrations = p.tree?.registrations.length ?? 0
  const code = p.tree?.code?.length ?? 0
  const parts = []
  if (registrations) parts.push(`${registrations} ${registrations === 1 ? 'event' : 'events'}`)
  if (code) parts.push(`${code} file-level Lua ${code === 1 ? 'block' : 'blocks'}`)
  const added = `${parts.join(' and ')}, placed below what is on the canvas`
  // Says what happens to the events of yours it clashes with, per the choice below.
  if (p.clashes.length === 0) return `${added}.`
  const yours = p.clashes.length === 1 ? 'your event for the same thing' : 'your events for the same things'
  return replaceClashes.value
    ? `${added}, in place of ${yours}, which ${p.clashes.length === 1 ? 'is' : 'are'} removed.`
    : `${added}, beside ${yours}.`
})

function done() {
  if (!plan.value) {
    emit('close')
    return
  }
  if (gearsetNameProblem.value) return
  emit(
    'apply',
    plan.value,
    gearAs.value === 'gearset'
      ? { as: 'gearset', name: gearsetName.value.trim() }
      : { as: 'canvas', replace: plan.value.clashes.length > 0 && replaceClashes.value },
  )
}
</script>

<template>
  <EditorDialog
    :title="plan ? plan.recipe.name : 'Add a recipe'"
    :confirm-label="plan ? 'Add to project' : 'Close'"
    roomy
    @done="done"
    @cancel="emit('close')"
  >
    <div v-if="error" class="notification is-danger is-light" role="alert">{{ error }}</div>

    <!-- ----------------------------------------------------- preview -- -->
    <div v-if="plan" class="recipe-plan">
      <p class="is-size-7 has-text-grey mb-3">
        <a href="#" @click.prevent="plan = null">← All recipes</a>
        <span> · from {{ from }}</span>
        <span v-if="plan.recipe.author"> · by {{ plan.recipe.author }}</span>
        <span v-if="plan.recipe.job"> · {{ plan.recipe.job }}</span>
      </p>
      <p v-if="plan.recipe.description" class="mb-4">{{ plan.recipe.description }}</p>

      <dl class="recipe-plan-list">
        <dt>Adds</dt>
        <dd>{{ blocksLine }}</dd>

        <template v-if="plan.newGearsets.length">
          <dt>New gear sets</dt>
          <dd>{{ plan.newGearsets.map((set) => set.name).join(', ') }}</dd>
        </template>
        <template v-if="plan.newModes.length">
          <dt>New modes</dt>
          <dd>{{ plan.newModes.map((mode) => mode.name).join(', ') }}</dd>
        </template>
        <template v-if="plan.keptGearsets.length || plan.keptModes.length">
          <dt>Keeps yours</dt>
          <dd>
            {{ [...plan.keptGearsets, ...plan.keptModes].join(', ') }}
            <span class="has-text-grey">— you already have these, so the recipe uses your version.</span>
          </dd>
        </template>
        <template v-if="plan.droppedShortcuts.length">
          <dt>Shortcuts</dt>
          <dd class="has-text-warning-dark">
            {{ plan.droppedShortcuts.join(', ') }} {{ plan.droppedShortcuts.length === 1 ? 'comes' : 'come' }}
            without {{ plan.droppedShortcuts.length === 1 ? 'its' : 'their' }} key, which one of your modes already uses.
          </dd>
        </template>
      </dl>

      <div v-if="plan.clashes.length" class="notification is-warning is-light mt-4 mb-0">
        <p class="mb-2">
          You already have
          <strong>{{ plan.clashes.map((clash) => clash.label).join(', ') }}</strong>.
          Only one of each takes effect in game.
        </p>
        <div class="control">
          <label class="radio">
            <input v-model="replaceClashes" type="radio" :value="true">
            Replace mine with the recipe's
          </label>
        </div>
        <div class="control mt-1">
          <label class="radio">
            <input v-model="replaceClashes" type="radio" :value="false">
            Keep mine, and add the recipe's beside it to compare. Only the first of the two takes
            effect, so the Flow tab marks the other until you remove one; any Lua that comes with the
            recipe still runs.
          </label>
        </div>
      </div>

      <div v-if="plan.gear" class="field mt-4">
        <label class="label is-small">Put it</label>
        <div class="control">
          <label class="radio">
            <input v-model="gearAs" type="radio" value="canvas">
            On the canvas, to plug into a socket
          </label>
        </div>
        <div class="control mt-1">
          <label class="radio">
            <input v-model="gearAs" type="radio" value="gearset">
            In a new gear set called
          </label>
          <input
            v-model="gearsetName"
            class="input is-small recipe-plan-name ml-2"
            type="text"
            :disabled="gearAs !== 'gearset'"
            maxlength="120"
          >
        </div>
        <p v-if="gearsetNameProblem" class="help is-danger">{{ gearsetNameProblem }}</p>
      </div>
    </div>

    <!-- -------------------------------------------------------- list -- -->
    <template v-else>
      <div class="recipe-search">
        <div class="control has-icons-left is-expanded">
          <input v-model="query" class="input" type="search" placeholder="Search recipes">
          <span class="icon is-left"><AppIcon name="search" :size="16" /></span>
        </div>
        <button class="button" :class="{ 'is-loading': fetching === 'file' }" @click="fromFile">
          <AppIcon name="import" :size="16" />
          <span>From a file…</span>
        </button>
      </div>

      <div v-if="!app.catalogsLoaded" class="has-text-grey">Loading…</div>

      <div v-else-if="app.catalogs.length === 0" class="recipe-empty">
        <p class="mb-2">You haven't added any catalogs.</p>
        <p class="has-text-grey is-size-7">
          A catalog is a list of recipes and project templates someone has shared. Add one in
          <NuxtLink to="/settings#catalogs">Settings</NuxtLink>, or add a recipe from a file.
        </p>
      </div>

      <div v-else-if="entries.length === 0" class="recipe-empty has-text-grey">
        {{ query ? 'No recipes match.' : 'Your catalogs have no recipes in them.' }}
      </div>

      <ul v-else class="recipe-list">
        <li v-for="entry in entries" :key="entry.key" class="recipe-row">
          <div class="recipe-row-main">
            <p class="recipe-row-name">
              {{ entry.item.name }}
              <span v-if="entry.item.job" class="tag is-small">{{ entry.item.job }}</span>
            </p>
            <p v-if="entry.item.description" class="recipe-row-text">{{ entry.item.description }}</p>
            <p class="recipe-row-meta">
              {{ entry.catalog }}<template v-if="entry.item.author"> · {{ entry.item.author }}</template>
              <template v-if="entry.item.tags.length"> · {{ entry.item.tags.join(', ') }}</template>
            </p>
            <p v-if="entry.item.problem" class="help is-danger">{{ entry.item.problem }}</p>
          </div>
          <button
            class="button is-small"
            :class="{ 'is-loading': fetching === entry.key }"
            :disabled="!!entry.item.problem || !!fetching"
            @click="pick(entry)"
          >
            Use
          </button>
        </li>
      </ul>
    </template>
  </EditorDialog>
</template>
