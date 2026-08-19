<script setup lang="ts">
import type { Project } from '~/api/client'

/**
 * A list of projects, as every list of projects looks: the account page, the
 * browse page, and the starred page all show the same few facts, so they show
 * them the same way rather than three times over.
 *
 * Each project is one item rather than a row of cells — a project is a thing
 * with a name and a note about it, not a record to compare column by column,
 * and the name is what anyone is scanning for.
 *
 * Listings omit the composition tree, so nothing here reaches for it.
 */
defineProps<{ projects: Project[] }>()

/** Dates carry the day, not the minute: this is a "when was this touched". */
function updatedOn(project: Project): string {
  return new Date(project.updated_at).toLocaleDateString()
}

/** Whose it is: the name everyone knows them by, or what to call them until
 * they have chosen one. */
function author(project: Project): string {
  return project.owner.username ? `@${project.owner.username}` : project.owner.display_name
}
</script>

<template>
  <ul class="project-list">
    <li v-for="project in projects" :key="project.id" class="project-item">
      <div class="project-item-body">
        <p class="project-item-title">
          <NuxtLink :to="`/projects/${project.id}`">{{ project.name }}</NuxtLink>
          <span v-if="project.job" class="tag is-light">{{ project.job }}</span>
          <!-- A tag is a way through to everything else wearing it. -->
          <NuxtLink
            v-for="tag in project.tags"
            :key="tag"
            class="tag is-light"
            :to="{ path: '/projects', query: { tag } }"
          >
            {{ tag }}
          </NuxtLink>
          <span
            class="tag"
            :class="project.visibility === 'public' ? 'is-info is-light' : 'is-light'"
          >
            {{ project.visibility }}
          </span>
        </p>

        <p v-if="project.description" class="project-item-description">
          {{ project.description }}
        </p>

        <p class="project-item-meta">
          {{ author(project) }}
          <span aria-hidden="true">·</span>
          {{ project.framework.id }} {{ project.framework.version }}
          <span aria-hidden="true">·</span>
          updated {{ updatedOn(project) }}
        </p>
      </div>

      <p
        class="project-item-stars"
        :class="{ 'is-starred': project.viewer_has_starred }"
        :title="`${project.star_count} stars`"
      >
        <span aria-hidden="true">{{ project.viewer_has_starred ? '★' : '☆' }}</span>
        {{ project.star_count }}
      </p>
    </li>
  </ul>
</template>
