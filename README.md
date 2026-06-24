# go-bug-tracker

A self-hosted, **lightweight, Sentry-SDK-compatible** error & performance tracker.
Point any Sentry SDK at it (just change the DSN) and get issues, stacktraces, performance
traces, release health, and alerting — from a small Go service backed by SQLite.

## Why

Sentry's self-hosted stack is heavy (Kafka, ClickHouse, Redis, ~20 containers). This project
targets the same developer experience for small/medium teams from **one container + one SQLite
file**, inspired by [bugsink](https://github.com/bugsink/bugsink).

## Status

Early development. The backend foundations (config, SQLite + migrations, durable job queue,
auth with first-run setup, projects + DSN keys, the App API) and the no-embed serving model are
in place and tested. Ingestion, grouping, and the UI are next. See `docs/roadmap.md` for the
phased plan and `docs/tasks.md` for live progress.

## Features (target)

- **Sentry compatibility** — drop-in DSN; envelope (`/api/{id}/envelope/`) + legacy `/store/`.
- **Error tracking** — grouping into issues, stacktraces, breadcrumbs, tags, contexts; resolve /
  mute / regression tracking.
- **Performance** — transactions, distributed tracing, trace waterfall, slow spans, profiling.
- **Release health** — sessions, crash-free rate, adoption, per-release regression.
- **Monitors** — cron check-ins (missed/late) and uptime checks.
- **Dashboards** — event volume, top issues, trends.
- **Source maps** — JS de-minification via per-release artifact uploads.
- **Alerting** — Email, outbound Webhooks, Slack.
- **Teams** — projects are grouped into teams (per-user membership/RBAC is a later enhancement).

## Architecture

| Layer        | Tech |
|--------------|------|
| HTTP / API   | Go + Fiber v2 (`internal/transport/http`) |
| Ingestion    | Streaming Sentry envelope parser → digest worker queue |
| Storage      | SQLite (`modernc.org/sqlite`, cgo-free, WAL); blob store for large payloads |
| Frontend     | React 19 + Vite + TanStack Router (`ui/`), Tailwind v4, shadcn/ui |
| Serving      | SPA served as **static files** from `DIST_DIR` (not embedded); runtime env injected at container boot by `cmd/run` |
| Migrations   | golang-migrate (`migrations/`) |

The **ingest** path is fast and side-effect-light; **digest** (grouping, storage, alerting) runs
async. The SPA is served as files (never `go:embed`-ed) so frontend changes don't recompile the
backend. See `docs/steering/architecture.md`.

## Requirements

- Go 1.26+
- Bun (frontend)
- Docker (optional, for deployment)

## Getting started

```bash
cp .env.example .env          # set SESSION_SECRET (32+ bytes) at minimum
bun --cwd=ui install
make dev                      # backend (:8080, air reload) + frontend (:3000, vite)
```

In dev, Vite serves the SPA on `:3000` and proxies `/api` → `http://localhost:8080`. On an empty
database the app shows a first-run setup wizard to create the admin (or pre-seed it with
`BOOTSTRAP_ADMIN_*`).

### Production / deployment

```bash
make build                    # builds ui/dist + the `server` and `run` binaries
docker build -t go-bug-tracker .   # or build the container image
```

The SPA is **not** embedded in the binary. `server` serves the built SPA from `DIST_DIR`
(default `./dist`) as static files, so a frontend-only change never recompiles the backend. In a
container, the `run` entrypoint injects `VITE_*` env vars into `dist/env.js` (`window.__ENV__`)
at boot — runtime reconfiguration without a rebuild — then execs `server`. See the `Dockerfile`
and `docs/steering/architecture.md`.

## Documentation

- `docs/steering/product-vision.md` — goals, scope, non-goals
- `docs/steering/architecture.md` — system design, ingest/digest split
- `docs/steering/domain-model.md` — entities + schema
- `docs/steering/ingestion-protocol.md` — Sentry-compat contract (DSN, auth, envelope, limits)
- `docs/steering/grouping.md` — issue grouping / fingerprinting
- `docs/steering/api-conventions.md` — HTTP envelope, errors, pagination
- `docs/steering/security-model.md` — auth, secrets, data boundaries
- `docs/steering/testing-strategy.md` — how we test
- `docs/roadmap.md` / `docs/tasks.md` — phased plan + checklist
- `docs/openapi.yaml` — API contract
- `docs/ui-style-spec.md` — design tokens & components

## License

TBD.
