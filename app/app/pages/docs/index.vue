<script setup lang="ts">
import { DOCS_SECTIONS } from '~/lib/docs'

// The front page lists the others, so it leaves itself out of its own list.
const sections = DOCS_SECTIONS.filter((section) => section.path !== '/docs')
</script>

<template>
  <DocsPage
    title="Documentation"
    lead="Gearswap Lab builds FFXI GearSwap files out of blocks. This is what the blocks mean and what comes out the other end."
  >
    <p>
      A GearSwap file is a set of rules about what to wear and when. Written by
      hand it is Lua, and the rules end up scattered through it — a condition
      here, the gear it guards two hundred lines away. In the Lab you lay the
      same rules out as blocks: what you are dressing for, what you wear for it,
      and what has to be true. The Lua is generated from that, and the file it
      generates is the whole of what you get — nothing in it calls back here.
    </p>

    <p>
      Everything happens on this computer. There is no account and nothing to
      sign in to: projects are saved locally. The Lab goes online only to check
      for a newer version of itself, and to fetch the catalogs you add (the
      starter catalog's projects and recipes come from GitHub when you use
      them).
    </p>

    <h2 class="title is-4">What you need</h2>
    <ul>
      <li><strong>Windower</strong> with the <strong>GearSwap</strong> addon, which is what actually swaps your gear in game.</li>
      <li>
        A library for the file to be written for: <strong>SnugSwap</strong>,
        which you install once, or <strong>Mote-Include</strong>, which comes
        with GearSwap. Each project picks one, and can switch later; see
        <NuxtLink to="/docs/export">Exporting Lua</NuxtLink>.
      </li>
      <li>Your gear. The Lab never sees your character or your inventory — you type or paste the sets in.</li>
    </ul>

    <h2 class="title is-4">How a file gets made</h2>
    <ol>
      <li><strong>Start a project.</strong> One project is one job and produces one file.</li>
      <li>
        <strong>Add the moments you dress for.</strong> These are
        <em>events</em> — idle, engaged, midcast on Cure, a weapon skill
        — and they are the roots of everything else.
      </li>
      <li>
        <strong>Hang gear off them.</strong> Slots written out, sets referenced
        by name, gear that applies only under a condition, a branch per mode
        value. Stacked blocks layer over one another.
      </li>
      <li>
        <strong>Watch the Lua.</strong> The editor shows the generated file
        beside the canvas as you build, so nothing is a surprise at the end.
      </li>
      <li>
        <strong>Export it</strong> into your GearSwap data folder — set the
        folder once in Settings and it is one click.
      </li>
    </ol>

    <p>
      That is the whole loop. The rest of these pages are the details of each
      step.
    </p>

    <h2 class="title is-4">The sections</h2>

    <div class="columns is-multiline docs-contents">
      <div v-for="section in sections" :key="section.path" class="column is-6">
        <NuxtLink class="box docs-card" :to="section.path">
          <h3 class="title is-6 mb-2">{{ section.title }}</h3>
          <p class="is-size-7 has-text-grey">{{ section.blurb }}</p>
        </NuxtLink>
      </div>
    </div>
  </DocsPage>
</template>
