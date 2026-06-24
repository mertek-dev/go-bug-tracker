-- Phase 2: tag rollups, full-text search, and volume buckets.
-- See docs/steering/domain-model.md ("Tags, search & time-series rollups").

-- Per-event tags (for an individual event's display).
CREATE TABLE event_tags (
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    key      TEXT NOT NULL,
    value    TEXT NOT NULL,
    PRIMARY KEY (event_id, key)
);

-- Per-issue tag rollup — the table issue tag-filters actually query.
CREATE TABLE issue_tags (
    issue_id   TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    key        TEXT NOT NULL,
    value      TEXT NOT NULL,
    times_seen INTEGER NOT NULL DEFAULT 0,
    last_seen  INTEGER NOT NULL,
    PRIMARY KEY (issue_id, key, value)
);
CREATE INDEX idx_issue_tags_kv ON issue_tags(key, value);

-- Full-text search over issue title text.
CREATE VIRTUAL TABLE issues_fts USING fts5(issue_id UNINDEXED, content);

-- Hourly event-count rollups for sparklines/dashboards (scope = 'issue' | 'project').
CREATE TABLE event_buckets (
    scope     TEXT NOT NULL,
    scope_id  TEXT NOT NULL,
    bucket_ts INTEGER NOT NULL,
    count     INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (scope, scope_id, bucket_ts)
);
