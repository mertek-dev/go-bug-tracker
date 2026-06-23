# go-bug-tracker

A self-hosted, **lightweight, Sentry-SDK-compatible** error & performance tracker.
Point any Sentry SDK at it (just change the DSN) and get issues, stacktraces, performance
traces, release health, and alerting — from a single Go binary backed by SQLite.

## Why

Sentry's self-hosted stack is heavy (Kafka, ClickHouse, Redis, ~20 containers). This project
targets the same developer experience for small/medium teams from **one binary + one SQLite
file**, inspired by [bugsink](https://github.com/bugsink/bugsink) and our sibling project
`go-docs`.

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
- **Single-tenant** — flat Users + Projects (no orgs/teams).

## Architecture

| Layer        | Tech |
|--------------|------|
| HTTP / API   | Go + Fiber v2 (`internal/transport/http`) |
| Ingestion    | Streaming Sentry envelope parser → digest worker queue |
| Storage      | SQLite (`modernc.org/sqlite`, cgo-free, WAL); blob store for large payloads |
| Frontend     | React 19 + Vite + TanStack Router (`ui/`), Tailwind v4, shadcn/ui |
| Migrations   | golang-migrate (`migrations/`) |

The **ingest** path is fast and side-effect-light; **digest** (grouping, storage, alerting) runs
async. See `docs/steering/architecture.md`.

## Requirements

- Go 1.26+
- Bun (frontend)
- Docker (optional, for deployment)

## Getting started

```bash
cp .env.example .env          # edit SESSION_SECRET at minimum
bun --cwd=ui install
make dev                      # backend (:8080, air reload) + frontend (:3000, vite)
```

Frontend dev server proxies `/api` → `http://localhost:8080`. Production builds embed the
compiled UI into the Go binary (`make build` → `./app.bin`).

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
