-- Phase 11: alerting engine. Per-project rules match alertable events
-- (new_issue / regression / unmute / volume_spike / monitor_fail), fan out to
-- reusable channels (email / webhook / slack), and each fan-out becomes a
-- durable delivery (the log) processed by a retrying jobs worker.

-- Reusable delivery targets.
CREATE TABLE alert_channels (
    id         TEXT    NOT NULL PRIMARY KEY,
    project_id TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    type       TEXT    NOT NULL,                  -- email | webhook | slack
    name       TEXT    NOT NULL DEFAULT '',
    config     TEXT    NOT NULL DEFAULT '{}',     -- JSON per type
    enabled    INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX idx_alert_channels_project ON alert_channels(project_id);

-- Trigger + conditions.
CREATE TABLE alert_rules (
    id                 TEXT    NOT NULL PRIMARY KEY,
    project_id         TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name               TEXT    NOT NULL DEFAULT '',
    trigger            TEXT    NOT NULL,             -- new_issue | regression | unmute | volume_spike | monitor_fail
    enabled            INTEGER NOT NULL DEFAULT 1,
    environment        TEXT    NOT NULL DEFAULT '',  -- '' = any
    min_level          TEXT    NOT NULL DEFAULT '',  -- '' = any; else require level >= this (severity order)
    threshold_count    INTEGER NOT NULL DEFAULT 0,   -- volume_spike: events
    threshold_window   INTEGER NOT NULL DEFAULT 0,   -- volume_spike: minutes
    rate_limit_minutes INTEGER NOT NULL DEFAULT 0,   -- min gap per dedup key; 0 = no limit
    created_at         INTEGER NOT NULL,
    updated_at         INTEGER NOT NULL
);
CREATE INDEX idx_alert_rules_project ON alert_rules(project_id, trigger, enabled);

-- Rule → channel fan-out.
CREATE TABLE alert_rule_targets (
    rule_id    TEXT NOT NULL REFERENCES alert_rules(id) ON DELETE CASCADE,
    channel_id TEXT NOT NULL REFERENCES alert_channels(id) ON DELETE CASCADE,
    PRIMARY KEY (rule_id, channel_id)
);

-- The delivery log: one row per (rule, channel) fan-out of an event.
CREATE TABLE alert_deliveries (
    id           TEXT    NOT NULL PRIMARY KEY,
    project_id   TEXT    NOT NULL,
    rule_id      TEXT,
    channel_id   TEXT,
    channel_type TEXT    NOT NULL DEFAULT '',
    trigger      TEXT    NOT NULL DEFAULT '',
    dedup_key    TEXT    NOT NULL DEFAULT '',   -- rate-limit key (issue/monitor/rule id)
    target       TEXT    NOT NULL DEFAULT '',   -- email addr(s) / url / slack channel
    subject      TEXT    NOT NULL DEFAULT '',
    payload      TEXT    NOT NULL DEFAULT '{}', -- serialized event so the job is self-contained
    status       TEXT    NOT NULL DEFAULT 'pending', -- pending | sent | failed
    attempts     INTEGER NOT NULL DEFAULT 0,
    error        TEXT    NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL,
    delivered_at INTEGER
);
CREATE INDEX idx_alert_deliveries_project ON alert_deliveries(project_id, created_at DESC);
CREATE INDEX idx_alert_deliveries_rl ON alert_deliveries(rule_id, channel_id, dedup_key, created_at DESC);

-- One-time default-rule seeding marker (so we don't re-seed after a user clears rules).
ALTER TABLE projects ADD COLUMN alerts_seeded INTEGER NOT NULL DEFAULT 0;
