# Gearswap Lab

A visual authoring environment for FFXI Windower GearSwap scripts — build gear
logic with blocks instead of writing Lua by hand. See [DESIGN.md](DESIGN.md) for
what it is and where it is going.

Two pieces:

```
backend/     Go API — persistence, auth, the OpenAPI contract (backend/README.md)
frontend/    Nuxt 4 app — the editor and client-side codegen (frontend/README.md)
```

## Prerequisites

- Go 1.25+
- Node 20+ and pnpm
- Docker, for the development database

## Getting started

**1. Start the database.** From this directory:

```sh
docker compose up -d --wait
```

PostgreSQL comes up on `127.0.0.1:5433` (5432 is usually already taken by a
locally installed one). Its data lives in `.local-data/postgres`.

**2. Run the migrations and the API.** In a second terminal:

```sh
cd backend
make migrate-up GSL_DATABASE_URL=postgres://postgres:postgres@127.0.0.1:5433/gearswaplab?sslmode=disable
make dev                      # http://localhost:8099
```

`make dev` points at the compose database on its own; `make run` uses whatever
`GSL_DATABASE_URL` you have exported, or the one in `backend/.env`.

**3. Run the frontend.** In a third terminal:

```sh
cd frontend
pnpm install
pnpm dev                      # http://localhost:3031
```

That is the whole loop — the defaults on both sides already agree, so nothing
needs configuring to get a working app in the browser.

## Ports

| What                | Where                    | Override                                    |
| ------------------- | ------------------------ | ------------------------------------------- |
| Frontend dev server | `http://localhost:3031`  | `pnpm dev --port …`                         |
| API                 | `http://localhost:8099`  | `GSL_ADDR`                                  |
| Database            | `127.0.0.1:5433`         | `GSL_POSTGRES_PORT`                         |

If you move either app, both sides have to be told: the frontend needs
`NUXT_PUBLIC_API_BASE` pointed at the API, and the API needs the frontend's
origin in `GSL_CORS_ALLOWED_ORIGINS`, or the browser's requests fail CORS.

## Configuration

The API reads its configuration from the environment, and from `backend/.env`
when that file exists — copy `backend/.env.example` to it and edit. Exported
variables win over the file, and `.env` is gitignored, so what is on your
machine stays there. Only `GSL_DATABASE_URL` is required in development.
Discord sign-in is optional — leave its credentials unset and those endpoints
answer `503`.

## Working on it

```sh
cd backend  && make test      # database integration tests are skipped
cd backend  && make generate  # regenerate server code after an OpenAPI change
cd frontend && pnpm generate:api   # regenerate the typed client after the same
cd frontend && pnpm typecheck
```

`backend/api/openapi.yaml` is the source of truth for the API surface: both the
Go server code and the frontend's client are generated from it, so an API change
starts there. `make help` in `backend/` lists the rest of the targets.
