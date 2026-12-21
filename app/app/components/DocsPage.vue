<script setup lang="ts">
import { DOCS_SECTIONS, docsNeighbours } from '~/lib/docs'

/**
 * The frame every documentation page sits in: the contents down one side, the
 * page down the other, and the way on at the foot of it.
 *
 * It is a component rather than a layout because the documentation is part of
 * the site and not a place apart — the same navbar and footer, one column
 * narrower.
 */
const props = defineProps<{
  title: string
  /** The sentence under the heading, saying what the page is for. */
  lead?: string
}>()

const route = useRoute()

useHead({ title: props.title })

const neighbours = computed(() => docsNeighbours(route.path))
</script>

<template>
  <div class="section docs-section">
    <div class="container">
      <div class="columns is-variable is-6">
        <div class="column is-3">
          <aside class="menu docs-menu">
            <p class="menu-label">Documentation</p>
            <ul class="menu-list">
              <li v-for="section in DOCS_SECTIONS" :key="section.path">
                <NuxtLink :to="section.path" :class="{ 'is-active': route.path === section.path }">
                  {{ section.title }}
                </NuxtLink>
              </li>
            </ul>

            <p class="menu-label">Elsewhere</p>
            <ul class="menu-list">
              <li><NuxtLink to="/">Your projects</NuxtLink></li>
              <li>
                <a href="https://github.com/danielkrainas/snugswap" target="_blank" rel="noopener">
                  SnugSwap
                </a>
              </li>
            </ul>
          </aside>
        </div>

        <div class="column is-9">
          <div class="docs-body content">
            <h1 class="title is-2">{{ title }}</h1>
            <p v-if="lead" class="subtitle is-5 has-text-grey">{{ lead }}</p>

            <slot />
          </div>

          <nav
            v-if="neighbours.previous || neighbours.next"
            class="docs-neighbours level is-mobile mt-6 pt-4"
            aria-label="documentation pages"
          >
            <div class="level-left">
              <NuxtLink v-if="neighbours.previous" class="button is-light" :to="neighbours.previous.path">
                ← {{ neighbours.previous.title }}
              </NuxtLink>
            </div>
            <div class="level-right">
              <NuxtLink v-if="neighbours.next" class="button is-light" :to="neighbours.next.path">
                {{ neighbours.next.title }} →
              </NuxtLink>
            </div>
          </nav>
        </div>
      </div>
    </div>
  </div>
</template>
