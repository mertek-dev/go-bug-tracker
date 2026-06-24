# Roadmap

Phased path to the full product (`docs/steering/product-vision.md`). Each phase is independently
shippable and leaves the app working. Granular checklist in `docs/tasks.md`. Update this file when a
phase completes; tick boxes in `tasks.md` as you go.

Legend: ☐ not started · ◐ in progress · ☑ done

---

## Phase 0 — Foundations ☑
**Goal:** a runnable, tested skeleton you can log into and create a project in.
- `internal/config`, `internal/log`, `internal/ids`.
- `internal/storage/sqlite` (open, WAL, golang-migrate runner) + `cmd/server migrate`.
- `internal/jobs` durable SQLite queue + bounded worker pool (retry/backoff).
- `internal/transport/http` Fiber app, middleware (request-id, logging, recover), `/healthz`.
- **Frontend serving (not embedded)**: serve built `ui/dist` as files from `DIST_DIR` (Fiber
  filesystem middleware, SPA fallback); `cmd/run` entrypoint injects runtime env (`env.js`) at
  container boot. Frontend changes never recompile the backend.
- `internal/auth`: users, argon2id, sessions, login/logout, CSRF, **first-run setup wizard**
  (`/setup` when no users) + optional `BOOTSTRAP_ADMIN_*` env pre-seed.
- `internal/projects`: project CRUD, **numeric `project_number` sequence**, `project_keys`
  (sentry_key) + DSN rendering (`BASE_URL` + project_number + key).
- UI shell: app layout, setup wizard, login page, project list/create, project settings (DSN + snippet).
**Exit:** `make dev` runs; first-run setup creates admin; create a project; copy its DSN.
Migrations apply. CI gates green.

## Phase 1 — Error ingestion core ◐  ← the compatibility milestone (core done)
**Goal:** a real Sentry SDK can send errors and they become grouped issues.
**Status:** core complete + live-verified (envelope/store ingest → queue → digest → grouped issue;
auth, content-encoding, idempotency, atomic counters). Remaining: capture real-SDK fixtures for
compat hardening; quota/429 lands in Phase 3.
- `internal/ingest`: DSN/auth resolution, quota check stub, content-encoding decode (gzip/deflate/br)
  with dual size caps, **streaming envelope parser**, legacy `/store/` handler, persist raw items.
- Enqueue digest jobs; `200 {"id":…}` responses; `400/403/413` matrix.
- `internal/digest`: consume jobs, normalize, **grouping** (`docs/steering/grouping.md`), create
  `Issue`/`Grouping`/`Event`, denormalized columns + counts, `first_seen` turning point.
- Compatibility fixtures in `testdata/` from python/go/js/node SDKs; end-to-end ingest test.
**Exit:** point `sentry-python` + `@sentry/node` at a project DSN → issues appear correctly grouped
with readable stacktraces. Duplicate `event_id` is idempotent.

## Phase 2 — Issue experience ☑
**Goal:** triage errors in the UI.
**Status:** complete + live-verified — issue list (status tabs, **search**: free-text FTS5 +
`key:value` tags), issue detail (stacktrace in-app/system + context line, tags, **breadcrumbs**,
**context cards**, **request/user panels**, **activity timeline**, **volume sparkline**, stats),
resolve/ignore + regression, **assignment** (`/users` picker), **comments** thread, and a basic
**email-on-new-issue / regression** hook (`internal/notify`, best-effort from the digest worker).
Deferred to later polish: resolve-in-next-release, event-to-event navigation.
- Issue list: filters (`status/level/environment/release/query`), cursor pagination, sort, volume
  sparkline, severity treatment.
- Issue detail: latest/specific event, stacktrace (in-app vs system, highlighted line, context),
  breadcrumbs, tags, contexts, request/user; event-to-event navigation; activity timeline.
- State: resolve / resolve-in-next-release / mute(until) / unmute / **regression** reopen; assign;
  comments.
- `event_tags` + per-issue `issue_tags` rollup for tag filters; `event_buckets` rollup for volume
  sparklines; **FTS5** index for free-text `query=`. Basic **email-on-new-issue / regression** hook.
**Exit:** an on-call dev can find (by tag/text), read, assign, comment on, and resolve an error.

## Phase 3 — Quota, rate limiting & retention ☑
**Goal:** bounded resource use under sustained/bursty load.
**Status:** complete + live-verified — fixed-window quota (`internal/quota`, per-project + global,
5min/hour/month) rejects over-budget ingest with `429` + `X-Sentry-Rate-Limits` + `Retry-After`;
retention sweeper (`internal/retention`) evicts oldest/most-irrelevant events over
`retention_max_events` while preserving `never_evict` first-seen/regression markers and repairing
denormalized counts; `client_report` discarded events are counted and surfaced (with quota usage +
`is_quota_exceeded`) via `GET /projects/:id/ingest-stats`.
- Quota enforcement (per-project + global, 5min/hour/month) → `429` + `X-Sentry-Rate-Limits`.
- Retention eviction by relevance once over `retention_max_events`; preserve first-seen/regression
  (`never_evict`). Background ticker sweep job.
- `client_report` accounting; ingest metrics surfaced.
**Exit:** a flood is shed with 429s without stalling; disk stays bounded at the configured cap. ✓

## Phase 4 — JS source maps ☑
**Goal:** readable stacktraces for minified JS.
**Status:** complete + live-verified — content-addressed blob store
(`internal/storage/blob`); per-release artifact upload/list API
(`POST/GET /projects/:id/artifacts`, `internal/sourcemaps` + migration 0008); a Base64-VLQ v3
resolver that rewrites minified frames to original file/line/col/function + source context, applied
in the digest **before** grouping + storage (so issues group on, and the UI shows, original frames);
UI `source-mapped` badge + per-frame indicator + source context in the stacktrace.
- Artifact upload API (per release): `source` + `sourcemap`, stored in blob store.
- Source-map resolution in digest: minified frame → original file/line/col/function + source context.
- Grouping uses resolved frames. UI shows original frames with an indicator.
**Exit:** a `@sentry/react` production error shows original source frames, not minified. ✓
(verified: `app.min.js:1:11 in n` → `src/checkout.ts:6 in total` with source context)

## Phase 5 — Releases & health ☐
**Goal:** know which release is healthy.
- Releases + deploys API/UI; associate events/issues to releases.
- Session ingestion (`session`/`sessions`) → `session_aggregates`; crash-free rate, adoption.
- Per-release regression signals; release detail + health UI.
**Exit:** crash-free % and adoption per release; "regressed in 1.4.2" is visible and alertable.

## Phase 6 — Performance & tracing ☐
**Goal:** transactions and distributed traces.
- Transaction/span ingestion; trace assembly via `trace_id`/`parent_span_id`. Volume is controlled by
  the SDK's `traceSampleRate`; we store sampled transactions in full and evict perf data on its own
  shorter clock (`perf_retention_days`), independent of error retention.
- Performance list (slow transactions, p50/75/95/99, throughput); trace waterfall view; link
  errors ↔ traces via `contexts.trace`.
**Exit:** a traced request shows its span waterfall and links to any errors on the same trace; perf
data stays bounded under high transaction volume.

## Phase 7 — Profiling ☐
**Goal:** flamegraphs for slow code.
- `profile` ingestion + blob storage; aggregation; flamegraph UI tied to transactions.
**Exit:** open a slow transaction → view its flamegraph.

## Phase 8 — Monitors (crons + uptime) ☐
**Goal:** alert on jobs that didn't run and endpoints that went down.
- Cron `check_in` ingestion; schedule evaluation (missed/late/timeout) via scheduled job.
- Uptime checks + HTTP poller (SSRF-guarded) + status history.
- Monitors UI + alert integration.
**Exit:** a missed cron and a downed URL both raise alerts with history.

## Phase 9 — Dashboards ☐
**Goal:** at-a-glance health.
- Time-series aggregation (event volume, top issues, trends, crash-free over time).
- Dashboard with configurable widgets; project + global views.
**Exit:** a dashboard summarizes a project's health over a selectable period.

## Phase 10 — Alerting engine ☐
**Goal:** flexible, multi-channel, reliable alerts.
- Alert rule model + evaluation (new_issue, regression, unmute, volume_spike, monitor_fail) with
  env/threshold conditions and rate-limited delivery.
- Channels: **Email**, **Webhook** (generic + Sentry-compatible payload), **Slack** (app, actions).
- Delivery via jobs with retry/backoff; digest/batching to avoid storms; delivery log UI.
**Exit:** per-project rules fan out to email/webhook/slack reliably, with batching and a delivery log.

## Phase 11 — Hardening & operability ☐
**Goal:** production-grade.
- 2FA (TOTP), API token management UI, server-side **data scrubbing** rules, audit log UI.
- Security headers/CSP, SSRF allowlist config, backup/restore docs, perf passes (indexes, N+1).
- **Optional:** Postgres adapter behind the repository interface for higher volume.
**Exit:** security review passes; documented backup/restore; optional Postgres works.

---

### Cross-cutting (every phase)
Tests ship with code · OpenAPI updated with API changes · `docs/tasks.md` ticked · i18n keys for new
UI strings · gates green.
