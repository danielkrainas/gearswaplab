// The desktop app's frontend: the same Nuxt editor as the web version, built
// as a static single-page app that Tauri serves from disk.
//
// https://v2.tauri.app/start/frontend/nuxt/
export default defineNuxtConfig({
  compatibilityDate: '2025-07-15',
  devtools: { enabled: false },

  // There is no server: Tauri loads the generated files straight from the
  // bundle, so everything renders on the client.
  ssr: false,

  modules: ['@pinia/nuxt'],

  css: ['bulma/css/bulma.min.css', '~/assets/css/main.css', '~/assets/css/desktop.css'],

  devServer: { host: '127.0.0.1', port: 3032 },

  router: {
    // Routes live after the #, so a reload deep inside the app asks Tauri for
    // index.html rather than for a file that does not exist.
    options: { hashMode: true },
  },

  vite: {
    clearScreen: false,
    envPrefix: ['VITE_', 'TAURI_'],
    server: {
      strictPort: true,
      // Rust rebuilds are tauri's business, not vite's.
      watch: { ignored: ['**/src-tauri/**'] },
    },
  },

  // Nothing to prerender beyond the shell: every route is resolved in the
  // window.
  nitro: {
    prerender: { routes: ['/'] },
    // Blockly draws its zoom buttons and trashcan from a sprite sheet, which
    // it would otherwise fetch from Blockly's own website; the window's
    // content policy only allows the app's own files, so it is served here.
    // (The folder is relative to Nuxt's server folder, beside this file.)
    publicAssets: [{ dir: '../node_modules/blockly/media', baseURL: '/blockly-media', maxAge: 0 }],
  },

  ignore: ['src-tauri/**'],

  app: {
    head: {
      titleTemplate: '%s · Gearswap Lab',
      title: 'Gearswap Lab',
      htmlAttrs: { lang: 'en' },
      meta: [{ charset: 'utf-8' }, { name: 'viewport', content: 'width=device-width, initial-scale=1' }],
    },
  },
})
