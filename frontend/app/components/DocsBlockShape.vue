<script setup lang="ts">
/**
 * A block's outline, at the size of a word.
 *
 * The blocks page explains what a shape means, and a page about shapes that
 * has none of them is asking the reader to hold a picture in their head and
 * then check it against the editor later. These are the four outlines the
 * canvas draws, near enough to recognise: the notch fragments are the ones the
 * renderer uses, scaled down.
 */
const props = defineProps<{
  kind: 'gear' | 'condition' | 'branch' | 'option' | 'code'
  label: string
}>()

const COLOURS = {
  gear: '#4e8fa8',
  condition: '#8e5bbd',
  branch: '#a3855b',
  option: '#a06a5e',
  code: '#7a9e4a',
}

/** The top edge's notch, drawn left to right over 36 units. */
const NOTCHES = {
  gear: 'c 4,0 6,8 18,8 c 12,0 14,-8 18,-8',
  branch: 'l 18,8 l 18,-8',
  option: 'l 9,8 h 18 l 9,-8',
  code: 'l 6,8 l 6,-8 l 6,8 l 6,-8 l 6,8 l 6,-8',
}

const path = computed(() => {
  if (props.kind === 'condition') {
    // A hexagon has no notch: it plugs in rather than stacks.
    return 'M 6,27 L 20,6 L 130,6 L 144,27 L 130,48 L 20,48 Z'
  }

  const notch = NOTCHES[props.kind]
  return [
    'M 12,6',
    'h 14',
    notch,
    'h 76',
    'a 6,6 0 0 1 6,6',
    'v 30',
    'a 6,6 0 0 1 -6,6',
    'h -126',
    'a 6,6 0 0 1 -6,-6',
    'v -30',
    'a 6,6 0 0 1 6,-6',
    'z',
  ].join(' ')
})
</script>

<template>
  <figure class="docs-shape">
    <svg viewBox="0 0 150 54" width="150" height="54" role="img" :aria-label="label">
      <path :d="path" :fill="COLOURS[kind]" />
    </svg>
    <figcaption class="is-size-7 has-text-grey">{{ label }}</figcaption>
  </figure>
</template>
