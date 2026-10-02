# Tablewise

A weekly meal-planning web app. Select recipes for breakfast, lunch, dinner, and snacks across the week, and Tablewise generates a consolidated grocery list — merging ingredient quantities across recipes automatically.

> **Status:** In progress. Specs, requirements, schema, and API contract are done. Backend scaffold exists with `POST /api/v1/auth/signup` working end to end; the rest of the API contract still needs implementing.

## Docs

- [`docs/mvp-spec.md`](./docs/mvp-spec.md) — feature scope for v1
- [`docs/mvp-requirements.md`](./docs/mvp-requirements.md) — functional/non-functional requirements, testable and traceable to the spec
- [`docs/db-schema.md`](./docs/db-schema.md) — normalized (3NF) Postgres schema
- [`docs/api-contract.md`](./docs/api-contract.md) — REST endpoints, request/response shapes, mapped to requirements
- [`docs/ingredient-identity.md`](./docs/ingredient-identity.md) — how duplicate/similar ingredients get resolved (autocomplete at entry time vs. ambiguity resolution at grocery-list time)
- [`docs/starter-recipes-seed.json`](./docs/starter-recipes-seed.json) — the starter recipe set loaded by `go run ./cmd/seed` (see Backend below)
- [`docs/roadmap.md`](./docs/roadmap.md) — post-MVP feature ideas, not yet scoped
- [`docs/brand/brand-guide.md`](./docs/roadmap.md) — captures the brand decisions made during planning

## Tech stack

- **Backend:** Go, Postgres, JWT auth (short-lived access token + revocable refresh token), golang-migrate for versioned schema migrations
- **Frontend:** React, Vite, TypeScript
- **PWA:** vite-plugin-pwa (installable, mobile-first)

## Project structure

Mono-repo — frontend and backend live together since they change in lockstep during MVP development.

```
tablewise/
├── backend/        # Go API server
├── frontend/        # React/Vite/TS app
├── docs/            # specs, requirements, schema, API contract, roadmap, brand details
└── README.md
```

## Getting started

*(Placeholder — fill in as the actual scaffolding is built.)*

### Prerequisites
- Go (version TBD)
- Node.js + npm/pnpm
- Postgres (local instance or Docker container)

### Backend
```bash
docker compose up -d db          # from repo root; needs .env (see below)
cd backend
migrate -database "$DATABASE_URL" -path migrations up
go run ./cmd/seed                # loads docs/starter-recipes-seed.json + backend/seeds/ingredient_densities.csv; safe to re-run (upserts)
go run ./cmd/server
```

`scripts/gen-sqls-config.sh` regenerates `.sqls.yml` (the SQL language-server config) from `.env`, so database credentials live in one place. Run it whenever the Postgres values in `.env` change.

Run tests (the `auth` package integration-tests `Signup` against a real Postgres instance rather than mocking the DB — set `DATABASE_URL`, or keep a repo-root `.env`, before running):
```bash
cd backend
go test ./...
```

### Frontend
```bash
cd frontend
npm install
npm run dev
```

### Environment variables
Backend will need at minimum:
- `DATABASE_URL`
- `JWT_SIGNING_SECRET`
- `ACCESS_TOKEN_TTL` / `REFRESH_TOKEN_TTL`
- `FRONTEND_ORIGIN` — for CORS; defaults to `http://localhost:5173` (the Vite dev server)
- `ENVIRONMENT` — `development` or `production`; controls whether the refresh cookie is marked `Secure` (a `Secure` cookie is dropped by some browsers over plain `http://localhost`, so keep this `development` for local dev)

(Exact list to be finalized once the backend scaffold exists — track in a `.env.example` file at that point.)

## License

Not yet decided — see the open-core vs. closed-source discussion in project notes. No license file until this is settled.
