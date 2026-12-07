# Testing

The hard rules in [AGENTS.md](../AGENTS.md) also apply. This file adds the details.

## Integration tests (the default)

- An endpoint flow test covers: happy path, auth and role denial, domain error codes, and races where they matter.
- Integration tests are black-box (`package xxx_test`) and use real HTTP through `apptest.NewServer(t)`.
- `apptest` creates a fresh database on the `DATABASE_URL` server for each test, runs all migrations on it, and drops it at the end.
- `DATABASE_URL` is required. A test fails (it does not skip) when it is missing, or when its host is not `localhost`, `127.0.0.1` or `::1`.
- Tests may use `t.Parallel()`.
- Seed rows and read the database through `s.Pool` (the `*pgxpool.Pool` of the test database). Seeded rows must pass every `CHECK` in the migrations, for example `faculty = '21'` for `eng_student`, and unique, upper-case invite codes.

## Unit tests

- Only for `rules.go`. Cover every case and boundary.
- If a unit test covers an edge case, do not repeat it in an integration test.
- Infra packages (config, httpx helpers) also have unit tests.

## Other

- Run all tests with `make test`.
- There is no coverage percentage gate.
