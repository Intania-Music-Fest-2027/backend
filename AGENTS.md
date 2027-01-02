# AGENTS.md

Backend of Intania Music Fest 2027. Go 1.27, chi + Huma v2, PostgreSQL 18 with pgx v5, sqlc, goose. One service, one package per feature.

## Read before you work

| Before you... | Read |
|---|---|
| add or change a feature | [docs/architecture.md](docs/architecture.md) |
| add an endpoint | [docs/new-endpoint.md](docs/new-endpoint.md) |
| write code (errors, database, config, logging, comments) | [docs/conventions.md](docs/conventions.md) |
| name something, or write API text or docs | [GLOSSARY.md](GLOSSARY.md) |
| write tests | [docs/testing.md](docs/testing.md) |
| touch tables or queries | [docs/db/schema.md](docs/db/schema.md) |
| write a migration | [docs/db/migrations.md](docs/db/migrations.md) |
| touch workflows or deploy | [docs/deploy.md](docs/deploy.md) |

## Keep docs in sync

Docs are part of the change. If your change makes a doc wrong or incomplete, fix it in the same commit.

| If you change... | Update |
|---|---|
| a migration (table, column, enum, index) | [docs/db/schema.md](docs/db/schema.md) and [schema.dbml](docs/db/schema.dbml) |
| a module, its layer, or a "Not built yet" item | [docs/architecture.md](docs/architecture.md) |
| a code rule or pattern | [docs/conventions.md](docs/conventions.md) |
| a domain word | [GLOSSARY.md](GLOSSARY.md) |
| test setup or `apptest` | [docs/testing.md](docs/testing.md) |
| a workflow, secret or GitHub variable | [docs/deploy.md](docs/deploy.md) |
| an env variable | `.env.example` |
| a make target | Commands below and [README.md](README.md) |

When you finish, list the docs you changed, or write "no docs affected". If a doc and the code disagree and you don't know which is right, ask.

## Commands

| Command | What it does |
|---|---|
| `make db-up` / `make db-down` | Start or stop local Postgres |
| `make dev` | Run the API with live reload (air) |
| `make test` | Start the database, then `go test ./...` |
| `make migration name=xxx` | Create `db/migrations/NNNNN_xxx.sql` |
| `make migrate` / `make migrate-down` / `make migrate-status` | goose up / down / status |
| `make seed` | Reset the local DB and load dev seed data (localhost only) |
| `make sqlc` | Generate `internal/db` |
| `make build` | Build `bin/api` |

## Hard rules

- No comments in code, except `TODO:`, `FIX:`, `TEST:`. Ask the user before adding any other comment.
- Never edit `internal/db` by hand. Run `make sqlc` after changing `db/queries` or `db/migrations`, and commit the result.
- Never change a migration that has run on staging or production. Add a new one. If a migration failed, see [If a migration fails](docs/db/migrations.md#if-a-migration-fails).
- A migration must keep the live version working. Put each destructive change in its own pull request. See [Migration guardrails](docs/db/migrations.md).
- Migrations never run at app start. The deploy runs them before the new version starts. See [Releases with a migration](docs/deploy.md#releases-with-a-migration).
- Handlers never return `db.*` structs.
- A module never imports a higher layer (see docs/architecture.md).
- `rules.go` is pure: no `ctx`, DB, I/O, `db.*` types or `time.Now()`.
- Every endpoint flow needs an integration test.
- No personal data in logs: no names, emails, phone numbers, student ids. Log internal ids.
- Never deploy by hand. Use the workflows.
