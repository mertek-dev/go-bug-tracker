-- Phase 3: quota counters + ingest outcome stats.

-- Fixed-window event counters per scope (project + global) and window
-- (5min/hour/month). `bucket` is the window-start unix seconds, or YYYYMM for month.
CREATE TABLE quota_counters (
    scope    TEXT    NOT NULL,            -- 'project' | 'global'
    scope_id TEXT    NOT NULL,            -- project id, or 'global'
    window   TEXT    NOT NULL,            -- '5min' | 'hour' | 'month'
    bucket   INTEGER NOT NULL,
    count    INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (scope, scope_id, window, bucket)
);

-- Per-project hourly ingest outcomes for observability (accepted / rate_limited /
-- client_discarded). Drives the ingest stats endpoint.
CREATE TABLE ingest_stats (
    project_id TEXT    NOT NULL,
    bucket     INTEGER NOT NULL,          -- hour-start unix seconds
    outcome    TEXT    NOT NULL,          -- 'accepted' | 'rate_limited' | 'client_discarded'
    count      INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (project_id, bucket, outcome)
);
