# Architecture

## System shape

```
                       ┌─────────────────────────────────────────────┐
   Sentry SDKs ───────▶│  Fiber HTTP  (internal/transport/http)        │
   (any language)      │   /api/{project_id}/envelope/  /store/        │
                       │   /api/* REST for the SPA   + embedded ui/dist │
                       └───────────────┬──────────────┬────────────────┘
                                       │ ingest         │ REST
                                       ▼                ▼
                         ┌───────────────────┐   ┌──────────────────┐
                         │ internal/ingest   │   │ domain services  │
                         │ auth·quota·decode │   │ issues·events·   │
                         │ ·envelope parse   │   │ performance·     │
                         └─────────┬─────────┘   │ releases·alerts… │
                    persist raw +  │ enqueue      └────────┬─────────┘
                    blob store     ▼                       │
                         ┌───────────────────┐             │
                         │ internal/jobs     │ durable queue (SQLite)
                         │ worker pool       │             │
                         └─────────┬─────────┘             │
                                   ▼                       ▼
                         ┌───────────────────┐   ┌──────────────────┐
                         │ internal/digest   │──▶│ storage/sqlite + │
                         │ group·store·      │   │ storage/blob     │
                         │ retain·alert      │   └──────────────────┘
                         └───────────────────┘
```

## The ingest / digest split (the central decision)

Borrowed from bugsink. The HTTP **ingest** path must return in milliseconds under load, so it does
only cheap, bounded work:

1. Resolve `sentry_key` (header → querystring → envelope `dsn`) and look up the project.
2. Enforce per-project + global **quota** → `429` with `X-Sentry-Rate-Limits` if exceeded.
3. Decode `Content-Encoding` (gzip/deflate/br) under **dual size caps** (compressed + decompressed).
4. **Stream-parse** the envelope, writing each retained item (event/transaction/session/…) to a
   temp file in the blob store. Discard unsupported item types gracefully.
5. Enqueue a **digest job** referencing the persisted items and return `200 {"id": event_id}`.

The **digest** worker (a bounded pool consuming the durable queue) does the expensive work:

- Validate + normalize the payload; resolve source maps for JS frames.
- Compute the grouping key → find/create `Grouping` → find/create `Issue` (`docs/steering/grouping.md`).
- Persist the `Event` (raw JSON inline or in blob store) + denormalized columns.
- Update denormalized counts, `first_seen`/`last_seen`, release associations.
- Detect **regression** (event in a release after the issue was resolved) → reopen + `TurningPoint`.
- Run **retention eviction** if the project is over its event cap.
- Evaluate **alert rules** and enqueue notification jobs (email/webhook/slack).

Rationale (quoted bugsink intent): *"keep the server responsive in times of peak load."* A burst of
events cannot stall intake because grouping/DB work is decoupled behind the queue.

## Layering & dependency rules

- `cmd/server` — bootstrap: parse config, open DB, run migrations, build services, start HTTP +
  worker pool, handle signals/graceful shutdown. Also hosts the `migrate` subcommand.
- `internal/transport/http` — **only** Fiber importer. Routes, middleware, handlers, error envelope,
  embedded SPA serving.
- **Domain packages** (`ingest`, `digest`, `issues`, `events`, `performance`, `releases`, `monitors`,
  `dashboards`, `sourcemaps`, `alerts`, `projects`, `auth`) — pure Go, `context.Context` on all I/O,
  no Fiber, no transport imports. Each exposes a service + repository interface.
- `internal/storage/{sqlite,blob}` — persistence. SQLite-isms isolated for a future Postgres adapter.
- `internal/jobs` — worker pool + durable SQLite-backed queue with retry/backoff.

## Data flow for one error event

SDK → `POST /api/42/envelope/` → ingest (auth/quota/decode/parse) → blob temp file + job enqueued →
`200` → digest worker → group → store `Event`+`Issue` → eviction check → alert rules → email/slack.

## Storage strategy

- **Hot/relational** in SQLite: projects, issues, groupings, events (metadata + denormalized
  columns), transactions/spans, sessions, releases, monitors, users, sessions, alert rules, jobs.
- **Large blobs** on disk (content-addressed): full event JSON over an inline threshold, attachments,
  source-map artifacts.
- **WAL mode** + `busy_timeout`: many concurrent readers, one writer. SQLite serializes all writes,
  so the digest worker pool parallelizes parsing/grouping **prep** but its DB commits effectively
  serialize. Design accordingly: allocate `short_id` and bump counters with atomic
  `UPDATE … RETURNING` / `SET x = x + ?` inside one per-project transaction — never read-then-write
  (see `docs/steering/domain-model.md` → "Concurrency in digest"). The HTTP read path uses a
  separate read connection pool so reads don't block on the writer.

## Scaling escape hatch

SQLite serves small/medium volume. For high volume, the isolated repository layer allows a Postgres
adapter (later phase). Event time-series at very large scale would warrant a columnar store; out of
scope for now.

## Frontend integration

`ui/` is a React SPA. In dev, Vite proxies `/api` → `:8080`. In production, `ui/dist` is embedded
into the Go binary via `go:embed` and served by the same Fiber app (SPA fallback to `index.html`).

> **Dev-build trap**: `go:embed ui/dist` fails to compile when `dist/` is absent (the dev case),
> which would break `make dev`/air. Guard it: put the embed behind a `prod` build tag with a
> dev-tag stub that serves nothing (the SPA comes from Vite in dev), and have CI/Docker build the UI
> before the tagged Go build. `internal/transport/http` must compile with **and** without the tag.
