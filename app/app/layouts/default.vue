<script setup lang="ts">
/**
 * The frame every screen sits in: a sidebar of places on the left — the
 * project list, the docs, settings, and the few projects touched last — and
 * the screen itself on the right, scrolling on its own.
 */
const app = useAppStore()
const route = useRoute()

const NAV = [
  { to: '/', label: 'Projects', icon: 'projects', match: (path: string) => path === '/' },
  { to: '/docs', label: 'Documentation', icon: 'docs', match: (path: string) => path.startsWith('/docs') },
  { to: '/settings', label: 'Settings', icon: 'settings', match: (path: string) => path === '/settings' },
]

/**
 * A new screen starts at its top. The page scrolls inside the frame rather
 * than the window, so the router's own scrolling never reaches it, and a
 * screen opened from halfway down Settings used to open halfway down too.
 */
const main = ref<HTMLElement | null>(null)
watch(
  () => route.path,
  () => {
    if (main.value) main.value.scrollTop = 0
  },
)

const currentProject = computed(() => {
  const match = route.path.match(/^\/projects\/([^/]+)/)
  return match ? match[1] : ''
})
</script>

<template>
  <div class="shell">
    <aside class="shell-sidebar">
      <NuxtLink to="/" class="shell-brand">
        <img src="/favicon.png" alt="" width="22" height="22">
        <span>Gearswap Lab</span>
      </NuxtLink>

      <nav class="shell-nav" aria-label="Main">
        <NuxtLink
          v-for="item in NAV"
          :key="item.to"
          :to="item.to"
          class="shell-nav-item"
          :class="{ 'is-active': item.match(route.path) }"
        >
          <AppIcon :name="item.icon" />
          <span>{{ item.label }}</span>
        </NuxtLink>
      </nav>

      <div v-if="app.recent.length" class="shell-section">
        <p class="shell-section-label">Recent</p>
        <NuxtLink
          v-for="project in app.recent"
          :key="project.id"
          :to="`/projects/${project.id}/edit`"
          class="shell-recent"
          :class="{ 'is-active': currentProject === project.id }"
          :title="project.name"
        >
          <span class="shell-recent-job">{{ project.job || '—' }}</span>
          <span class="shell-recent-name">{{ project.name }}</span>
        </NuxtLink>
      </div>

      <div class="shell-foot">
        <UpdateCard />
        <p class="shell-version">
          Version {{ app.info?.version }}
        </p>
      </div>
    </aside>

    <main ref="main" class="shell-main">
      <slot />
    </main>
  </div>
</template>
