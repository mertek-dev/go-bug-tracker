# Domain model

Single-tenant. Internal primary keys are **ULID** (text, sortable); the SDK's `event_id` (UUID hex)
is preserved as a separate column. SQLite types shown; keep SQL portable (isolate SQLite-isms).
Timestamps are `INTEGER` epoch-millis unless noted. This is the schema contract; migrations in
`migrations/` implement it incrementally per `docs/roadmap.md`.

## Entity map

```
User ──< ApiToken
User ──< AuthSession
Project ──< ProjectKey (sentry_key/DSN)
Project ──< Issue ──< Grouping ──< Event
Issue ──< TurningPoint        (first_seen / regressed milestones)
Issue ──< Comment
Project ──< Release ──< Deploy
Project ──< Transaction ──< Span        (trace_id links transactions)
Project ──< Profile
Project ──< SessionAggregate            (release health)
Project ──< Monitor ──< MonitorCheckIn
Project ──< UptimeCheck ──< UptimeResult
Release ──< SourceMapArtifact
Project ──< AlertRule ──< AlertDelivery
Job                                     (durable queue; digest, alerts, sweeps)
```

## Auth (single-tenant)

```sql
CREATE TABLE users (
  id            TEXT PRIMARY KEY,            -- ULID
  email         TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,               -- argon2id
  display_name  TEXT NOT NULL DEFAULT '',
  role          TEXT NOT NULL DEFAULT 'member', -- 'admin' | 'member'
  totp_secret   TEXT,                        -- nullable; 2FA (later phase)
  is_active     INTEGER NOT NULL DEFAULT 1,
  created_at    INTEGER NOT NULL
);
CREATE TABLE auth_sessions (
  id          TEXT PRIMARY KEY,              -- opaque session id (cookie)
  user_id     TEXT NOT NULL REFERENCES users(id),
  created_at  INTEGER NOT NULL,
  expires_at  INTEGER NOT NULL,
  user_agent  TEXT, ip TEXT
);
CREATE TABLE api_tokens (
  id          TEXT PRIMARY KEY,
  user_id     TEXT NOT NULL REFERENCES users(id),
  name        TEXT NOT NULL,
  token_hash  TEXT NOT NULL UNIQUE,          -- store hash only
  scopes      TEXT NOT NULL DEFAULT '',      -- csv; e.g. project:read,project:releases
  created_at  INTEGER NOT NULL, last_used_at INTEGER
);
```

## Projects & DSN keys

```sql
CREATE TABLE projects (
  id            TEXT PRIMARY KEY,            -- ULID; used as {project_id} in DSN path
  slug          TEXT NOT NULL UNIQUE,
  name          TEXT NOT NULL,
  platform      TEXT NOT NULL DEFAULT '',    -- hint: python, javascript, go, …
  -- quota
  max_events_5min  INTEGER, max_events_hour INTEGER, max_events_month INTEGER,
  quota_exceeded_until INTEGER,
  -- retention
  retention_max_events INTEGER NOT NULL DEFAULT 10000,
  -- denormalized counters
  issue_count INTEGER NOT NULL DEFAULT 0,
  stored_event_count INTEGER NOT NULL DEFAULT 0,
  digested_event_count INTEGER NOT NULL DEFAULT 0,
  -- alert toggles
  alert_on_new_issue INTEGER NOT NULL DEFAULT 1,
  alert_on_regression INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL
);
CREATE TABLE project_keys (
  id          TEXT PRIMARY KEY,
  project_id  TEXT NOT NULL REFERENCES projects(id),
  sentry_key  TEXT NOT NULL UNIQUE,          -- the DSN public key (UUID hex)
  label       TEXT NOT NULL DEFAULT 'default',
  is_active   INTEGER NOT NULL DEFAULT 1,
  created_at  INTEGER NOT NULL
);
```
A project may have multiple keys (rotation). Ingest looks up `(project_id, sentry_key, is_active)`.

## Issues, groupings, events

```sql
CREATE TABLE groupings (
  id               TEXT PRIMARY KEY,
  project_id       TEXT NOT NULL REFERENCES projects(id),
  issue_id         TEXT NOT NULL REFERENCES issues(id),
  grouping_key     TEXT NOT NULL,            -- human-readable composed key
  grouping_key_hash TEXT NOT NULL,           -- sha256(grouping_key)
  created_at       INTEGER NOT NULL,
  UNIQUE(project_id, grouping_key_hash)
);
CREATE TABLE issues (
  id            TEXT PRIMARY KEY,
  project_id    TEXT NOT NULL REFERENCES projects(id),
  short_id      INTEGER NOT NULL,            -- per-project sequential (e.g. WEB-123)
  -- denormalized title/identity
  calculated_type  TEXT NOT NULL DEFAULT '', -- e.g. "ValueError"
  calculated_value TEXT NOT NULL DEFAULT '', -- e.g. "invalid input"
  culprit       TEXT NOT NULL DEFAULT '',    -- transaction / last in-app frame
  level         TEXT NOT NULL DEFAULT 'error',
  -- lifecycle/state
  status        TEXT NOT NULL DEFAULT 'unresolved', -- unresolved|resolved|ignored
  status_detail TEXT,                        -- e.g. resolved_in_release, ignored_until
  is_muted      INTEGER NOT NULL DEFAULT 0,
  mute_until    INTEGER,
  assignee_id   TEXT REFERENCES users(id),
  -- counts & timing
  times_seen    INTEGER NOT NULL DEFAULT 0,
  stored_event_count INTEGER NOT NULL DEFAULT 0,
  first_seen    INTEGER NOT NULL, last_seen INTEGER NOT NULL,
  first_release TEXT, last_release TEXT,
  created_at    INTEGER NOT NULL,
  UNIQUE(project_id, short_id)
);
CREATE TABLE events (
  id            TEXT PRIMARY KEY,            -- ULID
  event_id      TEXT NOT NULL,               -- UUID hex from SDK
  project_id    TEXT NOT NULL REFERENCES projects(id),
  issue_id      TEXT NOT NULL REFERENCES issues(id),
  grouping_id   TEXT NOT NULL REFERENCES groupings(id),
  received_at   INTEGER NOT NULL, timestamp INTEGER NOT NULL,
  level TEXT, platform TEXT, environment TEXT, release TEXT, dist TEXT,
  transaction TEXT, server_name TEXT, logger TEXT,
  sdk_name TEXT, sdk_version TEXT,
  calculated_type TEXT, calculated_value TEXT,
  last_frame_filename TEXT, last_frame_module TEXT, last_frame_function TEXT,
  -- payload: inline JSON if small, else pointer into blob store
  data          TEXT,                        -- raw event JSON (nullable if blobbed)
  blob_key      TEXT,                        -- content hash in storage/blob
  -- retention
  irrelevance   INTEGER NOT NULL DEFAULT 0,  -- higher = evict sooner
  never_evict   INTEGER NOT NULL DEFAULT 0,
  UNIQUE(project_id, event_id)               -- idempotency: drop duplicate sends
);
CREATE TABLE turning_points (   -- issue milestones for the activity timeline
  id TEXT PRIMARY KEY, issue_id TEXT NOT NULL REFERENCES issues(id),
  event_id TEXT, kind TEXT NOT NULL,         -- first_seen|regressed|resolved|muted|unmuted
  release TEXT, user_id TEXT, at INTEGER NOT NULL
);
CREATE TABLE comments (
  id TEXT PRIMARY KEY, issue_id TEXT NOT NULL REFERENCES issues(id),
  user_id TEXT NOT NULL REFERENCES users(id), body TEXT NOT NULL, created_at INTEGER NOT NULL
);
```

Tag indexing (for filtering issues by `environment`, `release`, custom tags) uses a normalized
`event_tags(event_id, key, value)` table (added in the error-tracking phase); high-cardinality
values are interned per project.

## Performance

```sql
CREATE TABLE transactions (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL REFERENCES projects(id),
  event_id TEXT NOT NULL, trace_id TEXT NOT NULL, span_id TEXT NOT NULL, parent_span_id TEXT,
  name TEXT NOT NULL, op TEXT, status TEXT, environment TEXT, release TEXT,
  start_ms INTEGER NOT NULL, end_ms INTEGER NOT NULL, duration_ms INTEGER NOT NULL,
  received_at INTEGER NOT NULL, data TEXT, blob_key TEXT
);
CREATE TABLE spans (
  id TEXT PRIMARY KEY, transaction_id TEXT NOT NULL REFERENCES transactions(id),
  trace_id TEXT NOT NULL, span_id TEXT NOT NULL, parent_span_id TEXT,
  op TEXT, description TEXT, status TEXT, start_ms INTEGER, end_ms INTEGER, duration_ms INTEGER
);
CREATE TABLE profiles (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, transaction_id TEXT,
  trace_id TEXT, received_at INTEGER NOT NULL, blob_key TEXT NOT NULL  -- flamegraph samples
);
```

## Releases & health

```sql
CREATE TABLE releases (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL REFERENCES projects(id),
  version TEXT NOT NULL, ref TEXT, url TEXT, created_at INTEGER NOT NULL,
  date_released INTEGER, UNIQUE(project_id, version)
);
CREATE TABLE deploys (
  id TEXT PRIMARY KEY, release_id TEXT NOT NULL REFERENCES releases(id),
  environment TEXT NOT NULL, name TEXT, deployed_at INTEGER NOT NULL
);
CREATE TABLE session_aggregates (   -- crash-free / adoption rollups per (release, env, bucket)
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, release TEXT, environment TEXT,
  bucket_start INTEGER NOT NULL,
  sessions INTEGER NOT NULL DEFAULT 0, sessions_crashed INTEGER NOT NULL DEFAULT 0,
  sessions_errored INTEGER NOT NULL DEFAULT 0, users INTEGER NOT NULL DEFAULT 0,
  users_crashed INTEGER NOT NULL DEFAULT 0
);
```

## Monitors

```sql
CREATE TABLE monitors (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, slug TEXT NOT NULL, name TEXT,
  schedule TEXT NOT NULL, schedule_type TEXT NOT NULL,  -- 'crontab' | 'interval'
  checkin_margin_min INTEGER, max_runtime_min INTEGER, timezone TEXT,
  status TEXT NOT NULL DEFAULT 'active', UNIQUE(project_id, slug)
);
CREATE TABLE monitor_checkins (
  id TEXT PRIMARY KEY, monitor_id TEXT NOT NULL REFERENCES monitors(id),
  status TEXT NOT NULL,  -- in_progress|ok|error|missed|timeout
  duration_ms INTEGER, created_at INTEGER NOT NULL, expected_at INTEGER
);
CREATE TABLE uptime_checks (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, name TEXT, url TEXT NOT NULL,
  method TEXT NOT NULL DEFAULT 'GET', interval_sec INTEGER NOT NULL DEFAULT 60,
  expected_status INTEGER NOT NULL DEFAULT 200, is_active INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE uptime_results (
  id TEXT PRIMARY KEY, check_id TEXT NOT NULL REFERENCES uptime_checks(id),
  ok INTEGER NOT NULL, status_code INTEGER, latency_ms INTEGER, error TEXT, at INTEGER NOT NULL
);
```

## Source maps

```sql
CREATE TABLE sourcemap_artifacts (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, release_id TEXT NOT NULL REFERENCES releases(id),
  name TEXT NOT NULL,           -- ~/path/app.min.js or the url
  artifact_type TEXT NOT NULL,  -- 'source' | 'sourcemap'
  blob_key TEXT NOT NULL, size INTEGER NOT NULL, sha1 TEXT, created_at INTEGER NOT NULL,
  UNIQUE(project_id, release_id, name)
);
```

## Alerting & jobs

```sql
CREATE TABLE alert_rules (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL REFERENCES projects(id),
  name TEXT NOT NULL, trigger TEXT NOT NULL,   -- new_issue|regression|unmute|volume_spike|monitor_fail
  conditions TEXT,                              -- JSON (thresholds, env filters)
  channel TEXT NOT NULL,                        -- email|webhook|slack
  target TEXT NOT NULL,                         -- address / url / slack channel
  is_active INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL
);
CREATE TABLE alert_deliveries (
  id TEXT PRIMARY KEY, rule_id TEXT NOT NULL REFERENCES alert_rules(id),
  issue_id TEXT, status TEXT NOT NULL,          -- pending|sent|failed
  attempts INTEGER NOT NULL DEFAULT 0, last_error TEXT, created_at INTEGER NOT NULL, sent_at INTEGER
);
CREATE TABLE jobs (   -- durable queue (digest, alert delivery, retention sweep, uptime poll)
  id TEXT PRIMARY KEY, kind TEXT NOT NULL, payload TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'queued',        -- queued|leased|done|failed
  run_after INTEGER NOT NULL, attempts INTEGER NOT NULL DEFAULT 0, max_attempts INTEGER NOT NULL DEFAULT 5,
  leased_until INTEGER, last_error TEXT, created_at INTEGER NOT NULL
);
```

## Conventions

- All `*_count`/counters are **denormalized** and updated transactionally in digest.
- `event_id` uniqueness per project gives **idempotent** ingestion (duplicate SDK retries dropped).
- Raw payloads are the source of truth; every queryable column is derivable from them, so reindex/
  backfill is always possible.
