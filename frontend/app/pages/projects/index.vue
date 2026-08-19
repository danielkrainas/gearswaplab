<script setup lang="ts">
import { errorMessage, type Project } from '~/api/client'

/**
 * Browsing projects: the caller's own, and everyone's public ones.
 *
 * The API decides what is visible — the caller's projects plus the public
 * projects of others — so the filters here only ever narrow that set. There is
 * no view that shows more than the listing already would.
 */
definePageMeta({ middleware: 'auth' })
useHead({ title: 'Projects' })

const route = useRoute()
const router = useRouter()
const api = useApi()

type Filter = 'popular' | 'all' | 'mine' | 'public'

/**
 * The views on offer. Popular comes first because it is what someone with no
 * project of their own is here for, and is not the default because someone
 * who does have one is usually coming back to it.
 */
const FILTERS: { value: Filter; label: string; empty: string }[] = [
  {
    value: 'popular',
    label: 'Popular',
    empty: 'Nothing has been starred yet. Publishing a project puts it here for others to find.',
  },
  {
    value: 'all',
    label: 'Everything visible',
    empty: 'Nothing to show yet. Create a project, or wait for someone to publish one.',
  },
  {
    value: 'mine',
    label: 'Mine',
    empty: 'You have no projects yet. Each one becomes a single GearSwap Lua file.',
  },
  {
    value: 'public',
    label: 'Public',
    empty: 'No public projects yet. Publishing one makes it readable — and forkable — by anyone.',
  },
]

const filter = ref<Filter>(
  FILTERS.some((entry) => entry.value === route.query.filter)
    ? (route.query.filter as Filter)
    : 'all',
)

/**
 * The tag being browsed by, which narrows whichever tab is open rather than
 * being a tab of its own: "public projects tagged cure" and "mine tagged cure"
 * are both questions worth asking.
 *
 * It arrives in the URL, because the way in is a tag on a project somewhere
 * else linking here.
 */
const tag = ref(typeof route.query.tag === 'string' ? route.query.tag : '')

watch(
  () => route.query.tag,
  (value) => {
    const wanted = typeof value === 'string' ? value : ''
    if (wanted !== tag.value) {
      tag.value = wanted
      loadPage()
    }
  },
)

function clearTag() {
  tag.value = ''
  router.replace({ query: { ...route.query, tag: undefined } })
  loadPage()
}

const emptyMessage = computed(() => {
  if (tag.value) {
    return `Nothing here is tagged ${tag.value}.`
  }
  return FILTERS.find((entry) => entry.value === filter.value)?.empty ?? ''
})

const state = ref<'loading' | 'ok' | 'error'>('loading')
const loadError = ref('')
const projects = ref<Project[]>([])

/** Cursor for the next page, empty once the end has been reached. */
const cursor = ref('')
const loadingMore = ref(false)

/** The filter's query parameters, which are the ones the listing takes. */
const query = computed(() => ({
  ...(filter.value === 'mine' ? { owner: 'me' } : {}),
  ...(filter.value === 'public' ? { visibility: 'public' as const } : {}),
  // Popular is public projects, ranked: what other people have published and
  // what other people thought of it.
  ...(filter.value === 'popular'
    ? { visibility: 'public' as const, sort: 'stars' as const }
    : {}),
  ...(tag.value ? { tag: tag.value } : {}),
}))

/** What the listing is ordered by, which the subtitle says out loud. */
const ordering = computed(() =>
  filter.value === 'popular' ? 'Most starred first.' : 'Most recently updated first.',
)

async function loadPage(append = false) {
  loadError.value = ''
  if (append) {
    loadingMore.value = true
  } else {
    state.value = 'loading'
  }

  const { data, error } = await api.GET('/projects', {
    params: {
      query: {
        ...query.value,
        limit: 25,
        ...(append && cursor.value ? { cursor: cursor.value } : {}),
      },
    },
  })

  loadingMore.value = false
  if (error) {
    // A failed "load more" leaves what is on screen in place; only a failed
    // first page has nothing to show but the error.
    loadError.value = errorMessage(error, 'Could not load projects')
    if (!append) {
      state.value = 'error'
    }
    return
  }

  projects.value = append ? [...projects.value, ...data.items] : data.items
  cursor.value = data.next_cursor ?? ''
  state.value = 'ok'
}

// The filter lives in the URL, so a reload or a shared link comes back to the
// same view. Changing it starts the listing again from the first page.
function select(value: Filter) {
  if (value === filter.value) {
    return
  }
  filter.value = value
  router.replace({ query: { ...route.query, filter: value } })
  loadPage()
}

onMounted(() => loadPage())
</script>

<template>
  <section class="section">
    <div class="container">
      <div class="level mb-4">
        <div class="level-left">
          <div>
            <h1 class="title is-4 mb-1">Projects</h1>
            <p class="subtitle is-6 has-text-grey mb-0">
              Yours, and everything others have published. {{ ordering }}
            </p>
          </div>
        </div>

        <div class="level-right">
          <div class="buttons mb-0">
            <NuxtLink class="button is-light" to="/projects/starred">
              <span class="icon" aria-hidden="true">★</span>
              <span>Starred</span>
            </NuxtLink>
            <NuxtLink class="button is-primary" to="/projects/new">New project</NuxtLink>
          </div>
        </div>
      </div>

      <div class="tabs is-boxed mb-3">
        <ul>
          <li v-for="entry in FILTERS" :key="entry.value" :class="{ 'is-active': filter === entry.value }">
            <a @click.prevent="select(entry.value)">{{ entry.label }}</a>
          </li>
        </ul>
      </div>

      <div v-if="tag" class="mb-4">
        <span class="tag is-primary is-light">
          tagged {{ tag }}
          <button class="delete is-small ml-2" aria-label="Show every tag" @click="clearTag" />
        </span>
      </div>

      <p v-if="state === 'loading'" class="has-text-grey">Loading…</p>

      <div v-else-if="state === 'error'" class="notification is-danger is-light" role="alert">
        {{ loadError }}
      </div>

      <div v-else-if="projects.length === 0" class="card">
        <div class="card-content has-text-centered">
          <p class="has-text-grey mb-4">{{ emptyMessage }}</p>
          <NuxtLink class="button is-primary is-light" to="/projects/new">New project</NuxtLink>
        </div>
      </div>

      <div v-else class="card">
        <div class="card-content">
          <ProjectList :projects="projects" />

          <p v-if="loadError" class="has-text-danger is-size-7" role="alert">
            {{ loadError }}
          </p>

          <button
            v-if="cursor"
            class="button is-light is-fullwidth"
            :class="{ 'is-loading': loadingMore }"
            @click="loadPage(true)"
          >
            Load more
          </button>
        </div>
      </div>
    </div>
  </section>
</template>
