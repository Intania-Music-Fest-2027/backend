# Architecture

The hard rules in [AGENTS.md](../AGENTS.md) also apply. This file adds the details.

Go modular monolith, vertical slices ("Clean-lite"). One service, one package per feature.

## Stack

- Go 1.27, module `github.com/Intania-Music-Fest-2027/backend`
- chi v5 router, Huma v2 (`humachi` adapter). `/docs` and `/openapi.json` are served in dev only
- PostgreSQL 18, pgx v5 (`pgxpool`)
- Request timeout: `httpx.Timeout` gives every request a 10-second context deadline. `GET /v1/auth/callback/google` gets 20 seconds because it makes two Google calls (`requestTimeout` and `callbackTimeout` in `internal/app`). Both stay below the 30-second `WriteTimeout` in `cmd/api`. `/readyz` keeps its own 2-second ping.
- Connect timeout: `pgx.NewPool` connects with a 5-second connect timeout when `DATABASE_URL` has no `connect_timeout` or sets it to `0`.
- sqlc for queries. Generated code is committed
- goose v3 for migrations: the CLI for real databases, the library only in `internal/apptest`
- The `sqlc` and `goose` CLIs run through `make`, pinned by version in the Makefile. They are not in `go.mod`

## Layout

```
cmd/api/                    main: config, pool, logger, app.New, http.Server, graceful shutdown
db/                         embed.go: db.Migrations, the embedded goose files
db/migrations/              goose .sql files, read by db/embed.go
db/seeds/                   dev seed .sql files, run by make seed (localhost only, not embedded)
db/queries/                 sqlc .sql files, one per module
internal/app/               app.New: router, middleware, Huma API, /healthz, /readyz, route groups
internal/db/                sqlc output
internal/infra/             config, apierr, httpx, pgx, logging, clock
internal/apptest/           test database and test server
internal/feature/<module>/  one package per feature, created only when the feature is built
```

## A feature package

Each feature is one package, `internal/feature/<module>/`. Create it only when you build the feature.

| File | What goes in it |
|---|---|
| `routes.go` | Huma operations, input and output structs. Maps `db.*` rows to output structs |
| `service.go` | Orchestration, transactions, row locks. Calls sqlc directly. No repository interfaces |
| `rules.go` | Only when pure logic has many cases |

## Rules

- `rules.go` inputs are plain values or a small input struct made for that rule. Time is passed in.
- Interfaces only at external edges: `Storage`, `OIDC`. Everything else is a concrete type.
- A service method that can join a caller's transaction takes `q *db.Queries` as an argument.
- Module layers, from low to high:
  - bottom: points, settings
  - middle: invite, rewards, codes, activities, rank, me, auth
  - top: signup, participants (admin user list and role changes), dashboard, attendance, ticket
- Services that need the current time take a `clock.Clock` (`internal/infra/clock`) from `app.Deps`. `main` passes `clock.System{}`. `app.New` defaults a nil `Clock` to `clock.System{}`. Tests set a fixed time with `apptest.WithNow`. Only a service reads the clock. It passes the time to `rules.go`. No service uses the clock right now.
- `main` and `internal/app` wire services with constructors. No globals for services.
- Routes go under `/v1`. Admin routes go under `/v1/admin`. `/healthz` and `/readyz` are at the root.

## Sign-in and sessions

Module `auth`. Google sign-in (OpenID Connect) is the only login.

1. The browser opens `GET /v1/auth/google/login?account=student|other`. `student` asks Google for `@student.chula.ac.th` accounts only (`hd`), as a hint. The backend sets a 10-minute `imf_oauth` cookie (state, nonce, PKCE verifier) and redirects to Google.
2. Google redirects to `GET /v1/auth/callback/google`. The backend checks the state, exchanges the code, and verifies the ID token. The callback has a 20-second request deadline (see Stack). The account kind comes from the verified email, never from the button: `@student.chula.ac.th` is a student (faculty and class year from the student id), `@chula.ac.th` is a Chula staff account, anything else is external. Students get their user type from the student id; everyone else picks it on the sign-up form. A Chula email must come with the matching `hd` claim.
3. A known user gets the `imf_session` cookie (7 days) and goes to `FRONTEND_URL/`. A new user whose round is open (the same rule as `POST /v1/signup`, `auth.SignUpRound`) gets the `imf_signup` cookie (30 minutes, holds the verified email) and goes to `FRONTEND_URL/register`. That page reads `GET /v1/signup/prefill` (email, student id, faculty, class year, and the user type to fix or pre-select) and posts the form to `POST /v1/signup` (see `users` in [db/schema.md](db/schema.md)). The form may carry `inviterCode` (the `ref` from an invite link); it is applied in the same transaction as the new user. Sign-up sets the session cookie and clears `imf_signup`. A new user whose round is not open gets no cookie and goes to `FRONTEND_URL/login?error=REGISTRATION_CLOSED`. Each step of a new user (`closed`, `to_form`, `signed_up`) adds a row to `signup_events` with `auth.RecordSignupEvent`, for stats (see [db/schema.md](db/schema.md#signup_events)). A failure goes to `FRONTEND_URL/login?error=CODE` (`LOGIN_FAILED`, `STUDENT_ID_INVALID` or `REGISTRATION_CLOSED`).

- Cookies are HMAC-signed with `SESSION_SECRET` and `HttpOnly`. Each cookie kind is signed with its own purpose, so one kind can't be used as another.
- `SameSite` and `Secure` come from `Config.CookiePolicy()` (`internal/infra/config`), and `app.New` passes them to `auth.Config`. All three cookies, and their clear cookies, use the same values:

  | `APP_ENV` | Scheme of `GOOGLE_REDIRECT_URL` | `SameSite` | `Secure` |
  |---|---|---|---|
  | `prod` | any | `Lax` | yes |
  | `dev` | `https` (staging) | `None` | yes |
  | `dev` | `http` or unset (local) | `Lax` | no |

  A dev backend on https gets `SameSite=None; Secure` cookies, so it also works when it is called from another site. Staging login goes only through the Vercel staging frontend, which proxies `/v1/*` to staging, so the browser sees those cookies as first-party (see [deploy.md](deploy.md)). A frontend on localhost can't log in against staging. Run the backend locally instead.

## Allowed origins

The allowed origins are fixed in code (`httpx.OriginAllowed` in `internal/infra/httpx`). There is no env variable.

`https://imf-frontend-opal.vercel.app` is the Vercel staging frontend for the branch `development`. It is an exact match, never a `*.vercel.app` pattern, because anyone can create a `vercel.app` site.

| `APP_ENV` | Allowed origins |
|---|---|
| `prod` | `https://intaniamusicfest.intania.org` |
| `dev` | the prod origin, `http://localhost:<port>`, `https://<one label>.intaniamusicfest.intania.org`, and `https://imf-frontend-opal.vercel.app` |

- CORS (`httpx.CORS`, go-chi/cors) uses `OriginAllowed` through `AllowOriginFunc`, with credentials allowed. A disallowed origin gets no `Access-Control-Allow-Origin` header.
- `httpx.OriginCheck` runs right after CORS. For `POST`, `PUT`, `PATCH` and `DELETE`, a request that has an `Origin` header that is not allowed (including the literal `null`) gets 403 `FORBIDDEN`, and the handler does not run. A request with no `Origin` header (curl, server-to-server, tests) passes. `GET`, `HEAD` and `OPTIONS` are not checked.
- The session holds only the user id. Read the role from the database when you need it.
- Sessions are not stored, so logout only clears the cookie. A copied cookie stays valid until it expires.
- `auth.Service.SessionMiddleware` (chi) reads the cookies on every request and puts the user id and the pending email in the context. It never rejects a request. Handlers read them with `auth.UserID(ctx)` and `auth.PendingEmail(ctx)` when they need the data. They do not use them as the access check.
- Access is set by the group a route is registered on. `registerRoutes` in `internal/app/app.go` is the single route table: it creates the groups with `authSvc.Group(api, level, prefixes...)` (`auth/access.go`) and passes each module the group that matches its routes. `Group` attaches a Huma group middleware (the check) and a group modifier (the OpenAPI `security`, the level, and the 401 and 403 error docs of the level) at the moment the group is created, so nothing registered on it can skip them and registration order does not matter. Modules call plain `huma.Register(group, apierr.WithErrors(op, docs...), handler)`. The level is stored as the OpenAPI `security` of the operation, so `/docs` shows the lock.

  | Level | OpenAPI `security` | Who passes | Denied with |
  |---|---|---|---|
  | `LevelNone` | `[]` | anyone | |
  | `LevelUser` | `session` | a valid `imf_session` cookie (no database query) | 401 `UNAUTHORIZED` |
  | `LevelAdmin` | `session` with scope `admin` | a valid session whose `users.role` is `admin` (staff are denied too) | 401 `UNAUTHORIZED` (signed out, or the session user no longer exists), 403 `FORBIDDEN` |
  | `LevelPending` | `signup` | a valid `imf_signup` cookie (passed Google, not signed up yet) | 401 `UNAUTHORIZED` |

- The group middleware of a `LevelUser`, `LevelAdmin` or `LevelPending` group runs before Huma reads and validates the body (Huma wraps the whole input handling with the middlewares of the API or group the route is registered on), so a signed-out caller gets 401 even when the body is invalid. The role is read from the database on every `LevelAdmin` request (`Service.RequireAdmin`), never stored in the cookie. A database error becomes a 500 with the generic detail. It writes the same problem+json as a handler error. Router-level 404 and 405 and `/docs` do not reach it.
- An operation registered outside an auth group (on the root API or on a plain `huma.NewGroup`) has no check, so the guard is `auth.CheckAccess(api)`. `app.New` runs it after all routes are registered. It panics with the list of operations that were not registered through an `authSvc.Group`, so the server does not start. All groups share one OpenAPI document, so it covers every route. It skips Hidden operations: do not use `Hidden`.
- Do not nest `authSvc.Group` inside another auth group. The outer group's modifier runs last and overwrites the inner `security`, so the docs show the outer level while the check still enforces both. Create every auth group from `api` in `registerRoutes`.
- The group also adds the auth codes of the level to the operation's error docs (401 for every level except none, 403 `FORBIDDEN` for admin). Do not list them again.
- `auth.OIDC` is the external edge. `auth.Google` is the real one; tests use `apptest.FakeOIDC`.

## Not built yet

Add these with the first module that needs them:

- a transaction helper
- a template test database, if tests get slow
