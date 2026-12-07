# Intania Music Fest 2027: Backend

Go API for Intania Music Fest 2027. One service on Cloud Run with PostgreSQL 18. Database schema: [docs/db/schema.md](docs/db/schema.md) (source: [docs/db/schema.dbml](docs/db/schema.dbml)).

## Prerequisites

- Go 1.27 (Go 1.21 or newer downloads the right toolchain from `go.mod` by itself)
- Docker with Compose

## Quick start

```sh
cp .env.example .env
make db-up
make migrate
make dev
```

The API listens on http://localhost:8080. In dev, the docs are at `/docs` and the spec at `/openapi.json`. Health checks: `/healthz` and `/readyz`. To run in prod mode locally, use `make dev APP_ENV=prod`.

## Commands

| Command | What it does |
|---|---|
| `make db-up` / `make db-down` | Start or stop local Postgres |
| `make migrate` / `make migrate-down` | Apply migrations / roll back one |
| `make migrate-status` | Show which migrations are applied |
| `make migration name=xxx` | Create a new migration file |
| `make sqlc` | Generate `internal/db` (skips when `db/queries` has no `.sql` file). |
| `make dev` | Run the API |
| `make test` | Start Postgres and run all tests |
| `make build` | Build `bin/api` |

## Environment variables

`.env` is read by `make`. Copy it from `.env.example`.

| Variable | Required | Default | Description |
|---|---|---|---|
| `APP_ENV` | no | `dev` | `dev` or `prod`. In `prod`, logs are JSON for Cloud Logging and `/docs` and `/openapi.json` are off |
| `PORT` | no | `8080` | HTTP port |
| `DATABASE_URL` | yes | | Postgres connection URL. Set the pool size in it with `pool_max_conns`, for example `...?sslmode=disable&pool_max_conns=10` (default is the greater of 4 or the CPU count) |
| `CORS_ORIGINS` | no | empty | Comma-separated origins allowed to call the API with cookies. Empty means no CORS |
| `TEST_DATABASE_URL` | tests only | set by `make test` | A server where the user can run `CREATE DATABASE`. Each test gets its own database |

## Layout

```
cmd/api                the API binary
db/migrations          goose SQL migrations
db/queries             sqlc queries
internal/app           router and wiring
internal/platform      shared code: config, errors, http, pgx, logging
internal/testkit       test helpers
```

Architecture rules and test rules are in [AGENTS.md](AGENTS.md). More notes are in [docs/](docs/).

## Deploy and migrate

The API runs on Cloud Run. Order for a release: run the **Migrate** workflow (manual), then deploy. The API never runs migrations itself.

| Workflow | Trigger | What it does |
|---|---|---|
| PR Checks | pull request | `go vet`, `goose validate`, `go test` |
| `deploy-dev.yml`, `deploy-prod.yml` | push to `dev` deploys dev. Manual run on `main`, type `DEPLOY_PROD`, deploys prod | Test, build image, deploy a Cloud Run candidate, health check, then move traffic |
| Migrate | manual, choose `dev` or `prod`, type `MIGRATE_DEV` or `MIGRATE_PROD` | Cloud SQL backup, then `goose up` through the Cloud SQL Auth Proxy. Prod runs only from `main` |

Set these in the GitHub environments `dev` and `prod`.

| Name | Kind | Used by | Description |
|---|---|---|---|
| `GCP_WORKLOAD_IDENTITY_PROVIDER` | secret | deploy, migrate | Workload Identity Federation provider |
| `GCP_SERVICE_ACCOUNT` | secret | deploy, migrate | Service account the workflows act as |
| `DATABASE_URL` | secret | migrate | Connection URL to `127.0.0.1:5432` (the proxy) |
| `GCP_PROJECT_ID` | var | deploy, migrate | Google Cloud project |
| `GCP_REGION` | var | deploy | Cloud Run and Artifact Registry region |
| `GAR_REPOSITORY` | var | deploy | Artifact Registry repository |
| `CLOUD_RUN_SERVICE` | var | deploy | Cloud Run service name |
| `CLOUD_RUN_RUNTIME_SERVICE_ACCOUNT` | var | deploy | Service account of the running service |
| `CLOUD_SQL_CONNECTION_NAME` | var | deploy, migrate | `project:region:instance` |
| `CLOUD_SQL_INSTANCE_NAME` | var | migrate | Instance name, for backups |
| `CORS_ORIGINS` | var | deploy | Comma-separated origins |
| `CLOUD_RUN_MIN_INSTANCES` | var, optional | deploy | Overrides the workflow default (dev `0`, prod `0`) |
| `CLOUD_RUN_MAX_INSTANCES` | var, optional | deploy | Overrides the workflow default (dev `1`, prod `3`) |
| `CLOUD_RUN_MEMORY` | var, optional | deploy | Overrides the workflow default (dev: Cloud Run default, prod `512Mi`) |

`DATABASE_URL` for Cloud Run is set by hand in Secret Manager and linked to the service in Cloud Run. The deploy workflows do not change it.
