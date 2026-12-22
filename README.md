# Gearswap Lab

A visual authoring environment for FFXI Windower GearSwap scripts: build your
gear logic out of blocks instead of writing Lua by hand.

Gearswap Lab is a free, open-source desktop app for Windows, macOS and Linux,
dedicated to the public domain under [CC0](#license).

![The flow editor, with the Lua it writes beside it](docs/screenshots/04-flow-and-lua.png)

## What it does

- **Blocks instead of Lua.** Lay out what you are dressing for (idle, engaged,
  midcast on Cure, a weapon skill), the gear to wear, and the conditions under
  which it applies. Mode switches, layered overlays and conditions are things
  you can see, not branches buried two hundred lines apart.
- **Gear sets by name.** Define a set once and wear it from anywhere in the flow.
- **Modes.** Idle/DT toggles and the like, with cycle values and keyboard shortcuts.
- **Readable output.** The generated file is plain, commented Lua for
  [SnugSwap](https://github.com/danielkrainas/snugswap) or for Mote-Include
  (the include that comes with GearSwap), whichever you choose per project. The
  editor shows it, coloured, beside the canvas as you build.
- **One-click export** into your GearSwap data folder.
- **History.** Every save is a version with an optional note, and any version
  can be restored.
- **Bring your own agent.** Turn on the built-in MCP server and an AI agent you
  already use (Claude Desktop, Claude Code, or any other MCP client) can read
  your projects, explain them, and, if you allow it, build gear sets and flows
  for you. Every change it makes is a version you can restore.
- **Project files.** Export a project as `.gsl.json` to back it up or hand it
  to a friend, and import theirs.
- **Recipes and catalogs.** Save any stack of blocks as a recipe, with the gear
  sets and modes it uses, and drop it into another project. Add an author's
  catalog, by web address or from a file, to browse their recipes and start new
  projects from their templates. The [starter catalog](catalog/), with a project
  for every job, comes with the app.

## Screenshots

<table>
  <tr>
    <td><img src="docs/screenshots/00-projects.png" alt="Projects, one per job"></td>
    <td><img src="docs/screenshots/06-gear-set-slots.png" alt="A gear set: all sixteen slots, with augments"></td>
  </tr>
  <tr>
    <td align="center">A project for each job</td>
    <td align="center">Gear sets, slot by slot</td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/07-gear-set-lua.png" alt="The same set as a Lua table, ready for //gs export output"></td>
    <td><img src="docs/screenshots/08-mode-editor.png" alt="A mode with three choices, a shortcut and gear per choice"></td>
  </tr>
  <tr>
    <td align="center">Paste what <code>//gs export</code> writes</td>
    <td align="center">Modes with shortcuts and their own gear</td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/10-project-history.png" alt="Project history, every save a version with a note"></td>
    <td><img src="docs/screenshots/14-flow-light.png" alt="The flow editor in the light theme"></td>
  </tr>
  <tr>
    <td align="center">Every save is a version you can restore</td>
    <td align="center">Light and dark themes</td>
  </tr>
</table>

More in [`docs/screenshots/`](docs/screenshots/).

## Install

Download the build for your system from the
[latest release](https://github.com/danielkrainas/gearswaplab/releases/latest):

| System | File |
| --- | --- |
| Windows | `…_x64-setup.exe` (installer), `.msi`, or the portable `.zip` |
| macOS (Apple silicon or Intel) | `.dmg` |
| Linux | `.AppImage` (make it executable and run it), `.deb` or `.rpm` |

The app keeps itself up to date: it checks for a new version when it starts,
downloads it in the background, and installs it when you restart. You can turn
both off in Settings.

**First launch warnings.** The Windows and macOS builds are not code-signed
yet, so the operating system warns you the first time:

- **Windows:** at *"Windows protected your PC"*, click **More info**, then
  **Run anyway**.
- **macOS:** if the app is blocked, open **System Settings → Privacy &
  Security** and click **Open Anyway** next to Gearswap Lab.

Updates the app installs itself do not ask again.

### In game

The files Gearswap Lab writes need:

- [Windower](https://www.windower.net) with the GearSwap addon
- For a project written for SnugSwap:
  [SnugSwap](https://github.com/danielkrainas/snugswap), installed where
  GearSwap can find it. A project written for Mote-Include needs nothing more:
  Mote's include comes with GearSwap.

After exporting, run `//gs reload` in game.

## Privacy

Everything stays on your computer. There is no account, no server and no
telemetry: projects are saved in a local database, and the only thing the app
fetches from the internet is the update feed on this repository's releases,
which you can switch off in Settings.

Catalogs are only fetched when you add or refresh one, or use something from
it. A catalog from the web can only point at other web addresses, never at
files on your computer. The starter catalog comes with the app, so nothing is
fetched for it until you refresh it or use one of its entries, which come from
this repository on GitHub.

The agent server is off until you turn it on. It listens only on this
computer (`127.0.0.1`), refuses requests from web pages, and needs an access
token. What your agent does with what it reads is between you and that
agent's provider.

## Building from source

The app lives in [`app/`](app/): Tauri 2 with a Rust backend, and a Nuxt 4
frontend styled with Bulma. You need Node 22+, pnpm, a Rust toolchain and
[Tauri's system dependencies](https://tauri.app/start/prerequisites/).

```sh
cd app
pnpm install
pnpm app:dev      # run it with hot reload
pnpm app:build    # installers for your system
```

[`app/README.md`](app/README.md) covers the tests, the self-updater, signing
and cutting a release.

## Contributing

Bug reports, ideas and pull requests are welcome; open an
[issue](https://github.com/danielkrainas/gearswaplab/issues) to start. Before
sending a pull request, run `pnpm typecheck` and `cargo test` (in
`app/src-tauri`). By contributing you agree to release your contribution under
the same CC0 dedication as the rest of the project.

## License

Gearswap Lab is dedicated to the public domain under
[CC0 1.0 Universal](LICENSE). To the extent possible under law, its authors
have waived all copyright and related rights to it: use, modify and
redistribute it for any purpose, without asking.

The third-party libraries it is built with (Tauri, Nuxt, Vue, Blockly, Bulma
and others) keep their own licenses.

Gearswap Lab is a fan project, not affiliated with or endorsed by Square Enix
or the Windower team. FINAL FANTASY is a registered trademark of Square Enix
Holdings Co., Ltd.
