<script setup lang="ts">
import { highlightLua } from '~/lib/lua-highlight'

/** Lua to read, coloured: the generated file in the export and the preview. */
const props = defineProps<{ source: string }>()

const html = computed(() => highlightLua(props.source))
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -- escaped token by token in highlightLua -->
  <pre class="lua-export lua-code"><code v-html="html" /></pre>
</template>
