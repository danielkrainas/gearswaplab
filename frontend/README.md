# Gearswap Lab — Frontend

Nuxt 4 app for [Gearswap Lab](../DESIGN.md). Bulma for styling, Pinia for
state, and a typed API client generated from the backend's OpenAPI document.

## Running

```sh
pnpm install
pnpm dev                      # http://localhost:3031
```

The API base defaults to `http://localhost:8099/v1`. Point it elsewhere with
`NUXT_PUBLIC_API_BASE`:

```sh
NUXT_PUBLIC_API_BASE=http://localhost:8095/v1 pnpm dev -p 3100
```

The backend must allow this origin — set `GSL_CORS_ALLOWED_ORIGINS` on the API
to match whatever port the dev server is on.

## The API client is generated

`app/api/schema.gen.ts` is generated from `../backend/api/openapi.yaml` and must
never be edited by hand:

```sh
pnpm generate:api             # re-run after any backend spec change
```

`openapi-fetch` turns those types into a client where the path, body, and
response of every call are checked against the contract — a request the backend
would reject is a type error here first. Regenerate whenever the spec moves;
`pnpm typecheck` will point at whatever no longer lines up.

Two ways to reach the API:

- `useApi()` — the authenticated client. It attaches a valid access token to
  every request (refreshing ahead of expiry) and clears the session on a 401.
  Use it for anything that needs a signed-in user.
- `createApiClient(baseUrl)` — no credentials. Used by the auth store itself and
  for public endpoints like the framework catalog on the landing page.

## Session handling

`app/stores/auth.ts` owns the session:

- The **refresh token** is the only thing persisted (`localStorage`), because it
  is the only thing needed to rebuild a session. The **access token** stays in
  memory and is re-obtained by refreshing on boot — a token in storage is
  readable by any script that gets injected into the page, and the access token
  is the one that opens doors.
- Refreshes are **single-flighted**. The backend rotates refresh tokens and
  treats a replay as theft, so firing two at once would sign the user out.
- `app/plugins/auth.client.ts` restores the session before the app renders.

Because the session is client-side, anything that renders differently for a
signed-in user must wait for hydration. The navbar uses `<ClientOnly>`; pages
behind `middleware: 'auth'` are marked `ssr: false` in `nuxt.config.ts`. Skipping
that pairing produces a hydration mismatch — the server renders a page for a user
it cannot identify, and the client tears it down on redirect.

## Layout

```
app/api/            generated schema + typed client helpers
app/assets/css/     Bulma theme overrides (CSS custom properties)
app/composables/    useApi — the authenticated client
app/layouts/        navbar and footer
app/middleware/     auth route guard
app/pages/          index (landing), login, register, account
app/plugins/        client-side session restore
app/stores/         Pinia auth store
```

## Styling

Bulma 1.x is driven by CSS custom properties, so the theme in
`app/assets/css/main.css` is a handful of variable overrides rather than a SASS
rebuild. Bulma derives both the light and dark palettes from them, and follows
the reader's `prefers-color-scheme` automatically.

## Notes

- `typescript` is pinned to 5.x: `vue-tsc` does not yet work with the TypeScript
  7 native port, which fails at `typescript/lib/tsc`.
- Only the landing, auth, and account pages exist so far. The block canvas, gear
  editor, and codegen preview come with the backend features they depend on
  (DESIGN.md §11).
