---
name: golang-testing
description: Testing methodology for the go-bug-tracker backend
---

# Testing methodology

- **TDD where it pays**: RED → GREEN → REFACTOR for grouping, envelope parsing, quota, retention —
  the logic-dense cores. Write the failing test first.
- **Table-driven tests** with `t.Run(name, ...)` subtests. Name cases by behavior, not number.
- **Fixtures**: keep real Sentry envelope/event JSON samples under `testdata/` and parse them in
  tests — this is how we guarantee SDK compatibility. Capture payloads from real SDKs.
- **Storage tests** run against a temp SQLite file (or `:memory:`), migrated fresh per test.
- **Setup errors** use `t.Fatalf`; **assertions** use `t.Errorf` so multiple failures surface.
- **Concurrency**: any test touching the worker pool, queue, or shared counters runs under `-race`.
- **HTTP tests**: exercise handlers via Fiber's `app.Test(req)`; assert status + envelope shape.

# What must have tests

Envelope parsing (incl. truncated/oversized/compressed), DSN/auth parsing, grouping + fingerprint
substitution, quota/rate-limit (429), retention eviction, issue state transitions (resolve/mute/
regression), source-map resolution.
