<script setup lang="ts">
import type { Project } from '~/api/client'

/**
 * A list of projects, as every list of projects looks: the account page, the
 * browse page, and the starred page all show the same few facts, so they show
 * them the same way rather than three times over.
 *
 * Listings omit the composition tree, so nothing here reaches for it.
 */
defineProps<{ projects: Project[] }>()

/** Dates carry the day, not the minute: this is a "when was this touched". */
function updatedOn(project: Project): string {
  return new Date(project.updated_at).toLocaleDateString()
}
</script>

<template>
  <table class="table is-fullwidth is-narrow is-hoverable">
    <tbody>
      <tr v-for="project in projects" :key="project.id">
        <td>
          <NuxtLink class="has-text-weight-medium" :to="`/projects/${project.id}`">
            {{ project.name }}
          </NuxtLink>
          <span v-if="project.job" class="tag is-light ml-2">{{ project.job }}</span>
        </td>
        <td class="has-text-grey">
          {{ project.framework.id }} {{ project.framework.version }}
        </td>
        <td>
          <span
            class="tag"
            :class="project.visibility === 'public' ? 'is-info is-light' : 'is-light'"
          >
            {{ project.visibility }}
          </span>
        </td>
        <td class="has-text-grey is-size-7">{{ updatedOn(project) }}</td>
        <td class="has-text-grey" :title="`${project.star_count} stars`">
          <span :class="project.viewer_has_starred ? 'has-text-warning-dark' : ''">
            <span aria-hidden="true">{{ project.viewer_has_starred ? '★' : '☆' }}</span>
            {{ project.star_count }}
          </span>
        </td>
      </tr>
    </tbody>
  </table>
</template>
