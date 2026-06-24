# Product vision

## What

`go-bug-tracker` is a **self-hosted, lightweight, Sentry-SDK-compatible** error and performance
tracker. Teams point an existing Sentry SDK at it by changing only the DSN, and get error
grouping, stacktraces, performance traces, release health, monitors, dashboards, and alerting —
from **a small Go service backed by SQLite** (the SPA is served as static files, not embedded).

## Why

Official self-hosted Sentry requires Kafka, ClickHouse, Redis, Postgres, and ~20 containers.
That is overkill for small/medium teams. We deliver the same day-to-day developer value with one
container + one SQLite file, trivial to run and back up. Compatibility with the Sentry SDK
ecosystem means zero client rewrites.

## Principles

1. **Drop-in compatibility.** If an app already uses a Sentry SDK, switching is a DSN change.
2. **Lightweight to operate.** One binary, SQLite default, no external brokers. Backup = copy a file.
3. **Fast ingest, async everything-else.** The intake endpoint never blocks on heavy work.
4. **Honest data.** Preserve raw payloads; derive views from them. Never silently drop without a 429
   or a recorded reason.
5. **Lightweight access model.** Users + Teams; projects belong to a Team. Teams are an
   organizational grouping only — per-user membership and RBAC are deferred, so any authenticated
   user can see all teams and projects. No multi-org isolation to administer.

## In scope (the full product)

- **Error tracking**: grouping → issues, stacktraces, breadcrumbs, tags, contexts; resolve / mute /
  unmute / regression; assignment; comments/activity; merge; custom fingerprint rules; search.
- **Performance**: transaction + span ingestion, distributed tracing, trace waterfall, slow spans,
  p50/p75/p95/p99, and **profiling** (flamegraphs).
- **Release health**: session ingestion, crash-free rate, adoption, per-release regression; deploys.
- **Monitors**: cron check-ins (missed/late) and uptime HTTP checks.
- **Dashboards**: event volume, top issues, trends, crash-free over time.
- **Source maps**: per-release JS artifact upload + minified-frame resolution.
- **Alerting**: Email, outbound Webhooks, Slack.
- **Teams**: projects are grouped into teams (a default team is seeded); per-user membership/RBAC later.
- **Auth**: users, sessions, API tokens, 2FA; SSO/SAML in a later phase.

## Explicitly out of scope (non-goals)

- **Session Replay** (rrweb capture/playback) — large storage + player; deferred indefinitely.
- **Native symbolication** (dSYM/PDB/debug files, minidumps) — JS source maps only.
- **Per-team access isolation / multi-org** — Teams group projects, but there is no per-team
  membership or data isolation, and there is a single implicit organization. Any authenticated user
  sees every project. Multi-org and per-team access control remain out of scope.
  (In scope as of the Phase 5 decision: user **invites**, a **member list**, and **global roles**
  `admin`/`member` enforced on admin actions — just not per-team isolation.)
- **Issue-tracker sync** (Jira/GitHub/Linear) — not in the alerting set.
- **Horizontal scale / multi-node** — one node; Postgres adapter is the scale escape hatch.

Changing any non-goal requires an explicit scope decision recorded here and in `docs/roadmap.md`.

## Success criteria

- A real app using `sentry-python`, `sentry-go`, `@sentry/react`, or `@sentry/node` can send errors
  AND transactions to our DSN unmodified, and they appear correctly grouped with readable
  stacktraces (JS de-minified) within seconds.
- A fresh deploy is: run the binary, set `SESSION_SECRET` + `BASE_URL`, create a project, copy DSN.
- 10k events/project retained with bounded disk via eviction; ingest stays responsive under burst.
