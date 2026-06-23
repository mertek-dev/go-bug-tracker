# Testing strategy

## Principles

- **Tests ship with code.** No feature change merges without tests (CLAUDE.md rule 4).
- **TDD for logic-dense cores**: envelope parsing, DSN/auth, grouping/fingerprint, quota/rate-limit,
  retention eviction, issue state machine, source-map resolution. Write the failing test first.
- **Real fixtures = real compatibility.** Capture actual envelopes/events from real Sentry SDKs
  (python, go, javascript/browser, node) into `internal/ingest/testdata/`. Compatibility is proven
  against these, not hand-waved.

## Backend (Go, stdlib `testing`)

- Table-driven tests, `t.Run` subtests, `*_test.go` beside the code.
- **Unit**: pure logic (grouping, parsers, quota math, backoff) with no I/O.
- **Storage**: run against a fresh temp-file (or `:memory:`) SQLite, migrated per test; assert repo
  behavior and idempotency (`event_id` uniqueness).
- **HTTP/integration**: drive handlers via `app.Test(req)`; assert status codes, the ingest `200`/
  `429`/`413`/`403` matrix, and the App API envelope shape.
- **End-to-end ingest**: POST a captured envelope → assert a job is enqueued → run digest inline →
  assert the resulting `Issue`/`Event`/grouping/counts. This is the highest-value test class.
- **Concurrency**: anything touching the worker pool, queue, or shared counters runs under `-race`.

## Frontend (Vitest + Testing Library)

- Co-located `*.test.tsx`. Test behavior via roles/text, not implementation details.
- Cover the data-dense surfaces: stacktrace rendering (in-app vs system frames, highlighted line),
  issue-list filtering (nuqs URL sync), severity rendering, empty/loading states.
- i18n: reference message keys via `m.*` in tests, never hardcoded English.

## Gates (must pass before "done")

- Backend: `go build ./...` · `go vet ./...` · `go test ./...` (`-race` where relevant).
- Frontend: `bun run format` · `bunx biome check` · `bun run test` · `bunx tsc --noEmit`.
- API: `bunx @redocly/cli lint docs/openapi.yaml` when the API changed.

## Coverage posture

No hard percentage gate; instead, **every contract in `docs/steering/` has at least one test that
pins it**. The compatibility fixtures and the grouping table are the load-bearing suites.
