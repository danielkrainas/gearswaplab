<script setup lang="ts">
import { openUrl } from '@tauri-apps/plugin-opener'

/**
 * Whether the files the Lab writes will run: every one starts with
 * include('snugswap'), so without SnugSwap beside GearSwap nothing happens in
 * game. Says so plainly, with where to get it.
 */
const props = defineProps<{ compact?: boolean }>()

const SNUGSWAP_URL = 'https://github.com/danielkrainas/snugswap'
const app = useAppStore()

onMounted(() => app.checkSnugswap())
</script>

<template>
  <div v-if="app.snugswapAt" class="snugswap-status is-found" :title="app.snugswapAt">
    <AppIcon name="check" :size="14" />
    <span>SnugSwap found{{ props.compact ? '' : ` at ${app.snugswapAt}` }}</span>
  </div>
  <div v-else-if="app.snugswapAt === null" class="notification is-warning is-light is-size-7 p-3 mb-3" role="status">
    <p class="mb-2">
      <strong>SnugSwap isn't installed yet.</strong> Files from the Lab need it to work in game. Put
      <code>snugswap.lua</code> in <code>Windower/addons/GearSwap/libs</code>.
    </p>
    <div class="buttons are-small">
      <button class="button is-warning" @click="openUrl(SNUGSWAP_URL)">Get SnugSwap</button>
      <button class="button" @click="app.checkSnugswap()">Check again</button>
    </div>
  </div>
  <p v-else class="is-size-7 has-text-grey mb-3">
    Files from the Lab need <a href="#" @click.prevent="openUrl(SNUGSWAP_URL)">SnugSwap</a> in
    <code>Windower/addons/GearSwap/libs</code>. Choose your data folder in Settings and the Lab checks
    for it.
  </p>
</template>
