# Gearswap Lab — desktop

The Lab as a local desktop app: no account, no server. Projects live in a
SQLite database on your computer, and the generated Lua is written straight
into your GearSwap data folder.

- **Shell:** [Tauri 2](https://tauri.app), Rust in `src-tauri/`
- **UI:** Nuxt 4 as a static SPA (`ssr: false`, hash routing) with Bulma, in `app/`
- **Storage:** SQLite (bundled `rusqlite`), one file in the app's data folder

The block editor, code generation and docs are the web app's (`frontend/`),
copied across; what was a REST call there is a Tauri command here
(`app/lib/backend.ts` ↔ `src-tauri/src/commands.rs`). Sharing, stars,
public browsing and accounts were left out: they need a central server.

## Developing

You need Node 22+, pnpm, a Rust toolchain and
[Tauri's system dependencies](https://tauri.app/start/prerequisites/)
(on Linux: `libwebkit2gtk-4.1-dev` and friends).

```sh
cd app
pnpm install
pnpm app:dev        # the desktop app, with hot reload
pnpm typecheck      # frontend types
(cd src-tauri && cargo test)
pnpm app:build      # installers for this OS, in src-tauri/target/release/bundle
```

Useful environment variables:

| Variable | What it does |
| --- | --- |
| `GSL_DATA_DIR` | Use this folder for the database instead of the OS app-data folder. |
| `GSL_UPDATE_URL` | The update feed. Read at run time, else baked in at build time; defaults to this repository's latest release. Point it at a local `version.json` to test. |
| `GSL_UPDATE_PUBLIC_KEY` | Build time only: the base64 Ed25519 key `version.json` must be signed with. |
| `GSL_ALLOW_SELF_UPDATE=1` | Let a debug build install updates (normally refused, so `pnpm app:dev` never replaces itself). |
| `GSL_MCP_URL`, `GSL_MCP_TOKEN` | For `gearswaplab mcp`: the endpoint and token to relay to, instead of reading them from the app's settings. |

## Recipes and catalogs

`src-tauri/src/library.rs` reads and writes the two file formats that come from
outside a project. Building and applying recipes is done by the page, in
`app/lib/recipe.ts`:

- **Recipe** (`format: "gearswaplab.recipe"`): a `flow` recipe holds a tree of
  whole stacks; a `gear` recipe holds one gear expression. Either kind also
  carries the gear sets and modes the blocks use, followed through sets that
  name other sets and modes that map to sets. When a recipe is added, its
  blocks get fresh ids and go onto the canvas below what is already there.
  Sets and modes the project lacks are added; ones it already has, matched by
  name, are kept as they are. The editor saves recipes through "Save as
  recipe…" on the canvas's right-click menu (`app/lib/blockly/recipes.ts`).
- **Catalog** (`format: "gearswaplab.catalog"`): a name and a list of `items`,
  each `{ kind: "recipe" | "project", name, url, ... }`. A `url` is a web
  address, a path relative to the catalog, or (for catalogs that are local
  files only) a path on disk. Catalogs live in the `catalogs` table (migration
  3) with the copy last fetched, so they can be browsed offline. The page
  names an entry by catalog id and index, and Rust works out the file's
  location from what is stored. Items whose kind this version doesn't know are
  skipped.
- **Starter catalog:** `catalog/catalog.json` is built into the app and added
  on first run under its GitHub address (`STARTER_CATALOG_URL`), once: a
  setting remembers it was added, so removing it sticks. Settings can add it
  back. See [`catalog/`](../catalog/) for how it is generated.

The in-app docs page (`app/pages/docs/recipes.vue`) documents the catalog
format for authors.

## Agents (MCP)

Settings → Agents runs an [MCP](https://modelcontextprotocol.io) server inside
the app (`src-tauri/src/mcp/`), so a user's own agent can work with their
projects:

- **Transport:** Streamable HTTP at `http://127.0.0.1:<port>/mcp` (default port
  7531), answered with plain JSON. A GET is refused with 405, since the server
  never pushes messages.
- **Access:** loopback only. Requests need loopback `Host` and `Origin` headers
  (against DNS rebinding) and `Authorization: Bearer <token>`. The token is in
  the app's database and can be replaced from Settings.
- **stdio:** `gearswaplab mcp` relays stdin/stdout to the running app, for
  clients that launch servers as a command (Claude Desktop). It reads the port
  and token from the app's database, so it needs no configuration.
- **Tools:** `list_projects`, `get_project`, `get_lua`, `get_project_history`,
  `get_flow_reference` (`mcp/reference.md`, the flow format written for
  agents), and, with "Allow changes" on, `create_project`, `set_gear_set`,
  `delete_gear_set`, `update_project`, `restore_version`, `duplicate_project`
  and `export_lua`.
- **Writes** go through the editor's own code: the server asks the window
  (`mcp/bridge.rs` ↔ `app/plugins/mcp-bridge.client.ts` ↔ `app/lib/agent.ts`)
  to tidy the flow, generate the Lua and list dangling references, then
  saves a version whose note names the agent. The window catches up live, or
  warns if it holds unsaved changes.
- **Versions** keep a snapshot of the whole project (migration 2), so any
  version saved since can be restored, from the project page or by an agent.

## Updates

The app checks `version.json` on the latest GitHub release when it starts and
every six hours (both can be turned off in Settings):

```json
{
  "version": "0.2.0",
  "minimumVersion": "0.1.5",
  "notes": "What changed",
  "page": "https://github.com/<owner>/<repo>/releases/latest",
  "platforms": {
    "linux-x86_64":   { "url": "…AppImage", "sha256": "…", "size": 123 },
    "windows-x86_64": { "url": "…portable.zip", "sha256": "…", "executable": "gearswaplab.exe" },
    "macos-aarch64":  { "url": "…app.zip", "sha256": "…" }
  }
}
```

A platform is looked up as `<os>-<arch>`, then `<os>`. The download is checked
against `sha256`, staged next to the app, and swapped in when you press
**Restart** or the next time the app quits: the AppImage on Linux, the
`.app` bundle on macOS, the executable on Windows. If the app can't write to
where it is installed, it offers the release page instead.

With `version.json.sig` beside it and the app built with
`GSL_UPDATE_PUBLIC_KEY`, the feed must also carry a valid Ed25519 signature.

## Releasing

`.github/workflows/app-release.yml` does it all:

1. Bump `version` in `package.json`, `src-tauri/Cargo.toml` and
   `src-tauri/tauri.conf.json` (they must match).
2. Push a tag `v<version>`. CI tests, builds Linux (AppImage, deb, rpm),
   Windows (NSIS, MSI, portable zip) and macOS (Apple silicon and Intel:
   dmg, app zip), writes `version.json` and creates a **draft** release.
3. Review the draft and publish it. From that moment every installed app
   sees the update.

To sign updates (recommended), once:

```sh
python3 tools/sign.py keygen ~/gsl-signing.key   # prints the next two commands
gh secret set UPDATE_SIGNING_KEY < ~/gsl-signing.key
gh variable set UPDATE_PUBLIC_KEY --body <public key>
```

Builds made after that refuse an unsigned feed, so keep the key safe: losing
it means those installs can only be updated by hand.

`tools/publish-update.py` writes `version.json` entries by hand, for a feed
hosted somewhere other than GitHub.

macOS and Windows builds are not code-signed yet, so first launches will
show the usual Gatekeeper / SmartScreen warnings.
