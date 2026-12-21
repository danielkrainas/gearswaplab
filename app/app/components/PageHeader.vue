<script setup lang="ts">
/**
 * The bar across the top of a screen: where you are, and what you can do
 * here. It stays put while the screen scrolls under it, so the actions are
 * always one click away.
 */
defineProps<{
  title: string
  /** A small line above the title, usually the way back. */
  back?: { to: string; label: string }
  subtitle?: string
}>()
</script>

<template>
  <header class="page-header">
    <div class="page-header-text">
      <NuxtLink v-if="back" :to="back.to" class="page-header-back">
        <AppIcon name="back" :size="14" />
        <span>{{ back.label }}</span>
      </NuxtLink>
      <div class="page-header-title">
        <h1 class="title is-5 mb-0">{{ title }}</h1>
        <slot name="badges" />
      </div>
      <p v-if="subtitle" class="page-header-subtitle">{{ subtitle }}</p>
    </div>
    <div class="page-header-actions">
      <slot />
    </div>
  </header>
</template>
