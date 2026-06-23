---
name: golang-patterns
description: Idiomatic Go patterns for the go-bug-tracker backend
---

# Idiomatic Go

- **Simplicity over cleverness.** Clear, boring code wins. Small functions, early returns.
- **Make the zero value useful.** A struct should be usable without a constructor where sensible.
- **Accept interfaces, return structs.** Define the interface at the consumer, not the producer.
- **Explicit errors.** No panics in normal flow. Wrap with `%w`; check with `errors.Is`/`errors.As`.
- **`context.Context` first arg** on every function that does I/O or can block. Propagate, don't store.
- **No global state.** Dependencies are passed in (constructor injection). Config parsed once at boot.
- **Concurrency**: prefer a bounded worker pool over unbounded goroutines. Always have a shutdown
  path (context cancellation). Run concurrency-sensitive tests with `-race`.

# Project-specific

- Domain packages never import Fiber or `internal/transport`. HTTP concerns stay in the transport layer.
- The digest worker is the place for slow work; the ingest handler must return fast.
- Isolate SQLite-specific SQL so a Postgres adapter stays feasible.
- Preserve raw event JSON; derive denormalized columns (type, value, last-frame) for fast lists.
