# Scalability & stability

How `go-bug-tracker` behaves as data and load grow, what the real limits are, and the plan to
keep a long-running install stable. Findings below were audited against the code (file:line refs
are accurate as of this writing); throughput numbers are order-of-magnitude estimates, **not
benchmarks**.

## Design intent

One Go binary + one SQLite file, per [product-vision.md](./product-vision.md). The architecture is
deliberately single-node: fast ingest, async digest, denormalized read counters, WAL. This is the
right trade for small/medium teams. "Large scale" splits into **two independent axes** that must
not be conflated:

- **Stability over time** — does a busy install stay healthy for months? Bounded by *data growth*
  and *housekeeping*, largely independent of peak request rate. **These are the urgent gaps.**
- **Peak throughput** — how many events/sec and how many projects before latency degrades. Bounded
  by SQLite's single-writer model. Raising this is an architectural project (Postgres adapter),
  already deferred on the roadmap.

## The hard ceiling: SQLite is single-writer

Every event's digest is **one transaction** of ~10–16 writes ([digest/store.go](../../internal/digest/store.go)),
including a hot per-project counter row (`projects.digested_event_count += 1`, store.go:238). The
job queue's dequeue is mutex-serialized ([jobs/jobs.go](../../internal/jobs/jobs.go)), and the
digest worker pool is fixed (`DIGEST_WORKERS`, default 4). All writes serialize through one writer.

Order-of-magnitude sustained ceiling: **high-hundreds to low-thousands of events/sec per process**.
Config is tuned sensibly for this (WAL, `busy_timeout=5000`, `_txlock=immediate`, pool of 8/4). No
amount of tuning removes the single-writer bound — beyond it you need Postgres (+ ideally a
columnar event store), which is how upstream Sentry splits Postgres/ClickHouse/Kafka. Do **not**
chase this ceiling before the growth leaks below are fixed.

---

## Tier 1 — Stability gaps (fix first; small, high-durability)

These cause slow disk/query rot in any long-running install regardless of peak load. Verified:

| # | Gap | Evidence | Effect |
|---|-----|----------|--------|
| 1 | **Blobs never reclaimed on eviction** | event/profile/attachment eviction deletes rows only; `profiles.go:282` "Blobs are … not GC'd here". Only sourcemap-delete reclaims. Blob store is content-addressed & **shared** across `events`, `profiles`, `sourcemap_artifacts`, `event_attachments`. | Blob dir grows forever — the #1 disk risk |
| 2 | **Housekeeping tables have no retention** | `retention.go` sweeps only events/perf/profiles. `event_buckets`, `issue_user_buckets`, `flag_changes`, `alert_deliveries`, `check_ins` grow unbounded (pruned only on issue merge/delete). | Slow aggregations + disk |
| 3 | **Expired sessions never swept** | `auth.DeleteExpiredSessions` defined ([repo.go:538](../../internal/auth/repo.go)) but **no callsite**. Same for expired `password_reset_tokens`. | `auth_sessions` grows unbounded |
| 4 | **Done/failed jobs never pruned** | `jobs` rows persist after completion. | Queue table bloat slows dequeue |
| 5 | **No VACUUM / WAL bound** | no `auto_vacuum`, no periodic `wal_checkpoint`. | DB file never shrinks; WAL can balloon under write bursts |
| 6 | **Missing retention index** | events has `(issue_id, received_at)` + `(project_id, trace_id)` but **no `(project_id, received_at)`**. | Retention sweep full-scans events |

**Design for the fixes:**

- **Blob GC** — a periodic mark-and-sweep on its own slow clock (`BLOB_GC_INTERVAL`, default daily):
  walk the blob store, and delete any key referenced by *none* of the four tables
  (`BlobReferenced` — the same cross-table check the sourcemap delete uses). Decouples reclamation
  from every delete path and is robust to eviction/merge/cascade. Metadata-only deletes stay cheap;
  the GC catches the orphans later.
- **Housekeeping sweep** — extend the retention `Sweeper` with an age-based prune of the unbounded
  tables (`HOUSEKEEPING_RETENTION_DAYS`, default 90) plus expired sessions/reset-tokens and
  done/failed jobs, on the existing sweep clock. `audit_log` is **retained indefinitely by design**
  (security log, low volume).
- **VACUUM/WAL** — `sqlite.Open` enables `auto_vacuum=INCREMENTAL` on a **fresh** DB (empty-file
  check + instant `VACUUM` before migrations); the housekeeping sweep then runs `PRAGMA
  incremental_vacuum` + `wal_checkpoint(TRUNCATE)`. This bounds the WAL and returns freed pages to
  the OS on new installs. **Existing** installs keep their prior mode until a one-time offline
  `VACUUM` (ops note) — until then freed pages are reused (file plateaus at high-water mark) rather
  than returned, which is safe, just not shrinking.
- **Index** — add `idx_events_project_received (project_id, received_at)` + the single-column time
  indexes the prunes need.

---

## Tier 2 — Latency/throughput at moderate scale (medium effort)

- **Offset pagination on the issue list** ([issues/repo.go:151](../../internal/issues/repo.go),
  `LIMIT ? OFFSET ?`) — deep pages go O(N). → keyset cursor on the default `last_seen` sort.
- **Global dashboard N+1** ([dashboards/dashboards.go](../../internal/dashboards/dashboards.go),
  `perProject()`) — 3 queries × N projects. Crawls past ~50 projects. → one grouped query.
- **`topTxns()` loads all rows + sorts p95 in memory** (no `LIMIT`). → pre-aggregate/bound.
- **Issue table not virtualized** (`IssuesDataTable.tsx`) — renders every row; "Load more"
  accumulates unbounded DOM. → `@tanstack/react-virtual`.
- **Missing composite indexes** — mostly a non-issue on inspection: `issue_tags` EXISTS is already
  covered by its PK `(issue_id, key, value)`, and adding `last_seen`-bearing filter indexes to
  `issues` would amplify writes on the hottest table for marginal read gain. Only the
  `turning_points (issue_id, kind, release)` index (regressed filter) was worth adding.

Note: the earlier concern that **issue alerts block the digest on SMTP is inaccurate** —
`alerts.Dispatch` enqueues a delivery *job* ([alerts.go:199](../../internal/alerts/alerts.go)); the
digest only does bounded DB work for alerting issues, never a synchronous send. The real residual
(a shared worker pool — see Tier 3) is milder.

---

## Tier 3 — True high volume (architectural; deferred on roadmap)

- **Postgres adapter** — remove the single-writer bound for the metadata store.
- **Dedicated event store** — events/buckets are the high-cardinality data; a columnar/append store
  (or Postgres partitions) decouples them from the metadata DB.
- **Horizontal ingest + a real broker** — the DB-backed queue works single-node; multi-node needs a
  shared broker and stateless ingest.
- **Kind-partitioned worker pools** — one pool + one mutex-serialized dequeue currently handles
  digest/perf/profiles/monitors/deliveries together, so a run of slow external notification sends can
  occupy slots that digest needs. Needs a kind-aware dequeue so notifications get their own pool.
- **Per-project counter denormalization** — move the hot `projects` counters to bucketed rollups to
  kill the single-row write hotspot.

---

## Operational knobs

| Env | Default | Purpose |
|-----|---------|---------|
| `RETENTION_MAX_EVENTS_PER_PROJECT` | 10000 | per-project stored-event cap |
| `RETENTION_SWEEP_INTERVAL_SECONDS` | 600 | retention + housekeeping clock |
| `PERF_RETENTION_DAYS` | 7 | transactions/spans age cap |
| `PROFILE_RETENTION_DAYS` | 7 | profiles age cap |
| `HOUSEKEEPING_RETENTION_DAYS` | 90 | buckets / flag_changes / alert_deliveries / check_ins age cap *(Tier 1)* |
| `BLOB_GC_INTERVAL_HOURS` | 24 | orphaned-blob reclamation cadence *(Tier 1)* |

## Status

- **Tier 1: done.** Migration 0047 (retention/prune indexes); `retention.Sweeper` gained a
  housekeeping sweep (batched, rowid-bounded deletes of the unbounded tables + expired
  sessions/reset-tokens + done/failed jobs, then `incremental_vacuum` + WAL truncate) and an
  orphaned-blob GC (`SweepBlobs`/`RunBlobGC` on a daily clock, cross-table `blob_key` reference
  check with a 1h write grace); `sqlite.Open` enables incremental auto-vacuum on fresh DBs; new env
  knobs `HOUSEKEEPING_RETENTION_DAYS` / `BLOB_GC_INTERVAL_HOURS`. Covered by tests in
  `internal/retention` and `internal/storage/sqlite`.
- **Tier 2: largely done.** Global dashboard `perProject` is now a fixed number of grouped queries
  (was 3×N round-trips); `topTxns` computes count + interpolated p95 in SQL via window functions (no
  unbounded in-memory load/sort); the issue list uses **keyset pagination** for its stored-column
  sorts (last_seen/first_seen/events/users), with offset retained for the computed sorts
  (priority/trend); migration 0048 adds the `turning_points(issue_id, kind, release)` index. Issue
  alerts were found already async (no change). **Remaining:** virtualize the issue-list table
  (`@tanstack/react-virtual`) — deferred to a focused frontend pass; low urgency since the list is
  paginated (50/page + load-more), so DOM growth is user-driven.
- Tier 3: not started; tracked as the Postgres phase on the roadmap (+ kind-partitioned worker pools).
