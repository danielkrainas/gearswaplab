<script setup lang="ts">
import { createApiClient, type FrameworkTarget } from '~/api/client'

useHead({ title: 'Build GearSwap files without writing Lua' })

const auth = useAuthStore()
const config = useRuntimeConfig()

/**
 * The framework catalog is public, so the landing page can show what it can
 * generate for straight from the API. If the backend is not up, the strip
 * simply does not render — a marketing page should not fail over a detail.
 */
const { data: frameworks } = await useAsyncData<FrameworkTarget[]>(
  'frameworks',
  async () => {
    const { data } = await createApiClient(config.public.apiBase).GET('/frameworks')
    return data ?? []
  },
  { default: () => [], server: false },
)

const features = [
  {
    icon: '🧩',
    title: 'Blocks, not Lua',
    body: 'Compose registrations, gear sets, and conditions as blocks. The Lua is generated for you — clean, readable, and self-contained.',
  },
  {
    icon: '🎚',
    title: 'Modes you can see',
    body: 'Define the modes you cycle in game, then branch on them visually. No more hunting through a file to find where a mode is read.',
  },
  {
    icon: '📚',
    title: 'Reusable gear sets',
    body: 'Name a set once and reference it from anywhere in the job, or promote it to an account-wide library you can pull into any project.',
  },
  {
    icon: '📋',
    title: 'Paste from //gs export',
    body: 'Every gear editor has a raw Lua table tab, so exporting from the game and pasting it in is a first-class way to fill a set.',
  },
  {
    icon: '🔁',
    title: 'Share the logic, keep your gear',
    body: 'Recipes are shareable fragments with the gear stripped out. Hand someone your SIRD pattern without handing them your inventory.',
  },
  {
    icon: '🍴',
    title: 'Public projects, forkable',
    body: 'Publish a finished job for anyone to read, or fork someone else’s into your own account and make it yours.',
  },
]

const steps = [
  { n: '1', title: 'Pick a job and a target', body: 'Start a project, choose the framework version it generates for.' },
  { n: '2', title: 'Build the tree', body: 'Drop in registrations, gear sets, and conditions. Preview the Lua as you go.' },
  { n: '3', title: 'Drop it in Windower', body: 'Export a single self-contained file. Nothing phones home.' },
]
</script>

<template>
  <div>
    <section class="hero is-landing is-medium">
      <div class="hero-body">
        <div class="container">
          <div class="columns is-vcentered is-variable is-8">
            <div class="column is-6">
              <p class="tag is-primary is-light mb-4">For FFXI Windower</p>

              <h1 class="title is-1">
                Build GearSwap files
                <span class="has-text-primary">without writing Lua</span>
              </h1>

              <p class="subtitle is-4 mt-4 has-text-grey">
                Gearswap Lab is a visual authoring environment for FFXI GearSwap
                configurations. Lay out your gear logic as blocks and get clean,
                readable Lua out the other end.
              </p>

              <div class="buttons mt-5">
                <ClientOnly>
                  <template v-if="auth.isAuthenticated">
                    <NuxtLink class="button is-primary is-medium" to="/account">
                      Go to your account
                    </NuxtLink>
                  </template>
                  <template v-else>
                    <NuxtLink class="button is-primary is-medium" to="/register">
                      Create a free account
                    </NuxtLink>
                    <NuxtLink class="button is-medium" to="/login">Sign in</NuxtLink>
                  </template>

                  <template #fallback>
                    <NuxtLink class="button is-primary is-medium" to="/register">
                      Create a free account
                    </NuxtLink>
                    <NuxtLink class="button is-medium" to="/login">Sign in</NuxtLink>
                  </template>
                </ClientOnly>

                <!-- The one way in that does not ask who you are. -->
                <NuxtLink class="button is-medium is-ghost" to="/docs">
                  Read the docs
                </NuxtLink>
              </div>

              <p v-if="frameworks && frameworks.length" class="is-size-7 has-text-grey mt-4">
                Generates for
                <span v-for="(target, index) in frameworks" :key="target.id + target.version">
                  <span class="has-text-weight-semibold">{{ target.name }} {{ target.version }}</span>
                  <span v-if="index < frameworks.length - 1">, </span>
                </span>
              </p>
            </div>

            <div class="column is-6">
              <div class="code-preview">
                <div class="code-preview-bar">
                  <span class="code-preview-dot" />
                  <span class="code-preview-dot" />
                  <span class="code-preview-dot" />
                </div>
                <pre v-pre><code>-- Generated by Gearswap Lab
local idle_dt = {
  head = "Volte Cap",
  body = "Councilor's Garb",
  neck = "Loricate Torque +1",
}

-- Cure potency, with light obi when the weather agrees
snug.midcast("Cure", snug.when(
  snug.weather_matches("light"),
  snug.combine(sets.cure, { waist = "Hachirin-no-Obi" }),
  sets.cure
))

snug.idle(snug.mode_switch("IdleMode", {
  Normal = sets.idle,
  DT     = idle_dt,
}))</code></pre>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="section">
      <div class="container">
        <h2 class="title is-3 has-text-centered">What it gives you</h2>
        <p class="subtitle is-6 has-text-centered has-text-grey mb-6">
          The parts of a GearSwap file that are hardest to keep straight, made visible.
        </p>

        <div class="columns is-multiline">
          <div v-for="feature in features" :key="feature.title" class="column is-4">
            <div class="card feature-card">
              <div class="card-content">
                <span class="feature-icon mb-4" aria-hidden="true">{{ feature.icon }}</span>
                <h3 class="title is-5">{{ feature.title }}</h3>
                <p class="has-text-grey">{{ feature.body }}</p>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="section has-background-primary-soft">
      <div class="container">
        <h2 class="title is-3 has-text-centered mb-6">How it works</h2>

        <div class="columns">
          <div v-for="step in steps" :key="step.n" class="column">
            <div class="has-text-centered">
              <span class="feature-icon mb-4">{{ step.n }}</span>
              <h3 class="title is-5">{{ step.title }}</h3>
              <p class="has-text-grey">{{ step.body }}</p>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="section">
      <div class="container has-text-centered">
        <h2 class="title is-3">Ready to stop hand-editing Lua?</h2>
        <p class="subtitle is-6 has-text-grey">
          Free, and your projects stay private unless you publish them.
        </p>

        <ClientOnly>
          <NuxtLink v-if="!auth.isAuthenticated" class="button is-primary is-medium" to="/register">
            Create a free account
          </NuxtLink>
          <NuxtLink v-else class="button is-primary is-medium" to="/account">
            Go to your account
          </NuxtLink>

          <template #fallback>
            <NuxtLink class="button is-primary is-medium" to="/register">
              Create a free account
            </NuxtLink>
          </template>
        </ClientOnly>
      </div>
    </section>
  </div>
</template>
