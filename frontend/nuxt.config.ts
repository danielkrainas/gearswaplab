// https://nuxt.com/docs/api/configuration/nuxt-config
export default defineNuxtConfig({
  compatibilityDate: '2025-07-15',
  devtools: { enabled: true },

  modules: ['@pinia/nuxt'],

  devServer: { port: 3031 },

  css: ['bulma/css/bulma.min.css', '~/assets/css/main.css'],

  // Pages behind the auth guard render on the client only. The session lives
  // in localStorage, so the server cannot know who is asking: rendering them
  // server-side produces markup for a user we have not identified yet, which
  // the client then throws away when the guard redirects — a hydration
  // mismatch. Marketing and auth pages keep SSR.
  routeRules: {
    '/account': { ssr: false },
    '/welcome': { ssr: false },
    '/account/**': { ssr: false },
    '/projects/**': { ssr: false },
  },

  runtimeConfig: {
    public: {
      // Where the Go API lives. Override with NUXT_PUBLIC_API_BASE.
      apiBase: 'http://localhost:8099/v1',
    },
  },

  app: {
    head: {
      titleTemplate: '%s · Gearswap Lab',
      title: 'Gearswap Lab',
      htmlAttrs: { lang: 'en' },
      meta: [
        { charset: 'utf-8' },
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
        {
          name: 'description',
          content:
            'A visual authoring environment for FFXI Windower GearSwap scripts. Build gear logic with blocks instead of Lua.',
        },
      ],
    },
  },
})
