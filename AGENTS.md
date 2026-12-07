# AGENTS.md

Backend of Intania Music Fest 2027. A Go modular monolith. One service, one package per feature.

Database schema: [docs/db/schema.md](docs/db/schema.md) (source: [docs/db/schema.dbml](docs/db/schema.dbml)). Other notes are in [docs/](docs/).

## Stack

- Go 1.27 (module `github.com/Intania-Music-Fest-2027/backend`)
- chi v5 router, Huma v2 (`humachi` adapter) for operations. `/docs` and `/openapi.json` are served in dev only
- PostgreSQL 18, pgx v5 (`pgxpool`)
- sqlc for queries (generated code is committed), goose v3 for migrations (CLI for real databases, library in `internal/testkit` only)
- Only the standard library for config. No env library.
- The `sqlc` and `goose` CLIs run through `make`, pinned by version in the Makefile. They are not in `go.mod`.

## Commands

| Command | What it does |
|---|---|
| `make db-up` / `make db-down` | Start or stop local Postgres (Docker Compose) |
| `make migrate` | Apply migrations (goose CLI) |
| `make migrate-down` | Roll back one migration |
| `make migrate-status` | Show applied migrations |
| `make migration name=xxx` | Create `db/migrations/NNNNN_xxx.sql` (sequential number) |
| `make sqlc` | Generate `internal/db` from `db/migrations` and `db/queries` |
| `make dev` | Run the API |
| `make test` | Start the database, then `go test ./...` |
| `make build` | Build `bin/api` |

## Layout

```
cmd/api/              main: config, pool, logger, app.New, http.Server, graceful shutdown
db/migrations/        goose .sql files, embedded (embed.go)
db/queries/           sqlc .sql files, one per module
internal/app/         app.New: router, middleware, Huma API, /healthz, /readyz, route groups
internal/db/          sqlc output. Never edit by hand
internal/platform/    config, apierr, httpx, pgx, logging
internal/testkit/     test database and test server
internal/<module>/    one package per feature, created only when the feature is built
```

## Architecture: Clean-lite, vertical slices

Each feature is one package, `internal/<module>/`. Create it only when you build the feature.

Files in a slice:

- `routes.go`: Huma operations, input and output structs. It maps `db.*` rows to output structs. Handlers never return `db.*` structs.
- `service.go`: orchestration, transactions, row locks. It calls sqlc directly. No repository interfaces.
- `errors.go`: domain errors, for example `ErrInsufficientPoints`.
- `rules.go`: only when pure logic has many cases.

Rules:

- `rules.go` is pure. Inputs are plain values or a small input struct made for that rule. No `ctx`, no DB, no I/O, no `db.*` types, no `time.Now()`. Time is passed in.
- Interfaces only at external edges: `Storage`, `OIDC`. Everything else is a concrete type.
- A service method that can join a caller's transaction takes `q *db.Queries` as an argument.
- Module layers: bottom (points, settings), then middle (invite, rewards, codes, activities, rank, me, auth), then top (signup, participants, dashboard, roles, attendance, ticket). A module never imports a higher layer.
- `main` and `internal/app` wire services with constructors. No globals for services.
- Routes go under `/api/v1`. Admin routes go under `/api/v1/admin`. `/healthz` and `/readyz` are at the root.
- Not built yet, added with the first module that needs them: a `Clock` interface (with a fake for tests), a domain error registry, Postgres `23505` mapping, a template test database.

## Code comments

- No comments in code, except comments that start with `TODO:`, `FIX:` or `TEST:`.
- An explanatory comment is allowed only when it is truly necessary: the code cannot show the reason by itself. Ask the user before you add one.
- Directives are not comments. Keep them: `//go:embed`, `//go:build`, goose `-- +goose` lines, sqlc `-- name:` lines.

## Errors

- Every error body is RFC 9457 `application/problem+json` with an extra stable `code` field (see `internal/platform/apierr`).
- Return errors from handlers with the Huma helpers, for example `huma.Error409Conflict`. `apierr.Install` makes them use the problem type and a `code`.
- Router 404 and 405, `/readyz` 503 and panics use `apierr.Write`.

## Database rules

- Never edit `internal/db` by hand.
- Run `make sqlc` after any change in `db/queries` or `db/migrations`, and commit the result.
- Never change a merged migration. Add a new one.
- Migrations never run at app start. They run with the Migrate workflow (goose CLI), before deploy.
- Daily charts group by `Asia/Bangkok`.

## Logging

- Use `slog` with the context (`InfoContext`, `ErrorContext`).
- No personal data in logs: no names, emails, phone numbers, student ids. Log internal ids.
- Log admin deletes and point adjustments: who, what, when.

## Tests

- Every endpoint flow needs an integration test: happy path, auth and role denial, domain error codes, and races where they matter.
- Integration tests are black-box (`package xxx_test`) and use real HTTP through `testkit.NewServer(t)`. It creates a fresh database on the `DATABASE_URL` server for each test, runs all migrations on it, and drops it at the end.
- `DATABASE_URL` is required. A test fails (it does not skip) when it is missing, or when its host is not `localhost`, `127.0.0.1` or `::1`.
- Unit tests are only for `rules.go`, and they cover every case and boundary. If a unit test covers an edge case, do not repeat it in an integration test.
- Platform packages (config, httpx helpers) have unit tests.
- Tests may use `t.Parallel()`.
- There is no coverage percentage gate.

## CI/CD

Workflows are in `.github/workflows/`. Never deploy by hand. Deploy through them.

- `pr-checks.yml`: pull requests, and reused by the deploy workflows. `go vet`, `goose validate`, `go test` with a Postgres 18 service.
- `deploy-dev.yml`: push to `dev` deploys dev. `deploy-prod.yml`: manual run on `main` with confirm `DEPLOY_PROD` deploys prod. Runs `pr-checks.yml`, then builds the image, deploys a Cloud Run candidate, checks `/readyz`, then moves traffic.
- `migrate.yml`: manual, choose `dev` or `prod`. Cloud SQL backup, then `goose up` through the Cloud SQL Auth Proxy. Run it before the deploy.

Required environment vars and secrets are listed in [README.md](README.md).
