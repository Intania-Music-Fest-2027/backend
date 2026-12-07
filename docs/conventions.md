# Conventions

The hard rules in [AGENTS.md](../AGENTS.md) also apply. This file adds the details.

## Code comments

- An explanatory comment is allowed only when the code cannot show the reason by itself. Ask the user first.
- Directives are not comments. Keep them: `//go:embed`, `//go:build`, goose `-- +goose` lines, sqlc `-- name:` lines.

## Errors

- Every error body is RFC 9457 `application/problem+json` with an extra stable `code` field (see `internal/infra/apierr`).
- Return errors from handlers with the Huma helpers, for example `huma.Error409Conflict`. `apierr.Install` makes them use the problem type and a `code`.
- Router 404 and 405, `/readyz` 503 and panics use `apierr.Write`.

## Database

- Create migrations with `make migration name=xxx` (sequential numbers). How they run: [deploy.md](deploy.md).
- Set the pool size in `DATABASE_URL` with `pool_max_conns`.
- Daily charts group by `Asia/Bangkok`.
- Table and field meanings: [db/schema.md](db/schema.md).

## Config

- Only the standard library. No env library.
- The app reads real environment variables only. `make` loads `.env`.
- Add every new variable to `.env.example`.

## Logging

- Use `slog` with the context (`InfoContext`, `ErrorContext`).
- Log admin deletes and point adjustments: who, what, when.
