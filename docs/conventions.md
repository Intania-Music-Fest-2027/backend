# Conventions

The hard rules in [AGENTS.md](../AGENTS.md) also apply. This file adds the details.

## Code comments

- An explanatory comment is allowed only when the code cannot show the reason by itself. Ask the user first.
- Directives are not comments. Keep them: `//go:embed`, `//go:build`, goose `-- +goose` lines, sqlc `-- name:` lines.

## Errors

- Every error body is RFC 9457 `application/problem+json` with an extra `code` field (see `internal/infra/apierr`).
- Codes are UPPER_SNAKE strings, for example `NOT_FOUND`. The frontend switches on `code`. Each operation lists the codes it can return in its OpenAPI responses (see the `apierr.WithErrors` rule below), so the frontend can generate a TypeScript union per endpoint from `/openapi.json`. There is no shared enum of all codes in the OpenAPI document.
- All codes live in `internal/infra/apierr/codes.go`. Each code has a `Code` constant and one registry entry with its HTTP status and description. The status comes from the registry, so a caller never sets it.
- Add a new code to `codes.go` in alphabetical order, with its status and description.
- Every operation declares the codes it can return with `apierr.WithErrors(huma.Operation{...}, docs...)`. The access level comes from the group it is registered on (`authSvc.Group` in `registerRoutes`). Never set `Errors: []int{...}` on an operation, because it makes Huma point every error status at one shared schema with all codes.
  - `apierr.NewDoc(code, detail)` declares one code. `detail` is a sample of the real detail text. When the code has a detail constant (for example `auth.NotSignedInDetail`), use the same constant in the service, so the docs cannot drift.
  - For each status, the response has `application/problem+json`, a `code` enum with only this operation's codes for that status, and examples. A status with one code has a single unnamed example, so `/docs` shows only the JSON. A status with several codes has one example per code, keyed by the code and with no summary or description, so `/docs` lets the reader switch between them. No example has a label.
  - `INTERNAL_ERROR` (500) is always added, because any handler can fail or panic.
  - An operation with a request body also declares `apierr.BodyDocs(sample)`: `BAD_REQUEST`, `PAYLOAD_TOO_LARGE` and `VALIDATION_FAILED`, with a sample `errors` entry. An operation with validated parameters declares `apierr.ValidationDoc(sample)`.
  - The auth group adds the auth codes of the level (`UNAUTHORIZED`, and `FORBIDDEN` for admin), because the access check returns them. Do not list them again.
- Services and handlers return `apierr.New(apierr.CodeNotFound, "The code does not exist.")`. Huma writes the response. There is no per-module mapping to problem.
- Return apierr errors unwrapped. Other errors (database, I/O) wrap with `%w` as usual. In v2.41.0 Huma still finds a wrapped `*apierr.Problem` with `errors.As` (`huma.go`, the handler error path), so wrapping does not break the code. The rule is still to return apierr errors unwrapped.
- `detail` is a fixed sentence written for the client. It is never `err.Error()` and never user input.
- A 5xx with an empty detail gets the generic server sentence. A registered 5xx code with its own detail keeps it, for example `NOT_READY`.
- A non-apierr error becomes a 500 with the generic detail and no `errors`. Its error text is not sent and not logged, because it may hold personal data.
- The server logs `unhandled_error` with the status, the Go type of the innermost error, and for a pgx `*pgconn.PgError` its SQLSTATE, constraint, table and column. It never logs the message or detail of a database error. A 5xx with no error logs `unhandled_error` with the status only, and Huma's message is dropped.
- For a designed 5xx message, return `apierr.New`. A message passed to a Huma 5xx helper (for example `huma.Error503ServiceUnavailable`) is always replaced with the generic text.
- An unregistered code falls back to `INTERNAL_ERROR` and logs `unknown_error_code` at Error level with the code name. The code name is a developer constant, not personal data.
- In a 4xx response, a plain error is dropped. Only `huma.ErrorDetail` entries (for example one per invalid field) reach the client.
- Huma's own errors (for example `huma.Error409Conflict`) also become problem+json, with a code derived from the status.
- Router 404 and 405 and panics use `apierr.Write(w, apierr.CodeX, detail)`.
- A handler that answers with a redirect instead of an error body (the Google callback) logs a non-apierr error with `apierr.LogUnhandled(ctx, err)`, the same `unhandled_error` line.
- `/readyz` is a Huma operation. When the database is down, it returns `apierr.New(apierr.CodeNotReady, ...)`, which Huma writes as `application/problem+json` with status 503.

## Database

- Create migrations with `make migration name=xxx` (sequential numbers). Rules for a safe migration: [Migration guardrails](db/migrations.md). How they run: [deploy.md](deploy.md).
- Seeds in `db/seeds/` are for local dev only. `make seed` runs them with goose `-no-versioning`, so they are not recorded in `goose_db_version`. Every run resets the data first.
- Set the pool size in `DATABASE_URL` with `pool_max_conns`. Not in code: each environment needs a different value. Current values and the math: [Connection budget](deploy.md#connection-budget).
- Pass the request context to every database call. An API handler whose database call runs past its request deadline (10 seconds) returns 500 `INTERNAL_ERROR`. The Google OAuth callback has a 20-second deadline. Past it, the browser is redirected to `/login?error=LOGIN_FAILED`.
- To turn a duplicate row into a client error, check `pgx.UniqueViolation(err)` (`internal/infra/pgx`). It returns the constraint name, so you can tell which unique key was hit.
- Daily charts group by `Asia/Bangkok`.
- Table and field meanings: [db/schema.md](db/schema.md).

## Config

- Only the standard library. No env library.
- The app reads real environment variables only. `make` loads `.env`.
- Add every new variable to `.env.example`.

## Logging

- Use `slog` with the context (`InfoContext`, `ErrorContext`).
- Log admin deletes and point adjustments: who, what, when.
