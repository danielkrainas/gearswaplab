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
