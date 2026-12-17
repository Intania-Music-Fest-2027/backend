# Testing

The hard rules in [AGENTS.md](../AGENTS.md) also apply. This file adds the details.

## Integration tests (the default)

- Every endpoint flow must have an integration test. It covers the happy path and each bad path the endpoint can return: invalid input, auth and role denial, not found, and domain error codes (for example a feature that is closed). Add race tests where they matter.
- Integration tests are black-box (`package xxx_test`) and use real HTTP through `apptest.NewServer(t)`.
- `apptest` creates a fresh database on the `DATABASE_URL` server for each test, runs all migrations on it, and drops it at the end.
- `DATABASE_URL` is required. A test fails (it does not skip) when it is missing, or when its host is not `localhost`, `127.0.0.1` or `::1`.
- Tests may use `t.Parallel()`.
- A test that depends on the current time starts the server with `apptest.NewServer(t, apptest.WithNow(t0))`. The services then see `t0` as now. Without the option they use the real clock.
- A test that needs another environment or redirect URL starts the server with `apptest.WithEnv(config.EnvProd)` or `apptest.WithGoogleRedirectURL(url)`. The default is `dev` with no redirect URL, so cookies are `SameSite=Lax` and not `Secure`.
- Send requests with `s.Do(t, method, path, body)`. It JSON-encodes `body` (when not nil) and returns the status, headers and body. `resp.Code(t)` reads the problem `code`, and `resp.Cookie(name)` reads a `Set-Cookie`. `s.DoWithHeader(t, method, path, body, header)` is `Do` with extra request headers, for example `Origin`. The client keeps cookies and does not follow redirects.
- Sign in with `s.LoginAs(t, email)`. It runs the Google flow against `s.OIDC`, a fake Google, so the user must already exist (`s.SeedUser(t, email)` adds a minimal `other` user). For login tests, use `s.GoogleLogin(t, claims)`, or `s.StartGoogleLogin` and `s.FinishGoogleLogin` to control each step. `s.OIDC.ExchangeDeadline()` returns the context deadline the fake Google saw in its last code exchange, to check the callback's request budget.
- Seed rows and read the database through `s.Pool` (the `*pgxpool.Pool` of the test database). Seeded rows must pass every `CHECK` in the migrations, for example `faculty = '21'` for `eng_student`, and unique, upper-case invite codes.

## Unit tests (only when needed)

- Add a unit test only when an integration test cannot cover a case well, for example pure logic in `rules.go` with many cases and boundaries.
- Do not test the same case in both a unit test and an integration test.
- Infra packages (config, httpx helpers) have unit tests, because they have no endpoint to test through.

## Keep tests lean

- Test each behaviour once, at the highest level that covers it.
- Do not test trivial code, generated code (`internal/db`) or the libraries we use.
- Add a test for a real case or a bug, not to raise coverage.

## File layout

Every `_test.go` file uses this order, so a reader sees what is tested before how:

1. `package`, imports, and types the tests share.
2. All `Test*` functions. Group related tests together, for example error cases, then success cases.
3. All helper functions, in the order the tests first use them.

## Other

- Run all tests with `make test`.
- There is no coverage percentage gate.
