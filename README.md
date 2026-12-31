# Intania Music Fest 2027 Backend

## Overview

The backend API for **Intania Music Fest 2027**: Chula login, sign-up, invite codes, points, rewards, ticket QR codes and staff scans at the event.

One Go service with one PostgreSQL 18 database. In production it runs on Cloud Run with Cloud SQL.

## Prerequisites

- Go 1.27 (an older Go downloads 1.27 by itself the first time)
- Docker with Docker Compose

## How to run

1. Start the local database:

   ```bash
   make db-up
   ```

   PostgreSQL 18 on `localhost:5432` (user `imf`, password `imf`, database `imf`). `make db-down` stops it and keeps the data.

2. Create your env file:

   ```bash
   cp .env.example .env
   ```

   The defaults already match the local database.

3. Apply the migrations:

   ```bash
   make migrate
   ```

   Until the first migration exists, this stops with `no migration files found`. That is expected.

4. Optional: reset the local data and load the dev seed. This deletes all rows in the local database first, every time:

   ```bash
   make seed
   ```

   It refuses to run unless `DATABASE_URL` points at `localhost`, `127.0.0.1` or `::1`.

5. Start the API with live reload (air rebuilds and restarts it when a `.go` or `.sql` file changes):

   ```bash
   make dev
   ```

   The API runs at `http://localhost:8080`. API docs: http://localhost:8080/docs

6. Check that it works:

   ```bash
   curl http://localhost:8080/healthz   # server is up
   curl http://localhost:8080/readyz    # server can reach the database
   ```

## Tests

```bash
make test
```

Each test gets its own new database and calls the API over real HTTP.

## Commands

| Command | What it does |
|---|---|
| `make db-up` / `make db-down` | Start or stop the local database |
| `make dev` | Run the API with live reload (air) |
| `make test` | Run all tests |
| `make migration name=create_users` | Create a new migration file |
| `make migrate` / `make migrate-down` | Apply new migrations / undo the last one |
| `make seed` | Reset the local DB and load dev seed data (localhost only) |
| `make sqlc` | Generate Go code from the SQL in `db/queries/` |

## Environment variables

See `.env.example`. Keep it up to date when you add a variable.

## Documentation

| Doc | What it covers |
|---|---|
| [`AGENTS.md`](AGENTS.md) | Hard rules, and which doc to read and update. Read it before writing code |
| [`docs/architecture.md`](docs/architecture.md) | Stack, layout, feature packages, module layers |
| [`docs/new-endpoint.md`](docs/new-endpoint.md) | Step-by-step guide: which files to create for a new endpoint |
| [`docs/conventions.md`](docs/conventions.md) | Errors, database, config, logging, comments |
| [`docs/testing.md`](docs/testing.md) | How to write tests |
| [`docs/db/schema.md`](docs/db/schema.md) | What every table and field means |
| [`docs/db/migrations.md`](docs/db/migrations.md) | Rules for a safe migration |
| [`docs/deploy.md`](docs/deploy.md) | How deploys and migrations work |

## Layout

```
cmd/api/                    starts the server
db/migrations/              SQL migrations
db/queries/                 SQL queries
internal/app/               router and middleware
internal/infra/             shared code: config, apierr, httpx, pgx, logging, clock
internal/feature/<module>/  one package per feature
docs/                       database design and deploy guide
```
