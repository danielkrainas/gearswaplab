# Gearswap Lab

A visual authoring environment for FFXI Windower GearSwap scripts — build gear
logic with blocks instead of writing Lua by hand. See [DESIGN.md](DESIGN.md) for
what it is and where it is going.

Gearswap Lab is a desktop app for Windows, macOS and Linux. Everything stays on
your computer: projects live in a local database, and the generated Lua is
saved straight into your GearSwap data folder. There is no account and no
server; the only thing the app fetches is news of a newer version of itself.

Download it from the [latest release](https://github.com/danielkrainas/gearswaplab/releases/latest).

## Developing

The app is in [`app/`](app/README.md): Tauri 2 with a Rust backend, and a Nuxt 4
frontend styled with Bulma.

```sh
cd app
pnpm install
pnpm app:dev
```

[`app/README.md`](app/README.md) covers prerequisites, tests, the self-updater
and cutting a release.
